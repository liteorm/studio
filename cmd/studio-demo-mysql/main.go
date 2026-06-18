// Command studio-demo-mysql plugs the liteorm studio into an EXISTING MySQL
// database with NO Go models — proving the studio works from live catalog
// introspection alone (tables, columns, types, and primary keys). It applies a
// schema from schema.sql (a plain SQL migration) to stand in for "a database your
// app already owns", then serves the studio over it.
//
// Point it at any MySQL DSN; the default targets the local docker MySQL from
// `just db-up`. A .env in the working directory is auto-loaded.
//
//	STUDIO_DEMO_MYSQL_DSN  MySQL DSN (default: root:pw@tcp(127.0.0.1:13306)/studio_demo?parseTime=true)
//	STUDIO_ADDR            listen address (default ":8100")
package main

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	gomysql "github.com/go-sql-driver/mysql"

	liteorm "liteorm.org"
	mysql "liteorm.org/dialect/mysql"
	"liteorm.org/studio"
)

//go:embed schema.sql
var schemaSQL string

func main() {
	ctx := context.Background()
	loadDotenv(".env")

	dsn := env("STUDIO_DEMO_MYSQL_DSN", "root:pw@tcp(127.0.0.1:13306)/studio_demo?parseTime=true")
	addr := env("STUDIO_ADDR", ":8100")

	// Make the demo turnkey against a fresh server by creating the target database
	// if it's missing. For a real existing database this is a harmless no-op.
	if err := ensureDatabase(ctx, dsn); err != nil {
		log.Fatal("ensure database: ", err)
	}

	db, err := mysql.Open(ctx, dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	// Apply the schema migration (idempotent). In a real deployment the tables
	// already exist and you'd skip this entirely — the studio introspects whatever
	// is there.
	if err := applySQL(ctx, db, schemaSQL); err != nil {
		log.Fatal("apply schema.sql: ", err)
	}

	// No WithModels: the studio reads the live MySQL catalog — tables, columns,
	// types, and primary keys — so it works on a database it has never seen a Go
	// struct for. This is the whole point: plug it into an existing database.
	h := studio.Handler(db)
	http.Handle("/studio/", http.StripPrefix("/studio", h))

	log.Printf("liteorm studio (MySQL, model-free) → http://localhost%s/studio/", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

// ensureDatabase creates the DSN's target database if it does not yet exist, by
// connecting to the server with the database name stripped from the DSN.
func ensureDatabase(ctx context.Context, dsn string) error {
	cfg, err := gomysql.ParseDSN(dsn)
	if err != nil {
		return err
	}
	if cfg.DBName == "" {
		return nil // DSN targets the server already; nothing to create
	}
	name := cfg.DBName
	cfg.DBName = ""
	srv, err := mysql.Open(ctx, cfg.FormatDSN())
	if err != nil {
		return err
	}
	defer func() { _ = srv.Close() }()
	_, err = srv.ExecContext(ctx, "CREATE DATABASE IF NOT EXISTS `"+name+"`")
	return err
}

// applySQL executes a SQL script statement by statement (line comments stripped,
// split on `;`), so a single embedded file works without the multiStatements DSN
// flag. The demo's schema.sql keeps no `;` inside string literals.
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

// env returns the value of key, or def when it is unset or empty.
func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// loadDotenv loads KEY=VALUE pairs from a .env file (if present) without
// overriding variables already set. Missing file is fine.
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
