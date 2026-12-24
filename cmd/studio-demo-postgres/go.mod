// Module liteorm.org/studio/cmd/studio-demo-postgres — a runnable demo that plugs
// the studio into an existing Postgres database with no Go models. A separate
// module so its Postgres driver dependency stays out of the studio library module.
module liteorm.org/studio/cmd/studio-demo-postgres

go 1.26.0

require (
	liteorm.org v0.16.0
	liteorm.org/dialect/postgres v0.16.0
	liteorm.org/studio v0.16.0
)

require (
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/pgx/v5 v5.13.0 // indirect
	github.com/jackc/puddle/v2 v2.2.4 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	gosqlite.org v0.14.0 // indirect
	gosqlite.org/vfs/crypto v0.14.0 // indirect
)
