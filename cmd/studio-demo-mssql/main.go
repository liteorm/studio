// Command studio-demo-mssql plugs the liteorm studio into an EXISTING SQL Server
// database with NO Go models — the studio works from live catalog introspection
// alone (tables, columns, types, primary keys, and foreign-key navigation). It
// applies schema.sql (a plain SQL migration), then serves the studio over it. See
// studio-demo-mysql for notes.
//
//	STUDIO_DEMO_MSSQL_DSN  SQL Server URL (default: sqlserver://sa:Password123!@localhost:11433?database=studio_demo&encrypt=disable)
//	STUDIO_ADDR            listen address (default ":8102")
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
	mssql "liteorm.org/dialect/mssql"
	"liteorm.org/studio"
)

//go:embed schema.sql
var schemaSQL string

func main() {
	ctx := context.Background()
	loadDotenv(".env")

	dsn := env("STUDIO_DEMO_MSSQL_DSN", "sqlserver://sa:Password123!@localhost:11433?database=studio_demo&encrypt=disable")
	addr := env("STUDIO_ADDR", ":8102")

	if err := ensureDatabase(ctx, dsn); err != nil {
		log.Fatal("ensure database: ", err)
	}
	db, err := mssql.Open(ctx, dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	if err := applySQL(ctx, db, schemaSQL); err != nil {
		log.Fatal("apply schema.sql: ", err)
	}

	h := studio.Handler(db) // no models — catalog-only introspection
	http.Handle("/studio/", http.StripPrefix("/studio", h))

	log.Printf("liteorm studio (SQL Server, model-free) → http://localhost%s/studio/", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

// ensureDatabase creates the DSN's target database if missing, via a maintenance
// connection to `master`.
func ensureDatabase(ctx context.Context, dsn string) error {
	u, err := url.Parse(dsn)
	if err != nil {
		return err
	}
	q := u.Query()
	name := q.Get("database")
	if name == "" {
		return nil
	}
	q.Set("database", "master")
	maint := *u
	maint.RawQuery = q.Encode()
	srv, err := mssql.Open(ctx, maint.String())
	if err != nil {
		return err
	}
	defer func() { _ = srv.Close() }()
	_, err = srv.ExecContext(ctx, "IF DB_ID('"+name+"') IS NULL CREATE DATABASE ["+name+"]")
	return err
}

// applySQL executes a SQL script statement by statement (line comments stripped,
// split on `;`). The schema.sql keeps no `;` inside statements (each `IF … CREATE`
// / `IF … INSERT` is a single statement), so this batches without GO separators.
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
