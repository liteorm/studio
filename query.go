package studio

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	liteorm "liteorm.org"
	"liteorm.org/orm"
)

func (s *server) handleQuery(w http.ResponseWriter, r *http.Request) {
	var req queryRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	res, err := s.runQuery(r.Context(), req)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, res)
}

func (s *server) runQuery(ctx context.Context, req queryRequest) (*queryResult, error) {
	tname := req.Table.Name
	cols, err := s.tableColumns(ctx, s.db, tname)
	if err != nil {
		return nil, err
	}

	b := newBinder(s.db)
	where, err := s.buildWhere(tname, req.Filter, req.FullTableSearchTerm, cols, b)
	if err != nil {
		return nil, err
	}

	total, err := queryScalarInt(ctx, s.db, "SELECT count(*) FROM "+qi(s.db, tname)+where, b.args...)
	if err != nil {
		return nil, err
	}

	order := s.buildOrder(tname, req.SortOrder, cols)
	pageSize := clampInt(req.PageSize, 1, 1000, 50)
	offset := max(req.PageIndex*pageSize, 0)
	sql := "SELECT * FROM " + qi(s.db, tname) + where + order +
		" LIMIT " + b.place(pageSize) + " OFFSET " + b.place(offset)

	rows, err := queryMaps(ctx, s.db, sql, b.args...)
	if err != nil {
		return nil, err
	}
	return &queryResult{
		FilteredRowCount: total,
		Rows:             rows,
		Query:            queryEcho{SQL: sql, Parameters: append([]any{}, b.args...)},
	}, nil
}

// tableColumns returns the table's columns (validated to exist), erroring if the
// table is unknown — this is also the guard that keeps a runtime table name from
// being anything other than a real table. It introspects via the given session
// so a mutation running inside a transaction sees the transaction's own view.
func (s *server) tableColumns(ctx context.Context, sess liteorm.Session, tname string) ([]orm.ColumnInfo, error) {
	cols, err := orm.IntrospectColumnsFull(ctx, sess, tname)
	if err != nil {
		return nil, err
	}
	if len(cols) == 0 {
		return nil, fmt.Errorf("studio: unknown or empty table %q", tname)
	}
	return cols, nil
}

func validColumnSet(cols []orm.ColumnInfo) map[string]bool {
	m := make(map[string]bool, len(cols))
	for _, c := range cols {
		m[c.Name] = true
	}
	return m
}

// buildOrder renders a validated ORDER BY clause (unknown columns are ignored).
func (s *server) buildOrder(tname string, items []sortItem, cols []orm.ColumnInfo) string {
	valid := validColumnSet(cols)
	var terms []string
	for _, it := range items {
		if !valid[it.Column] {
			continue
		}
		dir := "ASC"
		if strings.EqualFold(it.Direction, "desc") {
			dir = "DESC"
		}
		terms = append(terms, qi(s.db, it.Column)+" "+dir)
	}
	if len(terms) == 0 {
		return ""
	}
	return " ORDER BY " + strings.Join(terms, ", ")
}

func clampInt(v, lo, hi, def int) int {
	if v < lo || v > hi {
		return def
	}
	return v
}
