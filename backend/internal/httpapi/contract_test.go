package httpapi

import (
	"bufio"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// TestOpenAPIMatchesRoutes checks that api/openapi.yaml and the server agree
// on every path, method, listener and on which operations need no sign-in
// (NFR-120). The routes are written by hand; this test keeps them honest.
func TestOpenAPIMatchesRoutes(t *testing.T) {
	f, err := os.Open("../../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	pathRe := regexp.MustCompile(`^  (/api/\S+):\s*$`)
	opRe := regexp.MustCompile(`^    (get|post|put|patch|delete):\s*$`)
	lstRe := regexp.MustCompile(`^      x-listeners: \[(.*)\]`)
	pubRe := regexp.MustCompile(`^      security: \[\]`)
	spec := map[string]string{} // "GET /path" → "app,web|public"
	var path, op string
	inPaths := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := sc.Text()
		if l == "paths:" {
			inPaths = true
			continue
		}
		if inPaths && len(l) > 0 && l[0] != ' ' {
			inPaths = false
		}
		if !inPaths {
			continue
		}
		if m := pathRe.FindStringSubmatch(l); m != nil {
			path, op = m[1], ""
			continue
		}
		if m := opRe.FindStringSubmatch(l); m != nil {
			op = strings.ToUpper(m[1]) + " " + path
			spec[op] = ""
			continue
		}
		if op == "" {
			continue
		}
		if m := lstRe.FindStringSubmatch(l); m != nil {
			ls := strings.Split(strings.ReplaceAll(m[1], " ", ""), ",")
			sort.Strings(ls)
			spec[op] = strings.Join(ls, ",") + spec[op]
		}
		if pubRe.MatchString(l) {
			spec[op] += "|public"
		}
	}
	if len(spec) < 30 {
		t.Fatalf("parsed only %d operations", len(spec))
	}
	s := &Server{}
	seen := map[string]bool{}
	for _, r := range s.Routes() {
		key := r.Method + " " + r.Pattern
		seen[key] = true
		want, ok := spec[key]
		if !ok {
			t.Errorf("%s is served but not in openapi.yaml", key)
			continue
		}
		ls := strings.Split(r.Listeners, ",")
		sort.Strings(ls)
		got := strings.Join(ls, ",")
		if r.Auth == "none" {
			got += "|public"
		}
		// x-listeners may come before or after security: [] in the file
		wantNorm := strings.Join(sortedParts(want), "|")
		if strings.Join(sortedParts(got), "|") != wantNorm {
			t.Errorf("%s: server %q, openapi.yaml %q", key, got, want)
		}
	}
	for k := range spec {
		if !seen[k] {
			t.Errorf("%s is in openapi.yaml but not served", k)
		}
	}
}

func sortedParts(s string) []string {
	p := strings.Split(s, "|")
	sort.Strings(p)
	return p
}
