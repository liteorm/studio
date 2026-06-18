package studio

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"sort"
	"strings"

	liteorm "liteorm.org"
	"liteorm.org/orm"
)

// Import/export are features the embedded UI doesn't provide; the studio's own
// toolbar (studio/web/src/Toolbar.tsx) drives these endpoints. CSV/JSON/SQL are
// handled with the standard library so the studio module stays dependency-light;
// imports run in one transaction (atomic), and the SQL format is additionally
// gated by DisableSQL since it executes user-authored statements.

// --- import ---

func (s *server) handleImport(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("studio: a file is required"))
		return
	}
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(file)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	table := r.FormValue("table")
	format := strings.ToLower(r.FormValue("format"))
	if format == "" {
		format = strings.TrimPrefix(strings.ToLower(filepath.Ext(header.Filename)), ".")
	}
	if format == "sql" && s.cfg.DisableSQL {
		writeErr(w, http.StatusForbidden, errors.New("studio: SQL import is disabled (DisableSQL)"))
		return
	}

	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	res, err := s.runImport(ctx, tx, format, table, content)
	if err != nil {
		_ = tx.Rollback(ctx)
		writeErr(w, statusFor(err), err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, res)
}

func (s *server) runImport(ctx context.Context, sess liteorm.Session, format, table string, content []byte) (*importResult, error) {
	switch format {
	case "csv":
		if table == "" {
			return nil, errors.New("studio: a target table is required for CSV import")
		}
		n, err := s.importCSV(ctx, sess, table, content)
		if err != nil {
			return nil, err
		}
		return &importResult{RowsInserted: n, TablesAffected: []string{table}}, nil
	case "json":
		return s.importJSON(ctx, sess, table, content)
	case "sql":
		if s.cfg.DisableSQL {
			return nil, errors.New("studio: SQL import is disabled (DisableSQL)")
		}
		return s.importSQL(ctx, sess, content)
	default:
		return nil, fmt.Errorf("studio: unsupported import format %q (use csv, json, or sql)", format)
	}
}

func (s *server) importCSV(ctx context.Context, sess liteorm.Session, table string, content []byte) (int64, error) {
	cols, err := s.tableColumns(ctx, sess, table)
	if err != nil {
		return 0, err
	}
	valid := validColumnSet(cols)
	rd := csv.NewReader(bytes.NewReader(content))
	rd.FieldsPerRecord = -1
	headers, err := rd.Read()
	if err != nil {
		return 0, fmt.Errorf("studio: reading CSV header: %w", err)
	}
	var count int64
	for {
		rec, err := rd.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, fmt.Errorf("studio: reading CSV: %w", err)
		}
		row := map[string]any{}
		for i, h := range headers {
			name := strings.TrimSpace(h)
			if i < len(rec) && valid[name] && rec[i] != "" {
				row[name] = rec[i]
			}
		}
		if len(row) == 0 {
			continue
		}
		if err := s.insertOne(ctx, sess, table, row, valid); err != nil {
			return 0, err
		}
		count++
	}
	return count, nil
}

func (s *server) importJSON(ctx context.Context, sess liteorm.Session, table string, content []byte) (*importResult, error) {
	// Multi-table object: { "users": [ {row}, ... ], ... }
	var multi map[string][]map[string]any
	if err := json.Unmarshal(content, &multi); err == nil && len(multi) > 0 {
		var total int64
		var tables []string
		for tname, rows := range multi {
			cols, err := s.tableColumns(ctx, sess, tname)
			if err != nil {
				return nil, err
			}
			valid := validColumnSet(cols)
			for _, row := range rows {
				if err := s.insertOne(ctx, sess, tname, row, valid); err != nil {
					return nil, err
				}
				total++
			}
			tables = append(tables, tname)
		}
		sort.Strings(tables)
		return &importResult{RowsInserted: total, TablesAffected: tables}, nil
	}

	// Single-table array: [ {row}, ... ] — needs an explicit target table.
	if table == "" {
		return nil, errors.New("studio: a target table is required for a single-table JSON array")
	}
	var rows []map[string]any
	if err := json.Unmarshal(content, &rows); err != nil {
		return nil, fmt.Errorf("studio: invalid JSON: %w", err)
	}
	cols, err := s.tableColumns(ctx, sess, table)
	if err != nil {
		return nil, err
	}
	valid := validColumnSet(cols)
	var count int64
	for _, row := range rows {
		if err := s.insertOne(ctx, sess, table, row, valid); err != nil {
			return nil, err
		}
		count++
	}
	return &importResult{RowsInserted: count, TablesAffected: []string{table}}, nil
}

