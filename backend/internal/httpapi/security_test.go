package httpapi

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http"
	"testing"

	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/share"
)

// spec: ACC-040, SHARE-020
func TestRemovingAMemberEndsTheirShares(t *testing.T) {
	e, _ := shareEnv(t)
	ctx := context.Background()
	member := memberActor(t, e)
	users, _ := e.srv.App.Identity.ListUsers(ctx)
	owner := identity.Actor{Role: identity.RoleOwner}
	for _, u := range users {
		if u.Role == identity.RoleOwner {
			owner.UserID = u.ID
		}
	}
	theirs := newTokenShare(t, e, member, share.CreateInput{Kind: "library", Validity: "1d"})
	mine := newTokenShare(t, e, owner, share.CreateInput{Kind: "library", Validity: "1d"})
	open := func(tok string) int { return e.do(e.shareH, "GET", "/s/"+tok, "", nil).Code }
	if a, b := open(theirs), open(mine); a != 200 || b != 200 {
		t.Fatalf("before: %d %d", a, b)
	}
	if err := e.srv.App.Identity.RemoveUser(ctx, member.UserID); err != nil {
		t.Fatal(err)
	}
	gone := e.do(e.shareH, "GET", "/s/AAAAAAAAAAAAAAAAAAAAAA", "", nil).Code
	if a, b := open(theirs), open(mine); a != gone || a == 200 || b != 200 {
		t.Errorf("after: theirs %d (a wrong link gets %d), mine %d", a, gone, b)
	}
	var left int
	q := `SELECT COUNT(*) FROM share_link WHERE created_by=? AND revoked_at IS NULL`
	if err := e.srv.App.DB.R.QueryRowContext(ctx, q, member.UserID).Scan(&left); err != nil || left != 0 {
		t.Errorf("%d links not revoked (%v)", left, err)
	}
	// a member removed by an earlier version left valid rows behind
	if _, err := e.srv.App.DB.W.ExecContext(ctx, `UPDATE share_link SET revoked_at=NULL WHERE created_by=?`, member.UserID); err != nil {
		t.Fatal(err)
	}
	if a := open(theirs); a != gone {
		t.Errorf("link of a member removed earlier: %d", a)
	}
}

// spec: ACC-020
func TestSignInFromAnotherWebsiteIsRefused(t *testing.T) {
	e := newEnv(t)
	wrong := `{"name":"Ada","password":"nope"}`
	for _, hdr := range []map[string]string{
		{"Content-Type": "text/plain"},
		{"Content-Type": "application/x-www-form-urlencoded"},
		{"Content-Type": "text/plain; x=application/json"},
		{"Sec-Fetch-Site": "cross-site"},
		{"Sec-Fetch-Site": "same-site"},
	} {
		for range identity.MaxFailures + 1 {
			if rec := e.do(e.webH, "POST", "/api/v1/auth/login", wrong, hdr); rec.Code != http.StatusForbidden {
				t.Fatalf("%v: %d %s", hdr, rec.Code, rec.Body)
			}
		}
	}
	right := `{"name":"Ada","password":"correct horse"}`
	if rec := e.do(e.webH, "POST", "/api/v1/auth/login", right, map[string]string{"Sec-Fetch-Site": "same-origin"}); rec.Code != 200 {
		t.Errorf("own page: %d %s", rec.Code, rec.Body)
	}
}

// spec: ACC-020
func TestLockoutIsPerDevice(t *testing.T) {
	e := newEnv(t)
	login := func(ip, password string) int {
		return e.do(e.webH, "POST", "/api/v1/auth/login", `{"name":"Ada","password":"`+password+`"}`, map[string]string{"X-Real-IP": ip}).Code
	}
	for range identity.MaxFailures {
		if c := login("192.168.1.50", "nope"); c != 401 {
			t.Fatalf("wrong password: %d", c)
		}
	}
	if c := login("192.168.1.50", "correct horse"); c != 429 {
		t.Errorf("the guessing device: %d, want 429", c)
	}
	if c := login("192.168.1.51", "correct horse"); c != 200 {
		t.Errorf("another device: %d, want 200", c)
	}
}

// spec: NFR-060
func TestBusyWithPhotos(t *testing.T) {
	e := newEnv(t)
	tok := e.pairPhone("member", "Ola")
	for range maxPhotoRequests {
		e.srv.photoSlots <- struct{}{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r, _ := http.NewRequestWithContext(ctx, "POST", "/", nil)
	if _, err := e.srv.photoSlot(r); err == nil {
		t.Error("a photo request got a place although all are taken")
	}
	for range maxPhotoRequests {
		<-e.srv.photoSlots
	}
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 300, 400))); err != nil {
		t.Fatal(err)
	}
	h := bearer(tok)
	h["Content-Type"] = "image/png"
	for range maxPhotoRequests + 1 { // every request gives its place back
		if rec := e.do(e.appH, "POST", "/api/v1/photos/straighten", b.String(), h); rec.Code >= 400 {
			t.Fatalf("straighten: %d %s", rec.Code, rec.Body)
		}
	}
	if len(e.srv.photoSlots) != 0 {
		t.Error("places not given back")
	}
}
