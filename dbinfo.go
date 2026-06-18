package studio

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	liteorm "liteorm.org"
)

// infoSection is one titled group of key/value rows in the system-info page.
type infoSection struct {
	Title string      `json:"title"`
	Rows  [][2]string `json:"rows"`
}

// handleDbInfo answers GET /api/dbinfo with everything the backend can expose
// about the connection and database — dialect, server version, pool stats, and
// (for SQLite) the attached databases, pragmas, and collations. It is read-only
// (PRAGMA/SELECT reads only), so it is available in every mode.
func (s *server) handleDbInfo(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	dialect := s.db.Dialect().Name()
	ds := s.db.Dialect().DefaultSchema()
	if ds == "" {
		ds = "default"
	}

	overview := infoSection{Title: "Overview", Rows: [][2]string{
		{"Dialect", dialect},
		{"Default schema", ds},
	}}
	if v := scalar(ctx, s.db, versionQuery(dialect)); v != "" {
		overview.Rows = append(overview.Rows, [2]string{"Server version", v})
	}
	overview.Rows = append(overview.Rows,
		[2]string{"Access", accessLabel(s.cfg)},
		[2]string{"SQL editor", enabledLabel(!s.cfg.DisableSQL)},
		[2]string{"AI features", enabledLabel(s.cfg.AI != nil)},
	)
	sections := []infoSection{overview}

	if st, ok := s.db.Stats(); ok {
		sections = append(sections, infoSection{Title: "Connection pool", Rows: [][2]string{
			{"Open connections", strconv.Itoa(st.OpenConnections)},
			{"In use", strconv.Itoa(st.InUse)},
			{"Idle", strconv.Itoa(st.Idle)},
			{"Max open", maxOpenLabel(st.MaxOpenConnections)},
			{"Wait count", strconv.FormatInt(st.WaitCount, 10)},
			{"Total wait time", st.WaitDuration.String()},
		}})
	}

	switch dialect {
	case "sqlite":
		sections = append(sections, sqliteSections(ctx, s.db)...)
	case "mysql":
		sections = append(sections, mysqlSections(ctx, s.db)...)
	case "postgres":
		sections = append(sections, postgresSections(ctx, s.db)...)
	case "mssql":
		sections = append(sections, mssqlSections(ctx, s.db)...)
	}

	writeJSON(w, map[string]any{"dialect": dialect, "sections": sections})
}

// sqliteSections returns the SQLite-specific info: attached databases (with file
// paths), a curated set of pragmas, and the available collations.
func sqliteSections(ctx context.Context, sess liteorm.Session) []infoSection {
	var out []infoSection

	if rows, err := queryMaps(ctx, sess, "PRAGMA database_list"); err == nil && len(rows) > 0 {
		sec := infoSection{Title: "Databases"}
		for _, r := range rows {
			file := toStr(r["file"])
			if file == "" {
				file = "(in-memory or temporary)"
			}
			sec.Rows = append(sec.Rows, [2]string{toStr(r["name"]), file})
		}
		out = append(out, sec)
	}

	pragmas := []string{
		"journal_mode", "synchronous", "foreign_keys", "busy_timeout",
		"cache_size", "page_size", "page_count", "freelist_count",
		"encoding", "auto_vacuum", "wal_autocheckpoint", "locking_mode",
		"temp_store", "mmap_size", "secure_delete", "recursive_triggers",
		"user_version", "application_id",
	}
	sec := infoSection{Title: "Pragmas"}
	for _, p := range pragmas {
		if v := scalar(ctx, sess, "PRAGMA "+p); v != "" {
			sec.Rows = append(sec.Rows, [2]string{p, v})
		}
	}
	if len(sec.Rows) > 0 {
		out = append(out, sec)
	}

	if rows, err := queryMaps(ctx, sess, "PRAGMA collation_list"); err == nil && len(rows) > 0 {
		names := make([]string, 0, len(rows))
		for _, r := range rows {
			names = append(names, toStr(r["name"]))
		}
		sort.Strings(names)
		out = append(out, infoSection{Title: "Collations", Rows: [][2]string{
			{"Available", strings.Join(names, ", ")},
		}})
	}

	return out
}

