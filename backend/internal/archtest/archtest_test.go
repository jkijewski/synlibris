// Package archtest checks the module boundaries of design chapter 12 and
// ADR 0005: each module owns its tables, and only the composition root
// (app) and the HTTP adapter (httpapi) depend on everything.
package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// owner of each table: the only package that reads or writes it.
var owner = map[string]string{
	"audit_change":           "audit",
	"catalog_item":           "catalog",
	"catalog_identifier":     "catalog",
	"catalog_contributor":    "catalog",
	"catalog_person":         "catalog",
	"catalog_copy":           "catalog",
	"catalog_location":       "catalog",
	"catalog_series":         "catalog",
	"catalog_field_source":   "catalog",
	"reading_mark":           "catalog",
	"cover_fetch_run":        "covers",
	"identity_user":          "identity",
	"identity_device":        "identity",
	"identity_session":       "identity",
	"identity_pairing_code":  "identity",
	"identity_login_failure": "identity",
	"import_batch":           "importer",
	"import_item":            "importer",
	"lend_friend":            "lending",
	"lend_loan":              "lending",
	"lookup_cache":           "lookup",
	"lookup_credential":      "lookup",
	"lookup_source_budget":   "lookup",
	"lookup_source_state":    "lookup",
	"platform_job":           "jobs",
	"platform_settings":      "settings",
	"platform_idempotency":   "idempotency",
	"recheck_run":            "recheck",
	"recheck_item":           "recheck",
	"search_fts":             "search",
	"search_trigram":         "search",
	"search_vocab":           "search",
	"secret_escrow":          "app",
	"share_link":             "share",
	"share_defaults":         "share",
	"wish_entry":             "wish",
	"wish_code":              "wish",
	"schema_version":         "storage",
}

// readOnly lists the agreed exceptions: reads only, never writes.
var readOnly = map[string][]string{
	// people's and devices' names beside what they did (history, shares, "added by")
	"identity_user":   {"audit", "catalog", "lending", "share"},
	"identity_device": {"audit"},
	// the manifest of a backup copy describes the copied file as a whole
	"catalog_item":   {"backup"},
	"schema_version": {"backup"},
}

// not tables: SQLite table functions, and SET after ON CONFLICT … DO UPDATE
var notTables = []string{"json_each", "pragma_table_info", "set"}

var tableRef = regexp.MustCompile(`(?i)\b(FROM|JOIN|INTO|UPDATE)\s+([a-z_][a-z0-9_]*)`)

func TestModulesOwnTheirTables(t *testing.T) {
	for pkg, lits := range literals(t) {
		for _, lit := range lits {
			for _, m := range tableRef.FindAllStringSubmatch(lit.text, -1) {
				verb, table := strings.ToUpper(m[1]), strings.ToLower(m[2])
				if slices.Contains(notTables, table) {
					continue
				}
				own, known := owner[table]
				if !known {
					if looksLikeSQL(lit.text) {
						t.Errorf("%s: table %q has no owner in archtest (add it to the map)", lit.pos, table)
					}
					continue
				}
				if own == pkg {
					continue
				}
				if (verb == "FROM" || verb == "JOIN") && slices.Contains(readOnly[table], pkg) && !writes(lit.text, table) {
					continue
				}
				t.Errorf("%s: package %s uses %s of module %s (%s); ask %s's service instead", lit.pos, pkg, table, own, verb, own)
			}
		}
	}
}

// writes tells whether the statement writes the table (a DELETE FROM is a write).
func writes(sql, table string) bool {
	return regexp.MustCompile(`(?i)\bDELETE\s+FROM\s+` + table + `\b`).MatchString(sql)
}

func looksLikeSQL(s string) bool {
	return regexp.MustCompile(`(?i)\b(SELECT|INSERT|UPDATE|DELETE)\b`).MatchString(s)
}

// Only the composition root and the HTTP adapter may depend on the HTTP
// layer or the app; modules never import them.
func TestModulesDoNotImportAdapters(t *testing.T) {
	for pkg, imps := range imports(t) {
		for _, imp := range imps {
			if !strings.Contains(imp.path, "/internal/") {
				continue
			}
			if base := filepath.Base(imp.path); (base == "httpapi" || base == "app") && pkg != "httpapi" {
				t.Errorf("%s: package %s imports %s", imp.pos, pkg, imp.path)
			}
		}
	}
}

// The HTTP adapter talks to modules only: it never opens the database
// itself (design chapter 12).
func TestHTTPAdapterHasNoDatabaseAccess(t *testing.T) {
	for _, imp := range imports(t)["httpapi"] {
		if imp.path == "database/sql" || strings.HasSuffix(imp.path, "/internal/storage") {
			t.Errorf("%s: httpapi imports %s", imp.pos, imp.path)
		}
	}
}

type lit struct {
	pos  string
	text string
}

type imp struct {
	pos  string
	path string
}

// sources parses the non-test Go files of every package under internal/.
func sources(t *testing.T, visit func(pkg string, fset *token.FileSet, f *ast.File)) {
	t.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		pkg := strings.Split(filepath.ToSlash(rel), "/")[0]
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		visit(pkg, fset, f)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func literals(t *testing.T) map[string][]lit {
	out := map[string][]lit{}
	sources(t, func(pkg string, fset *token.FileSet, f *ast.File) {
		ast.Inspect(f, func(n ast.Node) bool {
			if b, ok := n.(*ast.BasicLit); ok && b.Kind == token.STRING {
				if s, err := strconv.Unquote(b.Value); err == nil {
					out[pkg] = append(out[pkg], lit{fset.Position(b.Pos()).String(), s})
				}
			}
			return true
		})
	})
	return out
}

func imports(t *testing.T) map[string][]imp {
	out := map[string][]imp{}
	sources(t, func(pkg string, fset *token.FileSet, f *ast.File) {
		for _, i := range f.Imports {
			p, _ := strconv.Unquote(i.Path.Value)
			out[pkg] = append(out[pkg], imp{fset.Position(i.Pos()).String(), p})
		}
	})
	return out
}
