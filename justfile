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

# Run every demo module's tests. The MySQL / Postgres / SQL Server demo tests SKIP
# (not fail) when their database is unreachable — start them with `just db-up`.
# Each test's PASS/SKIP line is printed so a skipped backend is visible.
test-demos:
    #!/usr/bin/env bash
    set -euo pipefail
    for d in cmd/studio-demo cmd/studio-demo-mysql cmd/studio-demo-postgres cmd/studio-demo-mssql; do
        echo "== $d"
        go -C "$d" test -count=1 -v ./... | grep -E '^(--- |ok|FAIL|\?)|Skip|not reachable' || true
        go -C "$d" test -count=1 ./... >/dev/null   # authoritative exit status
    done

# Everything: the library suite, the read-only build, and all demos.
test-all: test test-demos
    go test -count=1 -tags studio_readonly ./...

# Start the demo databases the live demo tests expect (MySQL :13306, Postgres
# :15432, SQL Server :11433 — credentials match the tests' default DSNs) and wait
# until each is ready. A port that already accepts connections is reused as-is.
# SQL Server runs as Azure SQL Edge, the multi-arch image that also starts on ARM.
db-up:
    #!/usr/bin/env bash
    set -euo pipefail
    docker info >/dev/null 2>&1 || { echo "Docker daemon not reachable — start Docker first."; exit 1; }
    up() { (exec 3<>/dev/tcp/127.0.0.1/"$1") 2>/dev/null; }
    wait_tcp() {
        for _ in $(seq 1 240); do up "$2" && { echo "  $1 ready on :$2"; return 0; }; sleep 0.5; done
        echo "  $1 TIMEOUT on :$2"; return 1
    }
    # SQL Server accepts TCP before it can log in; wait for its ready log line.
    wait_mssql() {
        for _ in $(seq 1 240); do
            docker logs studio-mssql 2>&1 | grep -qi "SQL Server is now ready for client connections" && { echo "  mssql ready on :11433"; return 0; }
            docker ps --filter name=studio-mssql --filter status=running -q | grep -q . || { echo "  mssql container exited:"; docker logs studio-mssql 2>&1 | tail -4; return 1; }
            sleep 1
        done
        echo "  mssql TIMEOUT"; return 1
    }
    if up 15432; then echo "  postgres already up on :15432"; else
        docker rm -f studio-pg >/dev/null 2>&1 || true
        docker run -d --name studio-pg -e POSTGRES_PASSWORD=pw -p 15432:5432 postgres:16 >/dev/null
        wait_tcp postgres 15432
    fi
    if up 13306; then echo "  mysql already up on :13306"; else
        docker rm -f studio-mysql >/dev/null 2>&1 || true
        docker run -d --name studio-mysql -e MYSQL_ROOT_PASSWORD=pw -p 13306:3306 mysql:8 >/dev/null
        wait_tcp mysql 13306
    fi
    if up 11433; then echo "  mssql already up on :11433"; else
        docker rm -f studio-mssql >/dev/null 2>&1 || true
        docker run -d --name studio-mssql -e ACCEPT_EULA=1 -e 'MSSQL_SA_PASSWORD=Password123!' -p 11433:1433 mcr.microsoft.com/azure-sql-edge:latest >/dev/null
        wait_mssql || true   # don't block the other demos if SQL Server can't start here
    fi

# Remove the containers db-up started (databases it found already running are left alone).
db-down:
    @docker rm -f studio-pg studio-mysql studio-mssql >/dev/null 2>&1 || true
    @echo "studio db containers removed"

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
    # gosqlite is NOT replaced: it (and its gosqlite.org/vfs/crypto submodule) is
    # published, and the sibling's .gosqlite copy keeps vfs/crypto as a plain
    # subdir, so replacing the parent makes that package resolve ambiguously.
    go work edit \
        -replace="liteorm.org/studio@${ver}=." \
        -replace="liteorm.org={{liteorm}}" \
        -replace="liteorm.org/dialect/sqlite={{liteorm}}/dialect/sqlite" \
        -replace="liteorm.org/dialect/mysql={{liteorm}}/dialect/mysql" \
        -replace="liteorm.org/dialect/postgres={{liteorm}}/dialect/postgres" \
        -replace="liteorm.org/dialect/mssql={{liteorm}}/dialect/mssql"
    go build ./... >/dev/null
    echo "go.work ready — liteorm at {{liteorm}}, studio ${ver} -> ."

# Pin the liteorm core + dialect dependency to a published version in every go.mod
# AND refresh go.sum to match. Run once that liteorm version is tagged and
# proxy-reachable, then commit the go.mod/go.sum changes. Usage: just pin-liteorm v0.9.0
pin-liteorm version:
    #!/usr/bin/env bash
    set -euo pipefail
    v="{{version}}"
    case "$v" in v[0-9]*.[0-9]*.[0-9]*) ;; *) echo "usage: just pin-liteorm vX.Y.Z" >&2; exit 1 ;; esac
    liteorm_mods=(liteorm.org liteorm.org/dialect/sqlite liteorm.org/dialect/mysql liteorm.org/dialect/postgres liteorm.org/dialect/mssql)
    for dir in . cmd/studio-demo cmd/studio-demo-mysql cmd/studio-demo-postgres cmd/studio-demo-mssql; do
        json=$(go -C "$dir" mod edit -json)
        present=()
        for mod in "${liteorm_mods[@]}"; do
            if grep -qF "\"$mod\"" <<<"$json"; then
                go -C "$dir" mod edit -require="$mod@$v"   # text-only edit; go.sum untouched
                present+=("$mod")
                echo "  $dir: $mod -> $v"
            fi
        done
        # `go mod edit` never writes go.sum. Refresh it for the pinned modules:
        # GOWORK=off fetches from the proxy (the workspace would mask it), and
        # naming the modules avoids resolving the unpublished liteorm.org/studio
        # that the demos require (the arg-less form chokes on it).
        if [ ${#present[@]} -gt 0 ]; then
            if ! GOWORK=off go -C "$dir" mod download "${present[@]}" 2>/dev/null; then
                echo "    (go.sum NOT refreshed in $dir — is $v published? then run: GOWORK=off go -C $dir mod download ${present[*]})"
            fi
        fi
    done
    echo "Pinned liteorm core+dialects to $v (go.mod + go.sum)."
    echo "For the publishable root, finish a release with 'GOWORK=off go mod tidy' to guarantee a complete go.sum, then 'just build'."

# Pin the demos' liteorm.org/studio self-reference and resync the go.work replace.
# Unlike pin-liteorm this needs NO proxy and touches NO go.sum: studio is resolved
# from `.` via a filesystem replace, so the version need not be published yet — it
# just has to match the tag you'll cut. Usage: just pin-studio v0.13.0
pin-studio version:
    #!/usr/bin/env bash
    set -euo pipefail
    v="{{version}}"
    case "$v" in v[0-9]*.[0-9]*.[0-9]*) ;; *) echo "usage: just pin-studio vX.Y.Z" >&2; exit 1 ;; esac
    for dir in cmd/studio-demo cmd/studio-demo-mysql cmd/studio-demo-postgres cmd/studio-demo-mssql; do
        if go -C "$dir" mod edit -json | grep -qF '"liteorm.org/studio"'; then
            go -C "$dir" mod edit -require="liteorm.org/studio@$v"   # text-only; resolved locally via go.work
            echo "  $dir: liteorm.org/studio -> $v"
        fi
    done
    just workspace   # re-derives the version-specific 'liteorm.org/studio@$v => .' replace from the demos
    echo "Pinned studio self-ref to $v (resolved from . until studio is published)."