// mysqlSections returns the MySQL-specific info: the current database's character
// set / collation / size, and key server settings.
func mysqlSections(ctx context.Context, sess liteorm.Session) []infoSection {
	var out []infoSection

	db := infoSection{Title: "Database"}
	if name := scalar(ctx, sess, "SELECT DATABASE()"); name != "" {
		db.Rows = append(db.Rows, [2]string{"Name", name})
	}
	if r := scalarRow(ctx, sess, "SELECT DEFAULT_CHARACTER_SET_NAME AS cs, DEFAULT_COLLATION_NAME AS coll FROM information_schema.SCHEMATA WHERE SCHEMA_NAME = DATABASE()"); r != nil {
		db.Rows = append(db.Rows, [2]string{"Character set", toStr(r["cs"])}, [2]string{"Collation", toStr(r["coll"])})
	}
	if r := scalarRow(ctx, sess, "SELECT COUNT(*) AS n, COALESCE(SUM(DATA_LENGTH + INDEX_LENGTH), 0) AS sz FROM information_schema.TABLES WHERE TABLE_SCHEMA = DATABASE() AND TABLE_TYPE = 'BASE TABLE'"); r != nil {
		db.Rows = append(db.Rows, [2]string{"Tables", toStr(r["n"])}, [2]string{"Data size", humanBytes(toStr(r["sz"]))})
	}
	out = appendSection(out, db)

	if r := scalarRow(ctx, sess, `SELECT @@version_comment AS edition, @@default_storage_engine AS engine,
		@@character_set_server AS charset, @@collation_server AS collation, @@time_zone AS tz,
		@@system_time_zone AS systz, @@max_connections AS maxc, @@transaction_isolation AS iso,
		@@autocommit AS autocommit, @@lower_case_table_names AS lctn, @@sql_mode AS sql_mode`); r != nil {
		out = append(out, infoSection{Title: "Server", Rows: [][2]string{
			{"Edition", toStr(r["edition"])},
			{"Default engine", toStr(r["engine"])},
			{"Character set", toStr(r["charset"])},
			{"Collation", toStr(r["collation"])},
			{"Time zone", toStr(r["tz"])},
			{"System time zone", toStr(r["systz"])},
			{"Max connections", toStr(r["maxc"])},
			{"Isolation level", toStr(r["iso"])},
			{"Autocommit", toStr(r["autocommit"])},
			{"Lowercase table names", toStr(r["lctn"])},
			{"SQL mode", toStr(r["sql_mode"])},
		}})
	}
	return out
}

// postgresSections returns the Postgres-specific info: the current database's
// encoding / collation / size, key server settings, and installed extensions.
func postgresSections(ctx context.Context, sess liteorm.Session) []infoSection {
	var out []infoSection

	db := infoSection{Title: "Database"}
	if name := scalar(ctx, sess, "SELECT current_database()"); name != "" {
		db.Rows = append(db.Rows, [2]string{"Name", name})
	}
	if r := scalarRow(ctx, sess, "SELECT pg_encoding_to_char(encoding) AS enc, datcollate AS coll, datctype AS ctype FROM pg_database WHERE datname = current_database()"); r != nil {
		db.Rows = append(db.Rows, [2]string{"Encoding", toStr(r["enc"])}, [2]string{"Collation", toStr(r["coll"])}, [2]string{"Ctype", toStr(r["ctype"])})
	}
	if sz := scalar(ctx, sess, "SELECT pg_size_pretty(pg_database_size(current_database()))"); sz != "" {
		db.Rows = append(db.Rows, [2]string{"Size", sz})
	}
	if n := scalar(ctx, sess, "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_type = 'BASE TABLE'"); n != "" {
		db.Rows = append(db.Rows, [2]string{"Tables", n})
	}
	out = appendSection(out, db)

	if r := scalarRow(ctx, sess, `SELECT current_setting('server_version') AS ver, current_setting('server_encoding') AS senc,
		current_setting('client_encoding') AS cenc, current_setting('TimeZone') AS tz, current_setting('search_path') AS sp,
		current_setting('max_connections') AS maxc, current_setting('shared_buffers') AS sb, current_setting('work_mem') AS wm,
		current_setting('default_transaction_isolation') AS iso`); r != nil {
		out = append(out, infoSection{Title: "Server", Rows: [][2]string{
			{"Version", toStr(r["ver"])},
			{"Server encoding", toStr(r["senc"])},
			{"Client encoding", toStr(r["cenc"])},
			{"Time zone", toStr(r["tz"])},
			{"Search path", toStr(r["sp"])},
			{"Max connections", toStr(r["maxc"])},
			{"Shared buffers", toStr(r["sb"])},
			{"Work mem", toStr(r["wm"])},
			{"Default isolation", toStr(r["iso"])},
		}})
	}

	if ext := scalar(ctx, sess, "SELECT string_agg(extname, ', ' ORDER BY extname) FROM pg_extension"); ext != "" {
		out = append(out, infoSection{Title: "Extensions", Rows: [][2]string{{"Installed", ext}}})
	}
	return out
}