func (s *server) importSQL(ctx context.Context, sess liteorm.Session, content []byte) (*importResult, error) {
	stmts := splitSQL(string(content))
	tables := map[string]bool{}
	var count int64
	for _, stmt := range stmts {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		// Only INSERT statements, for safety.
		if !strings.HasPrefix(strings.ToUpper(stmt), "INSERT") {
			continue
		}
		if t := insertTarget(stmt); t != "" {
			tables[t] = true
		}
		if _, err := sess.ExecContext(ctx, stmt); err != nil {
			return nil, err
		}
		count++
	}
	var names []string
	for t := range tables {
		names = append(names, t)
	}
	sort.Strings(names)
	return &importResult{RowsInserted: count, TablesAffected: names}, nil
}

// insertOne inserts a single column→value map into table, filtered to valid
// columns, building a portable parameterized INSERT.
func (s *server) insertOne(ctx context.Context, sess liteorm.Session, table string, row map[string]any, valid map[string]bool) error {
	b := newBinder(sess)
	var names, phs []string
	for _, k := range sortedKeys(row) {
		if !valid[k] {
			continue
		}
		names = append(names, qi(sess, k))
		phs = append(phs, b.place(row[k]))
	}
	if len(names) == 0 {
		return nil // nothing valid to insert for this row; skip silently
	}
	sql := "INSERT INTO " + qi(sess, table) + " (" + strings.Join(names, ", ") + ") VALUES (" + strings.Join(phs, ", ") + ")"
	_, err := sess.ExecContext(ctx, sql, b.args...)
	return err
}

// splitSQL splits a script into statements on semicolons, respecting single
// quotes (so a ';' inside a string literal does not split).
func splitSQL(s string) []string {
	var out []string
	var cur strings.Builder
	inStr := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\'':
			// handle '' escape inside a string
			if inStr && i+1 < len(s) && s[i+1] == '\'' {
				cur.WriteByte(c)
				cur.WriteByte(s[i+1])
				i++
				continue
			}
			inStr = !inStr
			cur.WriteByte(c)
		case c == ';' && !inStr:
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	if strings.TrimSpace(cur.String()) != "" {
		out = append(out, cur.String())
	}
	return out
}

// insertTarget extracts the lowercased table name from "INSERT INTO <table> ...".
func insertTarget(stmt string) string {
	fields := strings.Fields(stmt)
	if len(fields) >= 3 && strings.EqualFold(fields[0], "insert") && strings.EqualFold(fields[1], "into") {
		name := fields[2]
		name = strings.TrimLeft(name, "`\"[")
		if i := strings.IndexAny(name, "`\"[]("); i >= 0 {
			name = name[:i]
		}
		return strings.ToLower(name)
	}
	return ""
}

// --- export ---

