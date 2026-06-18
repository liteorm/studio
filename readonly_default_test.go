//go:build !studio_readonly

package studio_test

import (
	"strings"
	"testing"

	"liteorm.org/studio"
)

// TestNotHardened runs only in the default build (no studio_readonly tag): the
// studio must not force read-only, and config must report hardened:false.
func TestNotHardened(t *testing.T) {
	if studio.Hardened() {
		t.Fatal("Hardened() should be false in the default build")
	}
	h := setup(t) // no WithReadOnly — writes must work
	if code, res := post(t, h, "/api/insert", map[string]any{
		"table": map[string]any{"name": "users"}, "rows": []any{map[string]any{"name": "Zed", "email": "zed@x.com"}},
	}); code != 200 {
		t.Errorf("default-build insert = %d (%v), want 200", code, res)
	}
	if body := getBody(t, h, "/api/config"); !strings.Contains(body, `"hardened":false`) {
		t.Errorf("config should report hardened:false, got %s", body)
	}
}
