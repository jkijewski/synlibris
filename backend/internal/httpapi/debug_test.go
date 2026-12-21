package httpapi

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"strings"
	"testing"
)

func blankJPEG(t *testing.T) string {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, 64, 48))
	for i := range img.Pix {
		img.Pix[i] = 230
	}
	img.Set(10, 10, color.Gray{Y: 0})
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// NFR-200: photos are kept only while debug mode is on; the apps learn the
// switch from /auth/me and get timings with each recognition.
func TestDebugModeKeepsPhotosOnlyWhenOn(t *testing.T) {
	e := newEnv(t)
	e.srv.App.Settings.DebugAllowed = true // a test build
	tok := e.pairPhone("member", "Ola")
	phone := map[string]string{"Authorization": "Bearer " + tok, "Content-Type": "image/jpeg"}
	photo := blankJPEG(t)

	rec := e.do(e.appH, "POST", "/api/v1/recognize", photo, phone)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), `"debug"`) {
		t.Fatalf("debug off: %d %s", rec.Code, rec.Body)
	}
	if list := e.web("GET", "/api/v1/debug/photos", "", nil); !strings.Contains(list.Body.String(), `"records":[]`) {
		t.Fatalf("no photo may be kept while debug mode is off: %s", list.Body)
	}
	if me := e.do(e.appH, "GET", "/api/v1/auth/me", "", map[string]string{"Authorization": "Bearer " + tok}); strings.Contains(me.Body.String(), `"debug"`) {
		t.Fatalf("me says debug while off: %s", me.Body)
	}

	if rec := e.web("PUT", "/api/v1/settings/debug", `{"enabled":true}`, nil); rec.Code != 200 {
		t.Fatalf("switch on: %d %s", rec.Code, rec.Body)
	}
	if me := e.do(e.appH, "GET", "/api/v1/auth/me", "", map[string]string{"Authorization": "Bearer " + tok}); !strings.Contains(me.Body.String(), `"debug":true`) {
		t.Fatalf("me must tell the app: %s", me.Body)
	}
	rec = e.do(e.appH, "POST", "/api/v1/recognize", photo, phone)
	var out struct {
		Debug struct {
			TotalMS int64 `json:"total_ms"`
			Steps   []struct {
				Name string `json:"name"`
			} `json:"steps"`
		} `json:"debug"`
	}
	json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != 200 || len(out.Debug.Steps) < 2 || out.Debug.Steps[0].Name != "decode" {
		t.Fatalf("debug on: %d %s", rec.Code, rec.Body)
	}
	var list struct {
		Records []struct {
			ID, Kind, User string
			Width          int
		} `json:"records"`
	}
	json.Unmarshal(e.web("GET", "/api/v1/debug/photos", "", nil).Body.Bytes(), &list)
	if len(list.Records) != 1 || list.Records[0].User != "Ola" || list.Records[0].Width != 64 {
		t.Fatalf("record: %+v", list)
	}
	ph := e.web("GET", "/api/v1/debug/photos/"+list.Records[0].ID, "", nil)
	if ph.Code != 200 || ph.Body.String() != photo {
		t.Fatalf("photo: %d", ph.Code)
	}
	if bad := e.web("GET", "/api/v1/debug/photos/..%2Fsynlibris.db", "", nil); bad.Code != 404 {
		t.Fatalf("path escape: %d", bad.Code)
	}
	// members' phones cannot read the photos
	if rec := e.do(e.appH, "GET", "/api/v1/debug/photos", "", map[string]string{"Authorization": "Bearer " + tok}); rec.Code < 400 {
		t.Fatalf("app listener served debug photos: %d", rec.Code)
	}
	if rec := e.web("DELETE", "/api/v1/debug/photos", "", nil); !strings.Contains(rec.Body.String(), `"removed":1`) {
		t.Fatalf("clear: %s", rec.Body)
	}
}

// NFR-200: a release build has no debug mode at all: no settings section,
// no photo list, nothing kept, and the apps are never told to show details.
func TestReleaseBuildHasNoDebugMode(t *testing.T) {
	e := newEnv(t)
	if rec := e.web("GET", "/api/v1/version", "", nil); strings.Contains(rec.Body.String(), "test_build") {
		t.Errorf("version says test build: %s", rec.Body)
	}
	for _, c := range []struct{ method, path, body string }{
		{"GET", "/api/v1/settings/debug", ""},
		{"PUT", "/api/v1/settings/debug", `{"enabled":true}`},
		{"GET", "/api/v1/debug/photos", ""},
		{"DELETE", "/api/v1/debug/photos", ""},
	} {
		if rec := e.web(c.method, c.path, c.body, nil); rec.Code != 404 {
			t.Errorf("%s %s: %d, want 404", c.method, c.path, rec.Code)
		}
	}
	tok := e.pairPhone("member", "Ola")
	rec := e.do(e.appH, "POST", "/api/v1/recognize", blankJPEG(t), map[string]string{"Authorization": "Bearer " + tok, "Content-Type": "image/jpeg"})
	if rec.Code != 200 || strings.Contains(rec.Body.String(), `"debug"`) {
		t.Fatalf("recognize: %d %s", rec.Code, rec.Body)
	}
	if n := len(e.srv.App.Diag.List(10)); n != 0 {
		t.Fatalf("%d photos kept", n)
	}
}
