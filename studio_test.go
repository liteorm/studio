package studio_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	sqlite "liteorm.org/dialect/sqlite"
	"liteorm.org/orm"
	"liteorm.org/studio"
)

type sUser struct {
	ID     int64  `orm:"id,pk"`
	Name   string `orm:"name,notnull"`
	Email  string `orm:"email,unique"`
	Active bool   `orm:"active"`
}

func (sUser) TableName() string { return "users" }

type sPost struct {
	ID        int64  `orm:"id,pk"`
	Title     string `orm:"title,notnull"`
	AuthorID  int64  `orm:"author_id"`
	Published bool   `orm:"published"`
	Author    sUser  `orm:"fk:author_id"` // belongs-to → author_id
}

func (sPost) TableName() string { return "posts" }

func setup(t *testing.T, opts ...studio.Option) http.Handler {
	t.Helper()
	db, err := sqlite.Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	if err := orm.AutoMigrate[sUser](ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := orm.AutoMigrate[sPost](ctx, db); err != nil {
		t.Fatal(err)
	}
	users := orm.NewRepo[sUser](db)
	_ = users.Create(ctx, &sUser{Name: "Alice", Email: "alice@x.com", Active: true})
	_ = users.Create(ctx, &sUser{Name: "Bob", Email: "bob@x.com", Active: false})
	_ = users.Create(ctx, &sUser{Name: "Carol", Email: "carol@x.com", Active: true})
	posts := orm.NewRepo[sPost](db)
	_ = posts.Create(ctx, &sPost{Title: "Hello", AuthorID: 1, Published: true})
	_ = posts.Create(ctx, &sPost{Title: "World", AuthorID: 1, Published: false})

	defaults := []studio.Option{studio.WithModels(&sUser{}, &sPost{})}
	return studio.Handler(db, append(defaults, opts...)...)
}

func post(t *testing.T, h http.Handler, path string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	_ = json.NewEncoder(&buf).Encode(body)
	req := httptest.NewRequest("POST", path, &buf)
	req.Header.Set("content-type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestIntrospect(t *testing.T) {
	h := setup(t)
	code, res := post(t, h, "/api/introspect", map[string]any{})
	if code != 200 {
		t.Fatalf("introspect %d: %v", code, res)
	}
	schemas := res["schemas"].(map[string]any)
	var main map[string]any
	for _, v := range schemas {
		main = v.(map[string]any)
	}
	tables := main["tables"].(map[string]any)
	if _, ok := tables["users"]; !ok {
		t.Fatalf("users table missing: %v", keys(tables))
	}
	users := tables["users"].(map[string]any)["columns"].(map[string]any)
	id := users["id"].(map[string]any)
	if id["pkPosition"] == nil {
		t.Error("id should have pkPosition")
	}
	if id["isAutoincrement"] != true {
		t.Error("id should be autoincrement")
	}
	// model-aware datatype refinement: bool-as-INTEGER -> boolean
	active := users["active"].(map[string]any)
	if g := active["datatype"].(map[string]any)["group"]; g != "boolean" {
		t.Errorf("active datatype group = %v, want boolean", g)
	}
	// belongs-to FK overlay on posts.author_id
	posts := tables["posts"].(map[string]any)["columns"].(map[string]any)
	ac := posts["author_id"].(map[string]any)
	if ac["fkTable"] != "users" {
		t.Errorf("author_id fkTable = %v, want users", ac["fkTable"])
	}
}

// TestCatalogForeignKeys proves model-free introspection: with NO models
// registered, the studio still surfaces primary keys and foreign-key navigation
// from the live catalog alone (the "plug into an existing database" path).
func TestCatalogForeignKeys(t *testing.T) {
	db, err := sqlite.Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	for _, stmt := range []string{
		`CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`,
		`CREATE TABLE books (id INTEGER PRIMARY KEY, title TEXT, author_id INTEGER REFERENCES authors(id))`,
		`INSERT INTO authors (id, name) VALUES (1, 'Ada')`,
		`INSERT INTO books (id, title, author_id) VALUES (1, 'On Computing', 1)`,
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}

	h := studio.Handler(db) // deliberately NO WithModels — catalog only
	code, res := post(t, h, "/api/introspect", map[string]any{})
	if code != 200 {
		t.Fatalf("introspect %d: %v", code, res)
	}
	var main map[string]any
	for _, v := range res["schemas"].(map[string]any) {
		main = v.(map[string]any)
	}
	tables := main["tables"].(map[string]any)

	// Catalog FK overlay on books.author_id → authors.id, with no models.
	ac := tables["books"].(map[string]any)["columns"].(map[string]any)["author_id"].(map[string]any)
	if ac["fkTable"] != "authors" {
		t.Errorf("author_id fkTable = %v, want authors (catalog FK)", ac["fkTable"])
	}
	if ac["fkColumn"] != "id" {
		t.Errorf("author_id fkColumn = %v, want id", ac["fkColumn"])
	}
	// Catalog PK on authors.id, with no models.
	if tables["authors"].(map[string]any)["columns"].(map[string]any)["id"].(map[string]any)["pkPosition"] == nil {
		t.Error("authors.id should have pkPosition from the catalog")
	}
}

func TestQuerySortFilterSearch(t *testing.T) {
	h := setup(t)
	tableRef := map[string]any{"name": "users", "schema": "main"}

	code, res := post(t, h, "/api/query", map[string]any{"table": tableRef, "pageIndex": 0, "pageSize": 50, "sortOrder": []any{}})
	if code != 200 {
		t.Fatalf("query %d: %v", code, res)
	}
	if n := res["filteredRowCount"].(float64); n != 3 {
		t.Errorf("filteredRowCount = %v, want 3", n)
	}
	if len(res["rows"].([]any)) != 3 {
		t.Errorf("rows = %d, want 3", len(res["rows"].([]any)))
	}

	// sort desc by name -> Carol first
	_, res = post(t, h, "/api/query", map[string]any{"table": tableRef, "pageIndex": 0, "pageSize": 50,
		"sortOrder": []any{map[string]any{"column": "name", "direction": "desc"}}})
	first := res["rows"].([]any)[0].(map[string]any)
	if first["name"] != "Carol" {
		t.Errorf("desc sort first = %v, want Carol", first["name"])
	}

	// filter active = true (1)
	_, res = post(t, h, "/api/query", map[string]any{"table": tableRef, "pageIndex": 0, "pageSize": 50, "sortOrder": []any{},
		"filter": map[string]any{"kind": "FilterGroup", "after": "and", "id": "g",
			"filters": []any{map[string]any{"kind": "ColumnFilter", "column": "active", "operator": "=", "value": 1, "after": "and", "id": "f"}}}})
	if n := res["filteredRowCount"].(float64); n != 2 {
		t.Errorf("active=1 count = %v, want 2", n)
	}

	// full-table search "bob"
	_, res = post(t, h, "/api/query", map[string]any{"table": tableRef, "pageIndex": 0, "pageSize": 50, "sortOrder": []any{}, "fullTableSearchTerm": "bob"})
	if n := res["filteredRowCount"].(float64); n != 1 {
		t.Errorf("search bob count = %v, want 1", n)
	}
}

func TestInsertUpdateDelete(t *testing.T) {
	if studio.Hardened() {
		t.Skip("writes are disabled under the studio_readonly build")
	}
	h := setup(t)
	tableRef := map[string]any{"name": "users", "schema": "main"}

	code, res := post(t, h, "/api/insert", map[string]any{"table": tableRef, "rows": []any{map[string]any{"name": "Dave", "email": "dave@x.com", "active": true}}})
	if code != 200 {
		t.Fatalf("insert %d: %v", code, res)
	}
	inserted := res["rows"].([]any)[0].(map[string]any)
	if inserted["id"] == nil || inserted["name"] != "Dave" {
		t.Fatalf("insert returned %v", inserted)
	}
	id := inserted["id"]

	code, res = post(t, h, "/api/update", map[string]any{"table": tableRef,
		"row":     map[string]any{"id": id},
		"changes": map[string]any{"name": "Dave Updated"}})
	if code != 200 {
		t.Fatalf("update %d: %v", code, res)
	}
	if row := res["row"].(map[string]any); row["name"] != "Dave Updated" {
		t.Errorf("update row name = %v", row["name"])
	}

	code, res = post(t, h, "/api/delete", map[string]any{"table": tableRef, "rows": []any{map[string]any{"id": id}}})
	if code != 200 {
		t.Fatalf("delete %d: %v", code, res)
	}

	// verify count back to 3
	_, q := post(t, h, "/api/query", map[string]any{"table": tableRef, "pageIndex": 0, "pageSize": 50, "sortOrder": []any{}})
	if n := q["filteredRowCount"].(float64); n != 3 {
		t.Errorf("after delete count = %v, want 3", n)
	}
}

func TestUpdateMany(t *testing.T) {
	if studio.Hardened() {
		t.Skip("writes are disabled under the studio_readonly build")
	}
	h := setup(t)
	tableRef := map[string]any{"name": "users", "schema": "main"}
	code, res := post(t, h, "/api/updateMany", map[string]any{"table": tableRef, "updates": []any{
		map[string]any{"table": tableRef, "row": map[string]any{"id": 1}, "changes": map[string]any{"name": "A2"}},
		map[string]any{"table": tableRef, "row": map[string]any{"id": 2}, "changes": map[string]any{"name": "B2"}},
	}})
	if code != 200 {
		t.Fatalf("updateMany %d: %v", code, res)
	}
	if len(res["rows"].([]any)) != 2 {
		t.Errorf("updateMany rows = %d, want 2", len(res["rows"].([]any)))
	}
}

func TestRawAndReadOnly(t *testing.T) {
	h := setup(t)
	code, res := post(t, h, "/api/raw", map[string]any{"sql": "SELECT count(*) AS n FROM users"})
	if code != 200 {
		t.Fatalf("raw read %d: %v", code, res)
	}
	if len(res["rows"].([]any)) != 1 {
		t.Fatalf("raw rows = %v", res["rows"])
	}

	// read-only: writes blocked with a clear 403 (not a misleading 404), so the
	// UI can show an accurate "read-only" reason on an attempted edit.
	ro := setup(t, studio.WithReadOnly())
	code, res = post(t, ro, "/api/insert", map[string]any{"table": map[string]any{"name": "users"}, "rows": []any{map[string]any{"name": "X"}}})
	if code != http.StatusForbidden {
		t.Errorf("read-only insert status = %d, want 403", code)
	}
	if msg, _ := res["error"].(map[string]any)["message"].(string); !strings.Contains(msg, "read-only") {
		t.Errorf("read-only insert message = %q, want it to mention read-only", msg)
	}
	code, _ = post(t, ro, "/api/raw", map[string]any{"sql": "DELETE FROM users"})
	if code != http.StatusForbidden {
		t.Errorf("read-only write SQL status = %d, want 403", code)
	}

	// A CTE-wrapped write must not slip past the read classifier in read-only mode.
	code, _ = post(t, ro, "/api/raw", map[string]any{"sql": "WITH x AS (SELECT 1) DELETE FROM users"})
	if code != http.StatusForbidden {
		t.Errorf("read-only CTE write status = %d, want 403", code)
	}

	// A genuine read whose column names merely contain write-verb substrings is
	// still allowed: identifier-aware tokenization keeps created_at from matching.
	code, res = post(t, ro, "/api/raw", map[string]any{"sql": "SELECT name, 'please delete' AS note FROM users"})
	if code != 200 {
		t.Errorf("read-only benign read status = %d (%v), want 200", code, res)
	}

	// config advertises read-only when the option is set.
	if body := getBody(t, ro, "/api/config"); !strings.Contains(body, `"readOnly":true`) {
		t.Errorf("read-only config should report readOnly:true, got %s", body)
	}
}

func TestAI(t *testing.T) {
	// Configured: /api/ai proxies to the AIFunc; config reports ai:true.
	var gotTask string
	h := setup(t, studio.WithAI(func(_ context.Context, req studio.AIRequest) (string, error) {
		gotTask = req.Task
		return "active = true", nil
	}))
	code, res := post(t, h, "/api/ai", map[string]any{"prompt": "rows that are active", "task": "table-filter"})
	if code != 200 || res["text"] != "active = true" {
		t.Fatalf("ai: code=%d res=%v", code, res)
	}
	if gotTask != "table-filter" {
		t.Errorf("task forwarded = %q", gotTask)
	}
	if body := getBody(t, h, "/api/config"); !strings.Contains(body, `"ai":true`) {
		t.Errorf("config should report ai:true, got %s", body)
	}

	// Unconfigured: /api/ai is not registered (404), config reports ai:false.
	h2 := setup(t)
	if code, _ := post(t, h2, "/api/ai", map[string]any{"prompt": "x", "task": "sql-generation"}); code != http.StatusNotFound {
		t.Errorf("unconfigured ai = %d, want 404", code)
	}
	if body := getBody(t, h2, "/api/config"); !strings.Contains(body, `"ai":false`) {
		t.Errorf("config should report ai:false, got %s", body)
	}
}

func TestDbInfo(t *testing.T) {
	h := setup(t)
	body := getBody(t, h, "/api/dbinfo")
	if !strings.Contains(body, `"dialect":"sqlite"`) {
		t.Errorf("dbinfo should report sqlite dialect, got %s", body)
	}
	// Sections the SQLite backend must expose.
	for _, want := range []string{"Overview", "Connection pool", "Databases", "Pragmas", "Collations", "journal_mode", "Server version"} {
		if !strings.Contains(body, want) {
			t.Errorf("dbinfo missing %q in %s", want, body)
		}
	}
}

func getBody(t *testing.T, h http.Handler, path string) string {
	t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w.Body.String()
}

func TestUIServed(t *testing.T) {
	h := setup(t)
	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "LiteORM Studio") {
		t.Errorf("UI not served: code=%d", w.Code)
	}
	// config probe
	req = httptest.NewRequest("GET", "/api/config", nil)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "sqlite") {
		t.Errorf("config probe failed: %s", w.Body.String())
	}
}

