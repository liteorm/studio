//go:build studio_readonly

package studio_test

import (
	"net/http"
	"strings"
	"testing"

	"liteorm.org/studio"
)

// TestForcedReadOnly runs only under `-tags studio_readonly`: the build tag must
// force read-only even though setup passes no WithReadOnly option.
func TestForcedReadOnly(t *testing.T) {
	if !studio.Hardened() {
		t.Fatal("Hardened() should be true under -tags studio_readonly")
	}
	h := setup(t) // deliberately no WithReadOnly — the tag overrides config

	if code, _ := post(t, h, "/api/insert", map[string]any{
		"table": map[string]any{"name": "users"}, "rows": []any{map[string]any{"name": "X"}},
	}); code != http.StatusForbidden {
		t.Errorf("forced read-only insert = %d, want 403 (clear read-only error)", code)
	}
	if code, _ := post(t, h, "/api/raw", map[string]any{"sql": "DELETE FROM users"}); code != http.StatusForbidden {
		t.Errorf("forced read-only write SQL = %d, want 403", code)
	}
	if body := getBody(t, h, "/api/config"); !strings.Contains(body, `"hardened":true`) {
		t.Errorf("config should report hardened:true, got %s", body)
	}
}
