package studio_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"liteorm.org/studio"
)

func postFile(t *testing.T, h http.Handler, path, table, format, filename, content string) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if table != "" {
		_ = mw.WriteField("table", table)
	}
	if format != "" {
		_ = mw.WriteField("format", format)
	}
	fw, _ := mw.CreateFormFile("file", filename)
	_, _ = fw.Write([]byte(content))
	_ = mw.Close()

	req := httptest.NewRequest("POST", path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w.Code, decodeBody(w)
}

func decodeBody(w *httptest.ResponseRecorder) map[string]any {
	var m map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	return m
}

func get(t *testing.T, h http.Handler, path string) (int, string, http.Header) {
	t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w.Code, w.Body.String(), w.Result().Header
}

func userCount(t *testing.T, h http.Handler) float64 {
	t.Helper()
	_, res := post(t, h, "/api/query", map[string]any{"table": map[string]any{"name": "users", "schema": "main"}, "pageIndex": 0, "pageSize": 100, "sortOrder": []any{}})
	return res["filteredRowCount"].(float64)
}

func TestExportFormats(t *testing.T) {
	h := setup(t)

	code, body, hdr := get(t, h, "/api/export?table=users&format=csv")
	if code != 200 || !strings.Contains(body, "Alice") || !strings.HasPrefix(body, "id,") {
		t.Errorf("csv export bad: code=%d body=%q", code, body[:min(80, len(body))])
	}
	if cd := hdr.Get("Content-Disposition"); !strings.Contains(cd, "users.csv") {
		t.Errorf("csv disposition = %q", cd)
	}

	code, body, _ = get(t, h, "/api/export?table=users&format=json")
	if code != 200 || !strings.Contains(body, "Alice") || !strings.Contains(body, `"rows"`) {
		t.Errorf("json export bad: %q", body[:min(80, len(body))])
	}

	code, body, _ = get(t, h, "/api/export?table=users&format=sql")
	if code != 200 || !strings.Contains(body, "INSERT INTO") || !strings.Contains(body, "Alice") {
		t.Errorf("sql export bad: %q", body[:min(80, len(body))])
	}

	// whole database JSON
	code, body, _ = get(t, h, "/api/export?format=json")
	if code != 200 || !strings.Contains(body, "users") || !strings.Contains(body, "posts") {
		t.Errorf("whole-db json export bad")
	}
}

func TestImportFormats(t *testing.T) {
	if studio.Hardened() {
		t.Skip("import is a write, disabled under the studio_readonly build")
	}
	h := setup(t)

	// CSV: +2 users
	code, res := postFile(t, h, "/api/import", "users", "csv", "u.csv", "name,email\nDave,dave@x.com\nEve,eve@x.com\n")
	if code != 200 || res["rowsInserted"].(float64) != 2 {
		t.Fatalf("csv import: code=%d res=%v", code, res)
	}
	if n := userCount(t, h); n != 5 {
		t.Errorf("after csv import count = %v, want 5", n)
	}

	// JSON single-table array: +1
	code, res = postFile(t, h, "/api/import", "users", "json", "u.json", `[{"name":"Frank","email":"frank@x.com"}]`)
	if code != 200 || res["rowsInserted"].(float64) != 1 {
		t.Fatalf("json import: code=%d res=%v", code, res)
	}
	if n := userCount(t, h); n != 6 {
		t.Errorf("after json import count = %v, want 6", n)
	}

	// SQL: +1
	code, res = postFile(t, h, "/api/import", "", "sql", "u.sql", "INSERT INTO users (name, email) VALUES ('Grace', 'grace@x.com');")
	if code != 200 || res["rowsInserted"].(float64) != 1 {
		t.Fatalf("sql import: code=%d res=%v", code, res)
	}
	if n := userCount(t, h); n != 7 {
		t.Errorf("after sql import count = %v, want 7", n)
	}
}

func TestImportRoundTrip(t *testing.T) {
	if studio.Hardened() {
		t.Skip("import is a write, disabled under the studio_readonly build")
	}
	h := setup(t)
	// Clone the columns into a fresh empty table so re-import doesn't collide with
	// the originals' primary keys / unique emails.
	if code, _ := post(t, h, "/api/raw", map[string]any{"sql": "CREATE TABLE users2 (id INTEGER PRIMARY KEY, name TEXT, email TEXT)"}); code != 200 {
		t.Fatalf("create users2: %d", code)
	}
	// Export users as JSON, then import the rows into users2.
	_, body, _ := get(t, h, "/api/export?table=users&format=json")
	var exp struct {
		Rows []map[string]any `json:"rows"`
	}
	if err := json.Unmarshal([]byte(body), &exp); err != nil {
		t.Fatalf("decode export: %v", err)
	}
	rowsJSON, _ := json.Marshal(exp.Rows)
	code, res := postFile(t, h, "/api/import", "users2", "json", "rt.json", string(rowsJSON))
	if code != 200 {
		t.Fatalf("round-trip import: code=%d res=%v", code, res)
	}
	_, q := post(t, h, "/api/query", map[string]any{"table": map[string]any{"name": "users2", "schema": "main"}, "pageIndex": 0, "pageSize": 100, "sortOrder": []any{}})
	if n := q["filteredRowCount"].(float64); n != 3 {
		t.Errorf("round-trip count = %v, want 3", n)
	}
}

func TestImportGating(t *testing.T) {
	if studio.Hardened() {
		t.Skip("forced read-only build changes gating semantics (covered by TestForcedReadOnly)")
	}
	// read-only: import is blocked with a clear 403 (not a misleading 404); export still works.
	ro := setup(t, studio.WithReadOnly())
	code, _ := postFile(t, ro, "/api/import", "users", "csv", "u.csv", "name\nX\n")
	if code != http.StatusForbidden {
		t.Errorf("read-only import = %d, want 403", code)
	}
	if c, _, _ := get(t, ro, "/api/export?table=users&format=csv"); c != 200 {
		t.Errorf("read-only export = %d, want 200", c)
	}

	// DisableSQL: SQL-format import blocked (403), CSV still works.
	ds := setup(t, studio.WithDisableSQL())
	code, _ = postFile(t, ds, "/api/import", "", "sql", "u.sql", "INSERT INTO users (name) VALUES ('X');")
	if code != http.StatusForbidden {
		t.Errorf("DisableSQL sql import = %d, want 403", code)
	}
}
