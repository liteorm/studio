package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	postgres "liteorm.org/dialect/postgres"
	"liteorm.org/orm"
	"liteorm.org/studio"
)

// TestStudioOverPostgres verifies the model-free "existing database" path against
// a live Postgres. Gated: skips when no Postgres is reachable (`just db-up`).
func TestStudioOverPostgres(t *testing.T) {
	ctx := context.Background()
	dsn := env("STUDIO_DEMO_PG_DSN_TEST", "postgres://postgres:pw@localhost:15432/studio_demo_test?sslmode=disable")
	if err := ensureDatabase(ctx, dsn); err != nil {
		t.Skipf("Postgres not reachable (%v) — start it with `just db-up`", err)
	}
	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Skipf("open Postgres: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := applySQL(ctx, db, schemaSQL); err != nil {
		t.Fatalf("apply schema: %v", err)
	}

	cols, err := orm.IntrospectColumnsFull(ctx, db, "customers")
	if err != nil {
		t.Fatalf("introspect columns: %v", err)
	}
	var sawPK bool
	for _, c := range cols {
		if c.Name == "id" && c.PKPos > 0 {
			sawPK = true
		}
	}
	if !sawPK {
		t.Errorf("customers.id should be detected as primary key; cols=%+v", cols)
	}

	h := studio.Handler(db) // NO models
	code, res := post(t, h, "/api/introspect", map[string]any{})
	if code != 200 {
		t.Fatalf("introspect %d: %v", code, res)
	}
	body, _ := json.Marshal(res)
	for _, table := range []string{"customers", "products", "orders", "reviews"} {
		if !bytes.Contains(body, []byte(`"`+table+`"`)) {
			t.Errorf("introspect missing table %q", table)
		}
	}
	var main map[string]any
	for _, v := range res["schemas"].(map[string]any) {
		main = v.(map[string]any)
	}
	cat := main["tables"].(map[string]any)["products"].(map[string]any)["columns"].(map[string]any)["category_id"].(map[string]any)
	if cat["fkTable"] != "categories" {
		t.Errorf("products.category_id fkTable = %v, want categories (catalog FK)", cat["fkTable"])
	}

	// System-info page exposes rich Postgres sections, not just Overview.
	gw := httptest.NewRecorder()
	h.ServeHTTP(gw, httptest.NewRequest("GET", "/api/dbinfo", nil))
	for _, want := range []string{"Database", "Server", "Encoding", "Search path", "Max connections"} {
		if !bytes.Contains(gw.Body.Bytes(), []byte(want)) {
			t.Errorf("dbinfo missing Postgres section/row %q", want)
		}
	}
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