func (s *server) handleExport(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	table := r.URL.Query().Get("table")
	format := strings.ToLower(r.URL.Query().Get("format"))
	if format == "" {
		format = "json"
	}

	if table != "" {
		rows, err := queryMaps(ctx, s.db, "SELECT * FROM "+qi(s.db, table))
		if err != nil {
			writeErr(w, statusFor(err), err)
			return
		}
		cols, _ := s.tableColumns(ctx, s.db, table)
		colNames := columnNames(cols)
		switch format {
		case "csv":
			download(w, table+".csv", "text/csv; charset=utf-8")
			_ = writeCSV(w, colNames, rows)
		case "json":
			download(w, table+".json", "application/json")
			enc := json.NewEncoder(w)
			enc.SetIndent("", "  ")
			_ = enc.Encode(map[string]any{"table": table, "rows": rows})
		case "sql":
			download(w, table+".sql", "application/sql; charset=utf-8")
			writeSQLDump(w, s.db, table, colNames, rows)
		default:
			writeErr(w, http.StatusBadRequest, fmt.Errorf("studio: unsupported export format %q", format))
		}
		return
	}

	// Whole database.
	tables, err := orm.IntrospectTables(ctx, s.db)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	switch format {
	case "json":
		download(w, "database.json", "application/json")
		out := map[string]any{}
		for _, t := range tables {
			rows, _ := queryMaps(ctx, s.db, "SELECT * FROM "+qi(s.db, t))
			out[t] = rows
		}
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{"tables": out})
	case "sql":
		download(w, "database.sql", "application/sql; charset=utf-8")
		for _, t := range tables {
			rows, _ := queryMaps(ctx, s.db, "SELECT * FROM "+qi(s.db, t))
			cols, _ := s.tableColumns(ctx, s.db, t)
			writeSQLDump(w, s.db, t, columnNames(cols), rows)
			_, _ = io.WriteString(w, "\n")
		}
	case "csv":
		download(w, "database.zip", "application/zip")
		zw := zip.NewWriter(w)
		for _, t := range tables {
			rows, _ := queryMaps(ctx, s.db, "SELECT * FROM "+qi(s.db, t))
			cols, _ := s.tableColumns(ctx, s.db, t)
			f, err := zw.Create(t + ".csv")
			if err != nil {
				continue
			}
			_ = writeCSV(f, columnNames(cols), rows)
		}
		_ = zw.Close()
	default:
		writeErr(w, http.StatusBadRequest, fmt.Errorf("studio: unsupported export format %q", format))
	}
}

func download(w http.ResponseWriter, filename, contentType string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", "attachment; filename="+filename)
}

func columnNames(cols []orm.ColumnInfo) []string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = c.Name
	}
	return out
}

// writeCSV writes a header row + data rows, sanitizing formula-injection cells.
func writeCSV(w io.Writer, colNames []string, rows []map[string]any) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(colNames); err != nil {
		return err
	}
	rec := make([]string, len(colNames))
	for _, row := range rows {
		for i, c := range colNames {
			rec[i] = csvCell(row[c])
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func csvCell(v any) string {
	if v == nil {
		return ""
	}
	s := fmt.Sprintf("%v", v)
	// Neutralize spreadsheet formula injection.
	if len(s) > 0 && strings.IndexByte("=+-@", s[0]) >= 0 {
		s = "'" + s
	}
	return s
}

func writeSQLDump(w io.Writer, sess liteorm.Session, table string, colNames []string, rows []map[string]any) {
	if len(rows) == 0 {
		return
	}
	for _, row := range rows {
		var cs, vs []string
		for _, c := range colNames {
			v, ok := row[c]
			if !ok || v == nil {
				continue
			}
			cs = append(cs, qi(sess, c))
			vs = append(vs, sqlLiteral(v))
		}
		if len(cs) == 0 {
			continue
		}
		_, _ = fmt.Fprintf(w, "INSERT INTO %s (%s) VALUES (%s);\n", qi(sess, table), strings.Join(cs, ", "), strings.Join(vs, ", "))
	}
}

func sqlLiteral(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case bool:
		if x {
			return "1"
		}
		return "0"
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return fmt.Sprintf("%d", x)
	case float32, float64:
		return fmt.Sprintf("%v", x)
	case string:
		return "'" + strings.ReplaceAll(x, "'", "''") + "'"
	default:
		return "'" + strings.ReplaceAll(fmt.Sprintf("%v", x), "'", "''") + "'"
	}
}
