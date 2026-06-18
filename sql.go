package studio

import (
	"errors"
	"net/http"
	"strings"

	liteorm "liteorm.org"
)

func (s *server) handleRaw(w http.ResponseWriter, r *http.Request) {
	var req rawRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	sql := strings.TrimSpace(req.SQL)
	if sql == "" {
		writeErr(w, http.StatusBadRequest, errors.New("studio: empty SQL"))
		return
	}
	ctx := r.Context()
	if isReadSQL(sql) {
		// In read-only mode a read-looking prefix must not smuggle a write past
		// the classifier — e.g. `WITH x AS (...) DELETE FROM t` (DML in a CTE).
		if s.cfg.ReadOnly && hasWriteVerb(sql) {
			writeErr(w, http.StatusForbidden, errReadOnlyWrite)
			return
		}
		rows, err := queryMaps(ctx, s.db, sql)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, rawResult{RowCount: len(rows), Rows: rows, Query: queryEcho{SQL: sql, Parameters: []any{}}})
		return
	}
	if s.cfg.ReadOnly {
		writeErr(w, http.StatusForbidden, errReadOnlyWrite)
		return
	}
	res, err := s.db.ExecContext(ctx, sql)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, rawResult{RowCount: int(res.RowsAffected()), Rows: []map[string]any{}, Query: queryEcho{SQL: sql, Parameters: []any{}}})
}

// isReadSQL reports whether a statement is a read (so it is allowed in read-only
// mode and returns rows).
func isReadSQL(sql string) bool {
	head := strings.ToUpper(strings.TrimSpace(sql))
	for _, kw := range []string{"SELECT", "WITH", "PRAGMA", "EXPLAIN", "SHOW", "VALUES", "DESCRIBE"} {
		if strings.HasPrefix(head, kw) {
			return true
		}
	}
	return false
}

var errReadOnlyWrite = errors.New("studio: write statements are disabled (read-only mode)")

// hasWriteVerb reports whether sql contains a data- or schema-mutating keyword as
// a standalone token, ignoring string literals and quoted identifiers. It is the
// read-only backstop for statements isReadSQL admits by prefix (WITH/PRAGMA): a
// CTE that wraps a DELETE/UPDATE/INSERT is still a write. Tokenization is
// identifier-aware (underscores and digits stay attached), so ordinary column
// names like created_at or delete_flag are not mistaken for the keyword.
func hasWriteVerb(sql string) bool {
	isWord := func(r rune) bool {
		return r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_'
	}
	for _, tok := range strings.FieldsFunc(strings.ToUpper(stripSQLLiterals(sql)), func(r rune) bool { return !isWord(r) }) {
		switch tok {
		case "INSERT", "UPDATE", "DELETE", "REPLACE", "UPSERT",
			"DROP", "ALTER", "CREATE", "TRUNCATE", "REINDEX", "VACUUM", "ATTACH", "DETACH":
			return true
		}
	}
	return false
}

// stripSQLLiterals blanks out single-quoted strings and double/backtick-quoted
// identifiers so their contents can't be mistaken for keywords by hasWriteVerb.
func stripSQLLiterals(sql string) string {
	var b strings.Builder
	var quote rune
	for _, r := range sql {
		if quote != 0 {
			if r == quote {
				quote = 0
			}
			continue
		}
		switch r {
		case '\'', '"', '`':
			quote = r
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (s *server) handleSQLSchema(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	intro, err := s.introspect(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	ns := map[string]map[string][]string{}
	for schemaName, sc := range intro.Schemas {
		tables := map[string][]string{}
		for tname, t := range sc.Tables {
			colNames := make([]string, 0, len(t.Columns))
			for cn := range t.Columns {
				colNames = append(colNames, cn)
			}
			tables[tname] = colNames
		}
		ns[schemaName] = tables
	}
	writeJSON(w, sqlSchemaResult{
		DefaultSchema: s.db.Dialect().DefaultSchema(),
		Dialect:       editorDialect(s.db.Dialect().Name()),
		Namespace:     ns,
		Version:       "1",
	})
}

// handleSQLLint is a stub for now (no diagnostics); the SQL editor degrades to
// highlighting + autocomplete without it. A later phase wires EXPLAIN-based lint.
func (s *server) handleSQLLint(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, sqlLintResult{Diagnostics: []lintDiagnostic{}})
}

// editorDialect maps liteorm's dialect name to the SQL-editor dialect id the UI
// expects (CodeMirror language). MSSQL has no dedicated id; fall back to sqlite.
func editorDialect(name string) string {
	switch name {
	case "postgres":
		return "postgresql"
	case "mysql":
		return "mysql"
	default:
		return "sqlite"
	}
}

// statusFor maps an error to an HTTP status: constraint violations are the
// client's data problem (400); everything else is 500.
func statusFor(err error) int {
	switch {
	case errors.Is(err, liteorm.ErrUniqueViolation),
		errors.Is(err, liteorm.ErrForeignKey),
		errors.Is(err, liteorm.ErrNotNull),
		errors.Is(err, liteorm.ErrCheck):
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}
