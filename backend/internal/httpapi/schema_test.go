package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"go.yaml.in/yaml/v3"
)

// Every JSON answer the tests get from the API is checked against its
// response schema in api/openapi.yaml (NFR-120), so the document, the web UI
// and the app's models cannot drift from what the server sends. The check
// covers the subset of JSON Schema the document uses: $ref, allOf, oneOf,
// type (also as a list with "null"), enum, properties, required, items and
// additionalProperties.

var (
	specOnce sync.Once
	spec     map[string]any
	specErr  error
)

func openAPI() (map[string]any, error) {
	specOnce.Do(func() {
		b, err := os.ReadFile("../../../api/openapi.yaml")
		if err != nil {
			specErr = err
			return
		}
		specErr = yaml.Unmarshal(b, &spec)
	})
	return spec, specErr
}

// checkResponse validates a recorded answer; it reports nothing for answers
// that are not JSON or for paths outside /api/.
func checkResponse(t testing.TB, method, path string, status int, header http.Header, body []byte) {
	t.Helper()
	if !strings.HasPrefix(path, "/api/") || !strings.Contains(header.Get("Content-Type"), "json") || len(body) == 0 {
		return
	}
	doc, err := openAPI()
	if err != nil {
		t.Fatalf("openapi.yaml: %v", err)
	}
	path, _, _ = strings.Cut(path, "?")
	op := operation(doc, strings.ToLower(method), path)
	if op == nil {
		return // TestOpenAPIMatchesRoutes reports undocumented routes
	}
	schema := responseSchema(doc, op, status)
	if schema == nil {
		if status < 400 {
			t.Errorf("%s %s: answer %d is not documented in openapi.yaml", method, path, status)
		}
		return
	}
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		t.Errorf("%s %s: answer is not JSON: %v", method, path, err)
		return
	}
	for _, e := range validate(doc, v, schema, "$", false) {
		t.Errorf("%s %s (%d): %s", method, path, status, e)
	}
}

// operation finds the operation whose path template matches path.
func operation(doc map[string]any, method, path string) map[string]any {
	paths, _ := doc["paths"].(map[string]any)
	var keys []string
	for k := range paths {
		keys = append(keys, k)
	}
	sort.Strings(keys) // fixed segments sort before {params}: /lookup/search before /items/{id}
	for _, tmpl := range keys {
		re := "^" + regexp.MustCompile(`\\\{[^}]+\\\}`).ReplaceAllString(regexp.QuoteMeta(tmpl), `[^/]+`) + "$"
		if regexp.MustCompile(re).MatchString(path) {
			if item, ok := paths[tmpl].(map[string]any); ok {
				if op, ok := item[method].(map[string]any); ok {
					return op
				}
			}
		}
	}
	return nil
}

func responseSchema(doc map[string]any, op map[string]any, status int) map[string]any {
	rs, _ := op["responses"].(map[string]any)
	r, ok := rs[strconv.Itoa(status)]
	if !ok {
		if r, ok = rs[fmt.Sprintf("%dXX", status/100)]; !ok {
			if r, ok = rs["default"]; !ok {
				return nil
			}
		}
	}
	resp := resolve(doc, asMap(r))
	content, _ := resp["content"].(map[string]any)
	js, _ := content["application/json"].(map[string]any)
	if js == nil {
		return map[string]any{} // documented without a body: anything goes
	}
	s, _ := js["schema"].(map[string]any)
	if s == nil {
		return map[string]any{}
	}
	return s
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

// resolve follows a local $ref ("#/components/…").
func resolve(doc map[string]any, s map[string]any) map[string]any {
	for s != nil {
		ref, ok := s["$ref"].(string)
		if !ok {
			return s
		}
		var cur any = doc
		for _, p := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
			cur = asMap(cur)[p]
		}
		s = asMap(cur)
	}
	return s
}

func types(s map[string]any) []string {
	switch t := s["type"].(type) {
	case string:
		return []string{t}
	case []any:
		var out []string
		for _, x := range t {
			out = append(out, fmt.Sprint(x))
		}
		return out
	}
	return nil
}

func typeOf(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case float64:
		if x == float64(int64(x)) {
			return "integer"
		}
		return "number"
	case string:
		return "string"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return "unknown"
}

