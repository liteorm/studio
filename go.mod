// Module liteorm.org/studio — a pluggable, framework-agnostic database studio
// (admin GUI) for liteorm, exposed as a stdlib http.Handler. The built frontend
// (adapted from Prisma Studio) is embedded from web/dist. The studio package
// itself depends only on the driver-free liteorm core (you pass it an opened
// *liteorm.DB); its tests pull in the SQLite backend. The runnable demo is a
// separate module (cmd/studio-demo) so its Claude/AI dependency stays out of
// this module's graph.
module liteorm.org/studio

go 1.26.0

require (
	liteorm.org v0.16.0
	liteorm.org/dialect/sqlite v0.16.0
)

require (
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.2.2 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	golang.org/x/crypto v0.62.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	gosqlite.org v0.17.0 // indirect
	gosqlite.org/vfs/crypto v0.17.0 // indirect
	lukechampine.com/adiantum v1.1.1 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
	modernc.org/sqlite v1.64.0 // indirect
)
