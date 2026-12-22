<div align="center">

<img src="https://github.com/liteorm/.github/raw/main/profile/logo.png" alt="LiteORM Studio" width="128" />

# LiteORM Studio

[![Go Reference](https://pkg.go.dev/badge/liteorm.org/studio.svg)](https://pkg.go.dev/liteorm.org/studio)

</div>

An embedded **database studio** for [LiteORM](https://liteorm.com) — a browser admin GUI for inspecting and editing any LiteORM-backed database, exposed as a standard `net/http` handler you mount in your own server. No separate binary, no external service, no build step: it's a single Go import that embeds its own UI.

It works on **every backend LiteORM supports** — SQLite, Postgres, MySQL, SQL Server — and needs **no Go models**: point it at a database your app already owns and it introspects tables, columns, types, primary keys, and foreign-key navigation from the live catalog.

<div align="center">

<a href="https://liteorm.com"><img src="https://liteorm.com/liteorm-studio-1-dark.png" alt="LiteORM Studio — a browser database admin GUI" width="900" /></a>

</div>

```go
import (
	"context"
	"net/http"

	"liteorm.org/dialect/sqlite"
	"liteorm.org/studio"
)

db, _ := sqlite.Open(context.Background(), "app.db")
defer db.Close()

// Mount anywhere; wrap with your own auth.
http.Handle("/studio/", http.StripPrefix("/studio", studio.Handler(db)))
http.ListenAndServe(":8080", nil)
```

Then open `http://localhost:8080/studio/`. For a full tour of every feature, see the **[feature guide](docs/guide.md)**.

## Install

```sh
go get liteorm.org/studio
```

The library depends only on the driver-free LiteORM core — you pass it an already-opened `*liteorm.DB`, so your build carries only the database driver you actually use. The compiled UI is embedded, so there is nothing to build or serve separately.

## Mounting

`studio.Handler(db, opts...)` returns a plain `http.Handler`, so it drops into the stdlib mux, `chi`, `echo`, or `gin` via its `http.Handler` adapter — and you wrap it with whatever authentication middleware you already have. Mount it at a sub-path with `http.StripPrefix`; the UI uses relative URLs, so visit the mount path with a trailing slash.

## Options

- **`WithModels(models ...any)`** — register your LiteORM models for model-aware introspection. Optional and purely additive: belongs-to relations refine foreign-key navigation, and Go field types refine datatypes the catalog can't express (a `bool` stored as an integer shows as a boolean). Unregistered tables still work from the catalog alone.
- **`WithReadOnly()`** — disable every write (insert / update / delete and write SQL). Write endpoints return a clear `403`.
- **`WithDisableSQL()`** — remove the raw SQL editor.
- **`WithAI(fn)`** — light up the AI features (see below). Omitted by default.

## Plug into an existing database

You do not need any Go models — give the studio a connection to a database your app already owns and it works from live catalog introspection on every dialect: tables, columns, types, primary keys (so rows are editable), and foreign-key navigation (follow a `category_id` to its category). Introspection is schema-wide — one query for all columns and one for all foreign keys — so it scales to schemas with hundreds of tables.

```go
db, _ := mysql.Open(ctx, "user:pass@tcp(host:3306)/app")
http.Handle("/studio/", http.StripPrefix("/studio", studio.Handler(db))) // no models
```

The runnable demos under [`cmd/`](cmd/) show the whole pattern end to end — each applies a plain SQL migration to an existing database and serves the studio over it with no models registered: `cmd/studio-demo` (SQLite), `cmd/studio-demo-mysql`, `cmd/studio-demo-postgres`, `cmd/studio-demo-mssql`. Run one with `just demo-mysql` (or `demo-postgres` / `demo-mssql`); each reads its connection string from an environment variable, so point it at any running database of that dialect.

## What you get

- **Browse & query** — page, sort, filter (type-aware operators), and full-table-search the data grid; follow foreign keys to related rows.
- **Edit** — inline type-aware cell editors with atomic staged saves; insert and delete rows.
- **SQL editor** — run read or write SQL with a result grid (schema-aware autocomplete).
- **Import / export** — export any table or the whole database to CSV, JSON, or SQL (whole-database CSV is a zip of per-table files); import CSV / JSON / SQL files, each in one transaction.
- **System info** — a page of connection and database details: dialect, server version, connection-pool stats, and per-dialect database/server settings, collations, and pragmas.
- **Theme** — a system / light / dark switch, persisted; the whole tool themes, chrome and grid alike.
- **AI** (opt-in) — natural-language filters, English-to-SQL, automatic result charts, and query analysis.

## AI features

One hook lights up the AI affordances; the studio is LLM-agnostic. You supply a function that receives the prompt the UI assembled (column names and types as context, never row data) and returns the model's text — so your API key stays on the server and any provider works:

```go
studio.Handler(db, studio.WithAI(func(ctx context.Context, req studio.AIRequest) (string, error) {
	// call your model with req.Prompt, return its text
}))
```

`cmd/studio-demo` wires this to Claude as a worked example (enabled when `ANTHROPIC_API_KEY` is set).

## Security

The studio is an admin surface with a raw-SQL escape hatch — treat it like one:

- **Authenticate it.** It ships no auth of its own; wrap the handler with your middleware and never expose it unauthenticated on a public address.
- **Narrow it.** Use `WithReadOnly()` for a browse-only console and `WithDisableSQL()` to remove the SQL editor where it isn't needed.
- **Lock it for public demos.** Build with `-tags studio_readonly` to force read-only at compile time, regardless of options — write endpoints refuse with a `403` and the SQL editor rejects any non-read statement, so a misconfigured or anonymous deploy cannot mutate the database. `studio.Hardened()` reports whether the binary was built this way.

Column and table names from the client are validated against the live schema before they reach SQL, and values are always bound as parameters.

## Development

`just` recipes drive everything: `just build`, `just test`, and `just demo` / `just demo-readonly` / `just demo-mysql` / `just demo-postgres` / `just demo-mssql` to run a demo. The embedded UI lives under [`web/`](web/) — its `dist/` bundle is generated and committed (do not hand-edit it; see [`web/README.md`](web/README.md)).

## License

Apache 2.0 — see [LICENSE](LICENSE).