// mssqlSections returns the SQL Server-specific info: the current database's
// collation / recovery model / size, and key server properties.
func mssqlSections(ctx context.Context, sess liteorm.Session) []infoSection {
	var out []infoSection

	db := infoSection{Title: "Database"}
	if name := scalar(ctx, sess, "SELECT DB_NAME()"); name != "" {
		db.Rows = append(db.Rows, [2]string{"Name", name})
	}
	if v := scalar(ctx, sess, "SELECT CONVERT(varchar(128), DATABASEPROPERTYEX(DB_NAME(), 'Collation'))"); v != "" {
		db.Rows = append(db.Rows, [2]string{"Collation", v})
	}
	if v := scalar(ctx, sess, "SELECT CONVERT(varchar(32), DATABASEPROPERTYEX(DB_NAME(), 'Recovery'))"); v != "" {
		db.Rows = append(db.Rows, [2]string{"Recovery model", v})
	}
	if v := scalar(ctx, sess, "SELECT CONVERT(varchar(32), CAST(SUM(size) * 8.0 / 1024 AS DECIMAL(12,1))) + ' MB' FROM sys.database_files"); v != "" {
		db.Rows = append(db.Rows, [2]string{"Size", v})
	}
	if n := scalar(ctx, sess, "SELECT COUNT(*) FROM sys.tables WHERE is_ms_shipped = 0"); n != "" {
		db.Rows = append(db.Rows, [2]string{"Tables", n})
	}
	out = appendSection(out, db)

	if r := scalarRow(ctx, sess, `SELECT CONVERT(varchar(128), SERVERPROPERTY('Edition')) AS edition,
		CONVERT(varchar(128), SERVERPROPERTY('ProductVersion')) AS ver, CONVERT(varchar(128), SERVERPROPERTY('ProductLevel')) AS lvl,
		CONVERT(varchar(128), SERVERPROPERTY('Collation')) AS collation, CONVERT(varchar(8), SERVERPROPERTY('IsClustered')) AS clustered`); r != nil {
		out = append(out, infoSection{Title: "Server", Rows: [][2]string{
			{"Edition", toStr(r["edition"])},
			{"Product version", toStr(r["ver"])},
			{"Product level", toStr(r["lvl"])},
			{"Server collation", toStr(r["collation"])},
			{"Clustered", toStr(r["clustered"])},
		}})
	}
	return out
}

// appendSection adds sec to out only if it has rows.
func appendSection(out []infoSection, sec infoSection) []infoSection {
	if len(sec.Rows) > 0 {
		return append(out, sec)
	}
	return out
}

// scalarRow runs query and returns its first row as a column→value map, or nil.
func scalarRow(ctx context.Context, sess liteorm.Session, query string) map[string]any {
	rows, err := queryMaps(ctx, sess, query)
	if err != nil || len(rows) == 0 {
		return nil
	}
	return rows[0]
}

// humanBytes formats a byte count (given as a numeric string) as B/KiB/MiB/…
func humanBytes(s string) string {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return s
	}
	const unit = 1024
	if n < unit {
		return strconv.FormatInt(n, 10) + " B"
	}
	div, exp := int64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// versionQuery returns a dialect-appropriate server-version query, or "" if none.
func versionQuery(dialect string) string {
	switch dialect {
	case "sqlite":
		return "SELECT sqlite_version()"
	case "postgres", "mysql":
		return "SELECT version()"
	case "mssql":
		return "SELECT @@VERSION"
	default:
		return ""
	}
}

// scalar runs query and returns the first column of the first row as a string,
// or "" on error or empty result.
func scalar(ctx context.Context, sess liteorm.Session, query string) string {
	if query == "" {
		return ""
	}
	rows, err := queryMaps(ctx, sess, query)
	if err != nil || len(rows) == 0 {
		return ""
	}
	for _, v := range rows[0] { // single-column scalar results
		return toStr(v)
	}
	return ""
}

func toStr(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case []byte:
		return string(x)
	case string:
		return x
	default:
		return fmt.Sprint(x)
	}
}

func accessLabel(c Config) string {
	if c.ReadOnly {
		if forcedReadOnly {
			return "read-only (locked at build time)"
		}
		return "read-only"
	}
	return "read/write"
}

func enabledLabel(on bool) string {
	if on {
		return "enabled"
	}
	return "disabled"
}

func maxOpenLabel(n int) string {
	if n <= 0 {
		return "unlimited"
	}
	return strconv.Itoa(n)
}
