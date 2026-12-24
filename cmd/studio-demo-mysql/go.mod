// Module liteorm.org/studio/cmd/studio-demo-mysql — a runnable demo that plugs the
// studio into an existing MySQL database with no Go models. A separate module so
// its MySQL driver dependency stays out of the studio library module's graph.
module liteorm.org/studio/cmd/studio-demo-mysql

go 1.26.0

require (
	github.com/go-sql-driver/mysql v1.11.0
	liteorm.org v0.16.0
	liteorm.org/dialect/mysql v0.16.0
	liteorm.org/studio v0.16.0
)

require (
	filippo.io/edwards25519 v1.2.0 // indirect
	gosqlite.org v0.14.0 // indirect
	gosqlite.org/vfs/crypto v0.14.0 // indirect
)
