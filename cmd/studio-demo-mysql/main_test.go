package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	mysql "liteorm.org/dialect/mysql"
	"liteorm.org/orm"
	"liteorm.org/studio"
)

// TestStudioOverMySQL verifies the "plug into an existing database" path against a
// live MySQL. It is gated: if no MySQL is reachable it skips (start one with
// `just db-up`). It uses a dedicated test database so it never touches the demo's.
func TestStudioOverMySQL(t *testing.T) {
	ctx := context.Background()
	dsn := env("STUDIO_DEMO_MYSQL_DSN_TEST", "root:pw@tcp(127.0.0.1:13306)/studio_demo_test?parseTime=true")
	if err := ensureDatabase(ctx, dsn); err != nil {
		t.Skipf("MySQL not reachable (%v) — start it with `just db-up`", err)
	}
	db, err := mysql.Open(ctx, dsn)
	if err != nil {
		t.Skipf("open MySQL: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := applySQL(ctx, db, schemaSQL); err != nil {
		t.Fatalf("apply schema: %v", err)
	}

	// Core: catalog introspection yields rich columns INCLUDING the primary key,
	// which the studio needs to edit/delete rows on a model-free database.
	cols, err := orm.IntrospectColumnsFull(ctx, db, "customers")
	if err != nil {
		t.Fatalf("introspect columns: %v", err)
	}
	var sawPK, sawNotNull bool
	for _, c := range cols {
		if c.Name == "id" && c.PKPos > 0 {
			sawPK = true
		}
		if c.Name == "email" && c.NotNull {
			sawNotNull = true
		}
	}
	if !sawPK {
		t.Errorf("customers.id should be detected as primary key; cols=%+v", cols)
	}
	if !sawNotNull {
		t.Errorf("customers.email should be NOT NULL")
	}

	// End to end: the studio handler introspects the live DB with NO models.
	h := studio.Handler(db)
	code, res := post(t, h, "/api/introspect", map[string]any{})
	if code != 200 {
		t.Fatalf("introspect %d: %v", code, res)
	}
	body, _ := json.Marshal(res)
	for _, table := range []string{"customers", "products", "orders", "order_items", "reviews"} {
		if !bytes.Contains(body, []byte(`"`+table+`"`)) {
			t.Errorf("introspect missing table %q", table)
		}
	}

	// Catalog foreign key (no models): products.category_id → categories.id.
	var main map[string]any
	for _, v := range res["schemas"].(map[string]any) {
		main = v.(map[string]any)
	}
	cat := main["tables"].(map[string]any)["products"].(map[string]any)["columns"].(map[string]any)["category_id"].(map[string]any)
	if cat["fkTable"] != "categories" {
		t.Errorf("products.category_id fkTable = %v, want categories (catalog FK)", cat["fkTable"])
	}

	// System-info page exposes rich MySQL sections, not just Overview.
	gw := httptest.NewRecorder()
	h.ServeHTTP(gw, httptest.NewRequest("GET", "/api/dbinfo", nil))
	for _, want := range []string{"Database", "Server", "Character set", "Default engine", "Max connections"} {
		if !bytes.Contains(gw.Body.Bytes(), []byte(want)) {
			t.Errorf("dbinfo missing MySQL section/row %q", want)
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
