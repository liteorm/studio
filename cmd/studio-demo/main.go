// Command studio-demo opens a seeded SQLite database and serves the liteorm
// studio — a runnable demonstration of mounting the handler (note the
// StripPrefix sub-path mount and the model registration). The schema, seed
// data, and AI wiring live in models.go, seed.go, and ai.go.
//
// Configuration is via environment variables, auto-loaded from a .env file in
// the working directory if one exists (copy .env.example to .env):
//
//	STUDIO_ADDR           listen address (default ":8099")
//	STUDIO_DEMO_DB        SQLite path (default "studio-demo.db"); use ":memory:"
//	                      for an ephemeral DB freshly seeded each start (ideal for
//	                      a stateless online demo — nothing touches disk)
//	STUDIO_DEMO_READONLY  if set, run read-only (browse-only) at runtime
//	ANTHROPIC_API_KEY     if set, light up the AI features (NL filters, SQL
//	                      generation, result charts, query analysis)
//
// For a public, unbreakable demo, build with the studio_readonly tag — it locks
// read-only at compile time, independent of the env above:
//
//	go build -tags studio_readonly ./cmd/studio-demo
package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/anthropics/anthropic-sdk-go"

	sqlite "liteorm.org/dialect/sqlite"
	"liteorm.org/orm"
	"liteorm.org/studio"
)

func main() {
	ctx := context.Background()
	loadDotenv(".env") // local convenience; real env vars win, missing file is fine

	db, err := sqlite.Open(ctx, env("STUDIO_DEMO_DB", "studio-demo.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	must(orm.AutoMigrate[User](ctx, db))
	must(orm.AutoMigrate[Profile](ctx, db))
	must(orm.AutoMigrate[Category](ctx, db))
	must(orm.AutoMigrate[Post](ctx, db))
	must(orm.AutoMigrate[Comment](ctx, db))
	must(orm.AutoMigrate[Tag](ctx, db))

	seed(ctx, db)

	models := []any{&User{}, &Profile{}, &Category{}, &Post{}, &Comment{}, &Tag{}}
	opts := []studio.Option{studio.WithModels(models...)}

	// Read-only: locked at compile time by the studio_readonly build tag, or
	// opted into at runtime via STUDIO_DEMO_READONLY. Either way visitors can
	// browse, filter, navigate, and run read SQL but cannot mutate the demo.
	if os.Getenv("STUDIO_DEMO_READONLY") != "" {
		opts = append(opts, studio.WithReadOnly())
	}
	if studio.Hardened() {
		log.Println("read-only: locked at compile time (studio_readonly build tag)")
	} else if os.Getenv("STUDIO_DEMO_READONLY") != "" {
		log.Println("read-only: enabled at runtime (STUDIO_DEMO_READONLY)")
	}

	// Enable the AI features when an Anthropic key is present — natural-language
	// filters, SQL generation, result charts, and query analysis all light up
	// from this one hook (the studio itself is LLM-agnostic).
	if os.Getenv("ANTHROPIC_API_KEY") != "" {
		opts = append(opts, studio.WithAI(claudeAI(anthropic.NewClient())))
		log.Println("AI features enabled (Claude)")
	}

	h := studio.Handler(db, opts...)
	http.Handle("/studio/", http.StripPrefix("/studio", h))

	addr := env("STUDIO_ADDR", ":8099")
	log.Printf("liteorm studio → http://localhost%s/studio/", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

func must(err error) {
	if err != nil {
		log.Fatal("migrate: ", err)
	}
}
