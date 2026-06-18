# LiteORM Studio — feature guide

LiteORM Studio is an embedded **database admin GUI** for any LiteORM-backed database, shipped as a single `net/http` handler. This guide walks through everything it does. For the quick start and installation, see the [README](../README.md); for the Go API, see [`pkg.go.dev/liteorm.org/studio`](https://pkg.go.dev/liteorm.org/studio).

## Contents

- [How it works](#how-it-works)
- [Mounting and configuration](#mounting-and-configuration)
- [Browsing data](#browsing-data)
- [Editing data](#editing-data)
- [The SQL editor](#the-sql-editor)
- [Schema visualizer](#schema-visualizer)
- [Import and export](#import-and-export)
- [System information](#system-information)
- [Theming](#theming)
- [AI features](#ai-features)
- [Introspection: catalog vs. model-aware](#introspection-catalog-vs-model-aware)
- [Security and access control](#security-and-access-control)
- [Demos](#demos)

## How it works

You pass `studio.Handler` an already-opened `*liteorm.DB` and mount the returned `http.Handler` in your own server, behind your own authentication. The studio never opens a connection itself and depends only on the driver-free LiteORM core, so it carries no database drivers of its own — your build keeps whatever backend you already use. The browser UI is embedded in the Go binary (there is nothing to build or serve separately) and talks to the handler over a small JSON REST API, so the whole studio is one self-contained dependency.

Everything the studio shows comes from **live introspection** of the connected database — it reads the schema on load and on refresh, so it always reflects the real database, not a cached model. It works with **no Go models at all** (see [Introspection](#introspection-catalog-vs-model-aware)).

## Mounting and configuration

```go
http.Handle("/studio/", http.StripPrefix("/studio", studio.Handler(db,
	studio.WithModels(&User{}, &Post{}), // optional
)))
```

The handler is configured with options:

- **`WithModels(models ...any)`** — register your LiteORM models so introspection is model-aware (see below). Optional and purely additive.
- **`WithReadOnly()`** — disable every write: inserts, updates, deletes, imports, and write SQL. The write endpoints return a clear `403`.
- **`WithDisableSQL()`** — remove the raw SQL editor entirely.
- **`WithAI(fn)`** — enable the AI features, backed by a function you supply (see [AI features](#ai-features)).

Read-only can also be locked at **compile time** with the `studio_readonly` build tag — `go build -tags studio_readonly` forces it on regardless of options, so a misconfigured or anonymous deploy cannot mutate the database. `studio.Hardened()` reports whether a binary was built that way.

## Browsing data

The sidebar lists every table in the schema; selecting one opens its rows in a data grid.

- **Paging** — rows load a page at a time, with a total count, so large tables stay responsive.
- **Sorting** — click a column header to sort by it; sort by more than one column at once.
- **Filtering** — build filters from type-aware operators: `=`, `!=`, `>`, `>=`, `<`, `<=`, `is null`, `is not null`, `like`, `not like` (and `ilike` / `not ilike` on Postgres). Combine conditions into groups joined by AND or OR. The studio validates every column name against the live schema and binds every value as a parameter before it reaches SQL.
- **Full-table search** — type a term to search across all of a table's columns at once, without naming a column.
- **Column controls** — reorder, pin, and hide columns; the grid remembers your layout per table.
- **Foreign-key navigation** — a column that references another table renders as a link; click it to jump to the referenced row. This works on every dialect from catalog introspection alone — no models required.

## Editing data

The grid is a spreadsheet-style editor.

- **Inline, type-aware cell editors** — edit a cell in place with an editor matched to its type: text, numbers, booleans (as a checkbox), dates and timestamps, JSON, and so on. Nullability, defaults, and required-ness come from introspection, so the editor knows which fields you must supply.
- **Staged, atomic saves** — edits are staged and applied together in a single transaction, so a multi-cell change either lands completely or not at all. Constraint violations surface as normalized errors.
- **Insert and delete rows** — add new rows (with the auto-increment / default columns handled for you) and delete rows. Editing a row needs the table's **primary key**, which the studio detects from the catalog; rows in a table with no primary key are read-only.

All write affordances disappear under `WithReadOnly()` (and the `studio_readonly` build tag), and an attempted edit then returns an accurate read-only error rather than failing silently.

## The SQL editor

Run read or write SQL directly against the database, with a result grid for `SELECT`s and a rows-affected count for writes. The editor has **syntax highlighting** and **schema-aware autocomplete** keyed to the connected dialect (so table and column names complete correctly on SQLite, Postgres, MySQL, or SQL Server).

Under `WithReadOnly()`, the editor still runs reads but refuses any write — including a write smuggled inside a `WITH …` CTE — with a `403`. `WithDisableSQL()` removes the editor entirely.

## Schema visualizer

The studio draws an entity-relationship diagram of your tables and the foreign keys between them, so you can see the shape of the schema at a glance. The relationships come from the same introspection that powers foreign-key navigation, so the diagram is populated even for a database the studio has never seen a Go model for.

## Import and export

A LiteORM toolbar above the grid adds bulk import and export, which the grid alone does not provide.

- **Export** — download any single table or the whole database as **CSV**, **JSON**, or **SQL**. A whole-database CSV export is delivered as a zip of one file per table.
- **Import** — upload **CSV**, **JSON** (a single-table array or a multi-table object), or **SQL** files. Each import runs in **one transaction** over LiteORM's binder, with normalized constraint errors. Import is disabled under `WithReadOnly()`, and the SQL import format is additionally disabled under `WithDisableSQL()` (it executes statements). Export is always available.

## System information

A "System info" page surfaces everything the backend can tell you about the connection and database, organized into cards:

- **Overview** — dialect, default schema, server version, access mode (read/write or read-only), and whether the SQL editor and AI are enabled.
- **Connection pool** — open / in-use / idle connections, the configured maximum, and wait statistics.
- **Per-dialect details** — the connected database's character set / encoding, collation, size, and table count, plus key server settings. SQLite additionally lists attached databases (with file paths), a curated set of pragmas, and the available collations; Postgres lists installed extensions; SQL Server reports its edition and product level.

The page is read-only (it issues only catalog reads), so it is available in every mode.

## Theming

A theme switch in the header offers **system**, **light**, and **dark**, and your choice is remembered. The whole tool themes together — the chrome and the data grid alike — in LiteORM's palette. The header logo and wordmark link out to the LiteORM site.

## AI features

When you provide an AI function with `WithAI`, the studio lights up four assistant features:

- **Natural-language filters** — describe the rows you want in plain English and get a filter applied to the grid.
- **English-to-SQL** — describe a query in plain English and get SQL in the editor.
- **Result charts** — turn a SQL result set into a chart automatically.
- **Query analysis** — get an explanation or assessment of a query.

The studio is **model-agnostic**: you supply `func(ctx, studio.AIRequest) (string, error)`, and it hands you the prompt it assembled — column names and types as context, **never row data** — and uses the text you return. Your API key stays on the server; the browser only calls the studio, which proxies to your function. Wire it to any provider:

```go
studio.Handler(db, studio.WithAI(func(ctx context.Context, req studio.AIRequest) (string, error) {
	// send req.Prompt to your model of choice; return its text
}))
```

The bundled `cmd/studio-demo` shows this wired to Claude as a worked example (enabled when `ANTHROPIC_API_KEY` is set). When no AI function is configured, the AI affordances stay hidden.

## Introspection: catalog vs. model-aware

The studio works two ways, and they compose:

- **Catalog introspection (no models).** Point the studio at any database and it reads the live catalog: tables, columns, types, **primary keys** (so rows are editable), and **foreign keys** (so cells navigate). This runs **schema-wide** — one query for every column and one for every foreign key across the whole schema — so it scales to schemas with hundreds of tables without a per-table round trip. It is implemented for SQLite, Postgres, MySQL, and SQL Server, so the "plug it into a database your app already owns" path works on every backend with no Go code describing the schema.
- **Model-aware introspection (`WithModels`).** Register your LiteORM models and the studio layers them on top of the catalog: Go field types refine datatypes the catalog can't express (a `bool` stored as an integer is shown as a boolean, a `time.Time` as a datetime), and model relations refine foreign-key navigation. This is purely additive — unregistered tables still work from the catalog alone.

## Security and access control

The studio is an admin surface with a raw-SQL escape hatch. Treat it accordingly:

- **Authenticate it.** It ships no authentication of its own — wrap the handler with your middleware and never expose it unauthenticated on a public address.
- **Narrow it.** `WithReadOnly()` gives a browse-only console; `WithDisableSQL()` removes the SQL editor; together they shrink the surface to read-only browsing.
- **Lock it for public demos.** The `studio_readonly` build tag forces read-only at compile time, which no runtime configuration can loosen — write endpoints refuse, import is off, and the SQL editor rejects any non-read statement. Combined with an in-memory database, this makes a public demo that cannot be broken or mutated.
- **Defense in depth.** Client-supplied table and column names are validated against the live schema before they reach SQL, and values are always bound as parameters.

## Demos

The runnable programs under [`cmd/`](../cmd/) are the fastest way to see the studio, and each is also a template for the "plug into an existing database, no models" pattern:

- **`cmd/studio-demo`** — SQLite with a seeded sample schema and the Claude-backed AI hook (`just demo`); a read-only variant via `just demo-readonly`.
- **`cmd/studio-demo-mysql`**, **`cmd/studio-demo-postgres`**, **`cmd/studio-demo-mssql`** — each applies a plain SQL migration to an existing database of that dialect and serves the studio over it with **no models registered** (`just demo-mysql` / `demo-postgres` / `demo-mssql`). Point any of them at your own database with the matching DSN environment variable.
