# liteorm.org/studio — common tasks. Run `just` (or `just --list`) to see them.
#
# Studio is its own repo (vanity module `liteorm.org/studio`). The committed
# go.mod files require liteorm.org (core + dialects) at a real tag and carry NO
# filesystem replaces, so the module is publishable as-is. Until liteorm.org is
# served by a module proxy, a git-ignored `go.work` resolves the core, dialects,
# and gosqlite from the sibling `../liteorm` checkout — run `just workspace` to
# (re)create it, and `just pin-liteorm vX.Y.Z` to bump the pinned version.

set dotenv-load := true

# List available recipes.
default:
    @just --list

# Build the library and every demo module.
build:
    #!/usr/bin/env bash
    set -euo pipefail
    go build ./...
    for d in cmd/studio-demo cmd/studio-demo-mysql cmd/studio-demo-postgres cmd/studio-demo-mssql; do
        go -C "$d" build ./...
    done

# Run the tests (the SQLite-backed suite; live PG/MySQL/MSSQL gated by env).
test:
    go test ./...

# NOTE: the frontend bundle is committed to web/dist and embedded by the Go module
# (see web/README.md). This repo ships the committed web/dist + web/fallback —
# there is no UI build step here.

# Run the demo off the committed web/dist (SQLite, with AI if ANTHROPIC_API_KEY is set).
demo:
    cd cmd/studio-demo && go run .

# Run the demo locked read-only at compile time (the studio_readonly build tag) —

# what a public, unbreakable online demo deploys: browse/filter/read-SQL only.
demo-readonly:
    cd cmd/studio-demo && go run -tags studio_readonly .

# Plug the studio into an EXISTING database with no Go models (catalog-only
# introspection: tables, columns, types, primary keys, foreign-key navigation).
# Needs the matching DB running; each demo applies its schema.sql once, then serves

# on its own port (MySQL :8100, Postgres :8101, SQL Server :8102).
demo-mysql:
    cd cmd/studio-demo-mysql && go run .

demo-postgres:
    cd cmd/studio-demo-postgres && go run .

demo-mssql:
    cd cmd/studio-demo-mssql && go run .

# (Re)create the git-ignored local-dev workspace: the studio module, its demos,
# and the sibling liteorm checkout (core, dialects, gosqlite). Run after cloning
# to build against ../liteorm before liteorm.org is published. Point at another
# checkout with `just workspace ../path/to/liteorm`.
workspace liteorm="../liteorm":
    #!/usr/bin/env bash
    set -euo pipefail
    ver=$(awk '$1=="liteorm.org/studio"{print $2; exit}' cmd/studio-demo/go.mod)
    rm -f go.work go.work.sum
    go work init . ./cmd/studio-demo ./cmd/studio-demo-mysql ./cmd/studio-demo-postgres ./cmd/studio-demo-mssql
    go work edit \
        -replace="liteorm.org/studio@${ver}=." \
        -replace="liteorm.org={{liteorm}}" \
        -replace="liteorm.org/dialect/sqlite={{liteorm}}/dialect/sqlite" \
        -replace="liteorm.org/dialect/mysql={{liteorm}}/dialect/mysql" \
        -replace="liteorm.org/dialect/postgres={{liteorm}}/dialect/postgres" \
        -replace="liteorm.org/dialect/mssql={{liteorm}}/dialect/mssql" \
        -replace="gosqlite.org={{liteorm}}/.gosqlite"
    go build ./... >/dev/null
    echo "go.work ready — liteorm at {{liteorm}}, studio ${ver} -> ."

# Pin the liteorm core + dialect dependency to a published version in every go.mod.
# Run once that liteorm version is tagged and proxy-reachable, then commit the
# go.mod changes. Usage: just pin-liteorm v0.9.0
pin-liteorm version:
    #!/usr/bin/env bash
    set -euo pipefail
    v="{{version}}"
    case "$v" in v[0-9]*.[0-9]*.[0-9]*) ;; *) echo "usage: just pin-liteorm vX.Y.Z" >&2; exit 1 ;; esac
    for dir in . cmd/studio-demo cmd/studio-demo-mysql cmd/studio-demo-postgres cmd/studio-demo-mssql; do
        for mod in liteorm.org liteorm.org/dialect/sqlite liteorm.org/dialect/mysql liteorm.org/dialect/postgres liteorm.org/dialect/mssql; do
            if go -C "$dir" mod edit -json | grep -qF "\"$mod\""; then
                go -C "$dir" mod edit -require="$mod@$v"
                echo "  $dir: $mod -> $v"
            fi
        done
    done
    echo "Pinned liteorm core+dialects to $v. Verify with: just build"