// validate checks v against s. inPart: s is one part of an allOf, whose
// properties are checked against all parts together.
func validate(doc map[string]any, v any, s map[string]any, at string, inPart bool) []string {
	s = resolve(doc, s)
	if s == nil {
		return nil
	}
	var errs []string
	for _, sub := range asSlice(s["allOf"]) {
		errs = append(errs, validate(doc, v, asMap(sub), at, true)...)
	}
	if one := asSlice(s["oneOf"]); len(one) > 0 {
		ok := false
		for _, sub := range one {
			if len(validate(doc, v, asMap(sub), at, inPart)) == 0 {
				ok = true
				break
			}
		}
		if !ok {
			errs = append(errs, at+": matches none of oneOf")
		}
	}
	if ts := types(s); len(ts) > 0 {
		got := typeOf(v)
		if !slices.Contains(ts, got) && !(got == "integer" && slices.Contains(ts, "number")) {
			return append(errs, fmt.Sprintf("%s: is %s, want %s", at, got, strings.Join(ts, " or ")))
		}
	}
	if enum := asSlice(s["enum"]); len(enum) > 0 && v != nil {
		if !slices.ContainsFunc(enum, func(e any) bool { return fmt.Sprint(e) == fmt.Sprint(v) }) {
			errs = append(errs, fmt.Sprintf("%s: %v is not one of %v", at, v, enum))
		}
	}
	switch x := v.(type) {
	case map[string]any:
		props := asMap(s["properties"])
		for _, r := range asSlice(s["required"]) {
			if _, ok := x[fmt.Sprint(r)]; !ok {
				errs = append(errs, fmt.Sprintf("%s: required %q is missing", at, r))
			}
		}
		for k, val := range x {
			if p, ok := props[k]; ok {
				errs = append(errs, validate(doc, val, asMap(p), at+"."+k, false)...)
			} else if ap, ok := s["additionalProperties"].(map[string]any); ok {
				errs = append(errs, validate(doc, val, ap, at+"."+k, false)...)
			}
		}
		// an answer may not carry fields the document does not describe
		if known := allProps(doc, s); known != nil && !inPart && s["additionalProperties"] == nil {
			for k := range x {
				if !known[k] {
					errs = append(errs, fmt.Sprintf("%s: %q is not in the schema", at, k))
				}
			}
		}
	case []any:
		if items := asMap(s["items"]); items != nil {
			for i, it := range x {
				errs = append(errs, validate(doc, it, items, fmt.Sprintf("%s[%d]", at, i), false)...)
			}
		}
	}
	return errs
}

// allProps returns the property names of s and of its allOf parts; nil when
// s lists none (a free-form object) or uses oneOf.
func allProps(doc map[string]any, s map[string]any) map[string]bool {
	s = resolve(doc, s)
	if s["oneOf"] != nil {
		return nil
	}
	var out map[string]bool
	add := func(m map[string]bool) {
		if out == nil {
			out = map[string]bool{}
		}
		for k := range m {
			out[k] = true
		}
	}
	if props := asMap(s["properties"]); props != nil {
		m := map[string]bool{}
		for k := range props {
			m[k] = true
		}
		add(m)
	}
	for _, sub := range asSlice(s["allOf"]) {
		if m := allProps(doc, asMap(sub)); m != nil {
			add(m)
		}
	}
	return out
}

func asSlice(v any) []any {
	s, _ := v.([]any)
	return s
}

// The check itself finds a wrong type, a missing required field and an
// undocumented field.
func TestSchemaCheckFindsDrift(t *testing.T) {
	doc, err := openAPI()
	if err != nil {
		t.Fatal(err)
	}
	op := operation(doc, "get", "/api/v1/version")
	if op == nil {
		t.Fatal("version operation not found")
	}
	s := responseSchema(doc, op, 200)
	if errs := validate(doc, map[string]any{"api_version": 1.0, "surprise": true}, s, "$", false); len(errs) < 2 {
		t.Errorf("drift not found: %v", errs)
	}
	item := map[string]any{"$ref": "#/components/schemas/Item"}
	if errs := validate(doc, map[string]any{"id": "x", "title": "T", "copies": []any{}}, item, "$", false); len(errs) != 0 {
		t.Errorf("valid item refused: %v", errs)
	}
	if errs := validate(doc, map[string]any{"id": 5}, item, "$", false); len(errs) == 0 {
		t.Error("a number as id passed")
	}
}
