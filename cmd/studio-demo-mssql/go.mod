// Module liteorm.org/studio/cmd/studio-demo-mssql — a runnable demo that plugs the
// studio into an existing SQL Server database with no Go models. A separate module
// so its SQL Server driver dependency stays out of the studio library module.
module liteorm.org/studio/cmd/studio-demo-mssql

go 1.26.0

require (
	liteorm.org v0.15.0
	liteorm.org/dialect/mssql v0.15.0
	liteorm.org/studio v0.13.0
)

require (
	github.com/golang-sql/civil v0.0.0-20220223132316-b832511892a9 // indirect
	github.com/golang-sql/sqlexp v0.1.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/microsoft/go-mssqldb v1.12.0 // indirect
	github.com/shopspring/decimal v1.6.0 // indirect
	golang.org/x/crypto v0.62.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	gosqlite.org v0.14.0 // indirect
	gosqlite.org/vfs/crypto v0.14.0 // indirect
)
