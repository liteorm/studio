// Command studio-demo-postgres plugs the liteorm studio into an EXISTING Postgres
// database with NO Go models — the studio works from live catalog introspection
// alone (tables, columns, types, primary keys, and foreign-key navigation). It
// applies schema.sql (a plain SQL migration) to stand in for "a database your app
// already owns", then serves the studio over it. See studio-demo-mysql for notes.
//
//	STUDIO_DEMO_PG_DSN  Postgres URL (default: postgres://postgres:pw@localhost:15432/studio_demo?sslmode=disable)
//	STUDIO_ADDR         listen address (default ":8101")
package main

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"

	liteorm "liteorm.org"
	postgres "liteorm.org/dialect/postgres"
	"liteorm.org/studio"
)

//go:embed schema.sql
var schemaSQL string

func main() {
	ctx := context.Background()
	loadDotenv(".env")

	dsn := env("STUDIO_DEMO_PG_DSN", "postgres://postgres:pw@localhost:15432/studio_demo?sslmode=disable")
	addr := env("STUDIO_ADDR", ":8101")

	if err := ensureDatabase(ctx, dsn); err != nil {
		log.Fatal("ensure database: ", err)
	}
	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	if err := applySQL(ctx, db, schemaSQL); err != nil {
		log.Fatal("apply schema.sql: ", err)
	}

	h := studio.Handler(db) // no models — catalog-only introspection
	http.Handle("/studio/", http.StripPrefix("/studio", h))

	log.Printf("liteorm studio (Postgres, model-free) → http://localhost%s/studio/", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

// ensureDatabase creates the DSN's target database if missing, via a maintenance
// connection to the default `postgres` database (Postgres has no CREATE DATABASE
// IF NOT EXISTS, so an "already exists" error is treated as success).
func ensureDatabase(ctx context.Context, dsn string) error {
	u, err := url.Parse(dsn)
	if err != nil {
		return err
	}
	name := strings.TrimPrefix(u.Path, "/")
	if name == "" {
		return nil
	}
	maint := *u
	maint.Path = "/postgres"
	srv, err := postgres.Open(ctx, maint.String())
	if err != nil {
		return err
	}
	defer func() { _ = srv.Close() }()
	if _, err := srv.ExecContext(ctx, `CREATE DATABASE "`+name+`"`); err != nil && !strings.Contains(err.Error(), "already exists") {
		return err
	}
	return nil
}

// applySQL executes a SQL script statement by statement (line comments stripped,
// split on `;`); the schema.sql keeps no `;` inside string/VALUES literals.
func applySQL(ctx context.Context, db *liteorm.DB, script string) error {
	var clean strings.Builder
	for _, line := range strings.Split(script, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--") {
			continue
		}
		clean.WriteString(line)
		clean.WriteByte('\n')
	}
	for _, stmt := range strings.Split(clean.String(), ";") {
		s := strings.TrimSpace(stmt)
		if s == "" {
			continue
		}
		if _, err := db.ExecContext(ctx, s); err != nil {
			head := s
			if len(head) > 50 {
				head = head[:50]
			}
			return fmt.Errorf("%q…: %w", strings.Join(strings.Fields(head), " "), err)
		}
	}
	return nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func loadDotenv(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "export "))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key, val = strings.TrimSpace(key), strings.TrimSpace(val)
		if len(val) >= 2 && (val[0] == '"' && val[len(val)-1] == '"' || val[0] == '\'' && val[len(val)-1] == '\'') {
			val = val[1 : len(val)-1]
		}
		if key != "" {
			if _, set := os.LookupEnv(key); !set {
				_ = os.Setenv(key, val)
			}
		}
	}
}
