// Package studio is liteorm's pluggable database studio: a browser admin GUI for
// inspecting and editing any liteorm-backed database, exposed as a standard
// net/http handler so it drops into any server (the stdlib mux, chi, gin via an
// adapter, …). The frontend is adapted from Prisma Studio and embedded; the
// backend is liteorm-native — introspection, paginated/filtered reads, and CRUD
// all run over liteorm's raw Session + dialect contract, so it works on every
// backend liteorm supports (SQLite first-class today).
//
// Mount it and wrap it with your own auth:
//
//	db, _ := sqlite.Open(ctx, "app.db")
//	http.Handle("/studio/", http.StripPrefix("/studio", studio.Handler(db,
//		studio.WithModels(&User{}, &Post{}))))
//
// The handler is an admin surface with a raw-SQL escape hatch: put it behind
// authentication, and use WithReadOnly / WithDisableSQL to narrow what it exposes.
package studio

import (
	"encoding/json"
	"errors"
	"net/http"
	"reflect"

	liteorm "liteorm.org"
	"liteorm.org/orm"
)

var errNotFound = errors.New("studio: not found")

// errReadOnly is returned (403) when a write is attempted on a read-only studio,
// so the UI shows an accurate reason instead of a misleading "not found".
var errReadOnly = errors.New("studio: this database is open in read-only mode — edits are disabled")

// Config controls a studio handler. Build it with the With* options.
type Config struct {
	// Models, when provided, enables model-aware introspection: the studio reads
	// each model's liteorm schema (relations, soft-delete, composite keys) on top
	// of live-catalog introspection, giving richer relation navigation. Tables
	// without a registered model still work from the catalog alone.
	Models []any
	// ReadOnly disables every write endpoint (insert/update/delete) and write SQL.
	ReadOnly bool
	// DisableSQL hides the raw SQL editor endpoint entirely.
	DisableSQL bool
	// AI, when set, enables the studio's AI features (natural-language filters,
	// SQL generation, result charts, query analysis). It is LLM-agnostic — the
	// host supplies the function (see WithAI).
	AI AIFunc
}

// Option configures a studio handler.
type Option func(*Config)

// WithModels enables model-aware introspection for the given liteorm models.
func WithModels(models ...any) Option {
	return func(c *Config) { c.Models = append(c.Models, models...) }
}

// WithReadOnly disables all write operations.
func WithReadOnly() Option { return func(c *Config) { c.ReadOnly = true } }

// Hardened reports whether this binary was compiled with the `studio_readonly`
// build tag, which forces every studio handler into read-only mode regardless of
// options. It is the compile-time guarantee for public, unauthenticated demos;
// callers can use it to adjust messaging ("read-only demo"). See readonly.go.
func Hardened() bool { return forcedReadOnly }

// WithDisableSQL hides the raw SQL editor.
func WithDisableSQL() Option { return func(c *Config) { c.DisableSQL = true } }

// WithAI enables the studio's AI features, backed by the given function. The
// function receives the user's prompt plus schema context (never row data) and
// returns the LLM's text. Wire it to any provider — see docs/guides/studio.md
// for a Claude example.
func WithAI(fn AIFunc) Option { return func(c *Config) { c.AI = fn } }

// server is the handler's shared state.
type server struct {
	db     *liteorm.DB
	cfg    Config
	models map[string]reflect.Type // lower(table name) -> model struct type
}

// Handler returns an http.Handler serving the studio UI and its JSON API for db.
// Mount it at any path (use http.StripPrefix for a sub-path) and wrap it with
// your own authentication middleware.
func Handler(db *liteorm.DB, opts ...Option) http.Handler {
	cfg := Config{}
	for _, o := range opts {
		o(&cfg)
	}
	// The studio_readonly build tag hard-forces read-only, overriding options —
	// a compile-time lock for public demos that no runtime config can loosen.
	if forcedReadOnly {
		cfg.ReadOnly = true
	}
	s := &server{db: db, cfg: cfg, models: map[string]reflect.Type{}}
	for _, m := range cfg.Models {
		if sc, err := orm.SchemaOfType(reflect.TypeOf(m)); err == nil {
			t := reflect.TypeOf(m)
			for t.Kind() == reflect.Pointer {
				t = t.Elem()
			}
			s.models[lower(sc.Table)] = t
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/introspect", s.handleIntrospect)
	mux.HandleFunc("POST /api/query", s.handleQuery)
	mux.HandleFunc("POST /api/sqlSchema", s.handleSQLSchema)
	mux.HandleFunc("POST /api/sqlLint", s.handleSQLLint)
	mux.HandleFunc("GET /api/dbinfo", s.handleDbInfo)
	if cfg.AI != nil {
		mux.HandleFunc("POST /api/ai", s.handleAI)
	}
	// Write endpoints stay registered even in read-only mode: a blocked edit then
	// returns a clear 403 ("read-only") instead of falling through to the /api/
	// catch-all as a misleading 404 ("not found").
	write := func(h http.HandlerFunc) http.HandlerFunc {
		if cfg.ReadOnly {
			return s.handleReadOnlyWrite
		}
		return h
	}
	mux.HandleFunc("POST /api/insert", write(s.handleInsert))
	mux.HandleFunc("POST /api/update", write(s.handleUpdate))
	mux.HandleFunc("POST /api/updateMany", write(s.handleUpdateMany))
	mux.HandleFunc("POST /api/delete", write(s.handleDelete))
	mux.HandleFunc("POST /api/import", write(s.handleImport))
	mux.HandleFunc("GET /api/export", s.handleExport)
	if !cfg.DisableSQL {
		mux.HandleFunc("POST /api/raw", s.handleRaw)
		// EXPLAIN QUERY PLAN a statement without running it (read-only, safe).
		mux.HandleFunc("POST /api/explain", s.handleExplain)
	}
	// Config probe so the UI can hide write/SQL affordances it isn't allowed to use.
	mux.HandleFunc("GET /api/config", func(w http.ResponseWriter, r *http.Request) {
		ds := db.Dialect().DefaultSchema()
		if ds == "" {
			ds = "default"
		}
		writeJSON(w, map[string]any{
			"readOnly":      cfg.ReadOnly,
			"hardened":      forcedReadOnly, // read-only is locked at compile time
			"disableSQL":    cfg.DisableSQL,
			"dialect":       db.Dialect().Name(),
			"editorDialect": editorDialect(db.Dialect().Name()),
			"defaultSchema": ds,
			"ai":            cfg.AI != nil,
		})
	})
	// Unknown /api/* paths must 404 rather than fall through to the SPA — so a
	// disabled route (e.g. writes in read-only mode) is a clean 404, not the UI.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, errNotFound)
	})
	mux.Handle("/", uiHandler())
	return mux
}

// handleReadOnlyWrite stands in for every write endpoint when the studio is
// read-only, returning a clear 403 rather than leaving the route unregistered
// (which would surface as a misleading 404 on an attempted edit).
func (s *server) handleReadOnlyWrite(w http.ResponseWriter, r *http.Request) {
	writeErr(w, http.StatusForbidden, errReadOnly)
}

// --- HTTP helpers ---

// decodeJSON reads the request body into v.
func decodeJSON(r *http.Request, v any) error {
	defer func() { _ = r.Body.Close() }()
	return json.NewDecoder(r.Body).Decode(v)
}

// writeJSON writes v as a 200 JSON response.
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

// writeErr writes a JSON error envelope the UI adapter turns into an AdapterError.
func writeErr(w http.ResponseWriter, status int, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": err.Error()}})
}

func lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}