// TestFallbackContract guards the dependency-free fallback UI
// (web/fallback/index.html). The fallback is the COLD path: uiHandler serves the
// committed web/dist bundle whenever it is present, so nothing exercises the
// fallback in a normal run. This test pins the two things that make it
// functional — its branding, and the exact REST contract its hand-written
// fetch() calls depend on. If the backend renames a field the fallback reads, or
// the brand/stale build reference regresses, this fails.
func TestFallbackContract(t *testing.T) {
	html, err := os.ReadFile("web/fallback/index.html")
	if err != nil {
		t.Fatal(err)
	}
	src := string(html)

	// Branding, and no stale build-recipe reference (this repo has no UI build step).
	if !strings.Contains(src, "LiteORM Studio") {
		t.Error("fallback should brand as 'LiteORM Studio'")
	}
	for _, stale := range []string{"studio-ui", "just studio-"} {
		if strings.Contains(src, stale) {
			t.Errorf("fallback references stale recipe %q", stale)
		}
	}

	h := setup(t)

	// GET api/config -> disableSQL (the fallback toggles its SQL bar on this).
	mustRef(t, src, "api/config")
	req := httptest.NewRequest("GET", "/api/config", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("config %d", w.Code)
	}
	var cfg map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &cfg)
	if _, ok := cfg["disableSQL"]; !ok {
		t.Error("config missing disableSQL")
	}

	// POST api/introspect -> schema.name + columns[*].{datatype.group, pkPosition}.
	mustRef(t, src, "introspect")
	code, intro := post(t, h, "/api/introspect", map[string]any{})
	if code != 200 {
		t.Fatalf("introspect %d: %v", code, intro)
	}
	var schema map[string]any
	for _, v := range intro["schemas"].(map[string]any) {
		schema = v.(map[string]any)
	}
	if _, ok := schema["name"]; !ok {
		t.Error("schema missing name (fallback reads schema.name to query)")
	}
	col := firstColumn(t, schema)
	if _, ok := col["datatype"].(map[string]any)["group"]; !ok {
		t.Error("column missing datatype.group (fallback renders it under the header)")
	}
	if _, ok := col["pkPosition"]; !ok {
		t.Error("column missing pkPosition (fallback marks PKs with it)")
	}

	// POST api/query -> filteredRowCount, rows.
	mustRef(t, src, "query")
	code, q := post(t, h, "/api/query", map[string]any{
		"table": map[string]any{"name": "users", "schema": schema["name"]}, "pageIndex": 0, "pageSize": 50, "sortOrder": []any{},
	})
	if code != 200 {
		t.Fatalf("query %d: %v", code, q)
	}
	for _, k := range []string{"filteredRowCount", "rows"} {
		if _, ok := q[k]; !ok {
			t.Errorf("query missing %q (fallback paging/grid reads it)", k)
		}
	}

	// POST api/raw -> rowCount, rows (the fallback SQL bar).
	mustRef(t, src, "raw")
	code, raw := post(t, h, "/api/raw", map[string]any{"sql": "SELECT 1 AS one"})
	if code != 200 {
		t.Fatalf("raw %d: %v", code, raw)
	}
	for _, k := range []string{"rowCount", "rows"} {
		if _, ok := raw[k]; !ok {
			t.Errorf("raw missing %q (fallback SQL result reads it)", k)
		}
	}

	// POST api/explain -> text (the fallback Explain button renders it).
	mustRef(t, src, "explain")
	code, plan := post(t, h, "/api/explain", map[string]any{"sql": "SELECT 1"})
	if code != 200 {
		t.Fatalf("explain %d: %v", code, plan)
	}
	if _, ok := plan["text"]; !ok {
		t.Error(`explain missing "text" (fallback Explain button renders it)`)
	}
}

func mustRef(t *testing.T, src, ref string) {
	t.Helper()
	if !strings.Contains(src, ref) {
		t.Errorf("fallback no longer references %q — UI and backend may have drifted", ref)
	}
}

func firstColumn(t *testing.T, schema map[string]any) map[string]any {
	t.Helper()
	for _, tv := range schema["tables"].(map[string]any) {
		for _, cv := range tv.(map[string]any)["columns"].(map[string]any) {
			return cv.(map[string]any)
		}
	}
	t.Fatal("no columns in schema")
	return nil
}

func keys(m map[string]any) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}
