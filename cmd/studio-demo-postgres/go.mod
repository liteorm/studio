// Module liteorm.org/studio/cmd/studio-demo-postgres — a runnable demo that plugs
// the studio into an existing Postgres database with no Go models. A separate
// module so its Postgres driver dependency stays out of the studio library module.
module liteorm.org/studio/cmd/studio-demo-postgres

go 1.25.0

require (
	liteorm.org v0.13.0
	liteorm.org/dialect/postgres v0.13.0
	liteorm.org/studio v0.13.0
)

require (
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/pgx/v5 v5.7.6 // indirect
	github.com/jackc/puddle/v2 v2.2.2 // indirect
	golang.org/x/crypto v0.53.0 // indirect
	golang.org/x/sync v0.21.0 // indirect
	golang.org/x/text v0.38.0 // indirect
)
