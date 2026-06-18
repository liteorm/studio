package studio

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"sort"
	"strings"
	"time"

	liteorm "liteorm.org"
	"liteorm.org/dialect"
	"liteorm.org/orm"
)

func (s *server) handleInsert(w http.ResponseWriter, r *http.Request) {
	var req insertRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	res, err := s.insert(r.Context(), s.db, req)
	if err != nil {
		writeErr(w, statusFor(err), err)
		return
	}
	writeJSON(w, res)
}

func (s *server) insert(ctx context.Context, sess liteorm.Session, req insertRequest) (*insertResult, error) {
	cols, err := s.tableColumns(ctx, sess, req.Table.Name)
	if err != nil {
		return nil, err
	}
	valid := validColumnSet(cols)
	out := &insertResult{Rows: []map[string]any{}}
	for _, row := range req.Rows {
		names, phs := []string{}, []string{}
		b := newBinder(sess)
		for _, k := range sortedKeys(row) {
			if !valid[k] {
				continue
			}
			names = append(names, qi(sess, k))
			phs = append(phs, b.place(row[k]))
		}
		if len(names) == 0 {
			return nil, fmt.Errorf("studio: no valid columns to insert")
		}
		sql := "INSERT INTO " + qi(sess, req.Table.Name) + " (" + strings.Join(names, ", ") + ") VALUES (" + strings.Join(phs, ", ") + ")"
		if s.db.Dialect().Features().Has(dialect.FeatReturning) {
			sql += " RETURNING *"
			rows, err := queryMaps(ctx, sess, sql, b.args...)
			if err != nil {
				return nil, err
			}
			out.Rows = append(out.Rows, rows...)
		} else {
			if _, err := sess.ExecContext(ctx, sql, b.args...); err != nil {
				return nil, err
			}
			out.Rows = append(out.Rows, row)
		}
		out.Query = queryEcho{SQL: sql, Parameters: append([]any{}, b.args...)}
	}
	return out, nil
}

func (s *server) handleUpdate(w http.ResponseWriter, r *http.Request) {
	var req updateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	res, err := s.update(r.Context(), s.db, req)
	if err != nil {
		writeErr(w, statusFor(err), err)
		return
	}
	writeJSON(w, res)
}

func (s *server) update(ctx context.Context, sess liteorm.Session, req updateRequest) (*updateResult, error) {
	cols, err := s.tableColumns(ctx, sess, req.Table.Name)
	if err != nil {
		return nil, err
	}
	valid := validColumnSet(cols)
	pks := pkColumns(cols)
	if len(pks) == 0 {
		return nil, fmt.Errorf("studio: cannot update %q: no primary key", req.Table.Name)
	}

	b := newBinder(sess)
	var sets []string
	for _, k := range sortedKeys(req.Changes) {
		if !valid[k] {
			continue
		}
		sets = append(sets, qi(sess, k)+" = "+b.place(req.Changes[k]))
	}
	if len(sets) == 0 {
		return nil, fmt.Errorf("studio: no valid columns to update")
	}
	where, err := pkWhere(sess, pks, req.Row, b)
	if err != nil {
		return nil, err
	}
	sql := "UPDATE " + qi(sess, req.Table.Name) + " SET " + strings.Join(sets, ", ") + where

	row := map[string]any{}
	if s.db.Dialect().Features().Has(dialect.FeatReturning) {
		rows, err := queryMaps(ctx, sess, sql+" RETURNING *", b.args...)
		if err != nil {
			return nil, err
		}
		if len(rows) > 0 {
			row = rows[0]
		}
	} else {
		if _, err := sess.ExecContext(ctx, sql, b.args...); err != nil {
			return nil, err
		}
		// Best-effort: merge changes onto the known row.
		maps.Copy(row, req.Row)
		maps.Copy(row, req.Changes)
	}
	row["__ps_updated_at__"] = time.Now().UTC().Format(time.RFC3339Nano)
	return &updateResult{Row: row, Query: queryEcho{SQL: sql, Parameters: append([]any{}, b.args...)}}, nil
}

func (s *server) handleUpdateMany(w http.ResponseWriter, r *http.Request) {
	var req updateManyRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	res, err := s.updateMany(r.Context(), req)
	if err != nil {
		writeErr(w, statusFor(err), err)
		return
	}
	writeJSON(w, res)
}

// updateMany applies every update inside one transaction so a staged multi-row
// save is atomic.
func (s *server) updateMany(ctx context.Context, req updateManyRequest) (*updateManyResult, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	out := &updateManyResult{Rows: []map[string]any{}, Queries: []queryEcho{}}
	for _, u := range req.Updates {
		if u.Table.Name == "" {
			u.Table = req.Table
		}
		res, err := s.update(ctx, tx, u)
		if err != nil {
			_ = tx.Rollback(ctx)
			return nil, err
		}
		out.Rows = append(out.Rows, res.Row)
		out.Queries = append(out.Queries, res.Query)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *server) handleDelete(w http.ResponseWriter, r *http.Request) {
	var req deleteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	res, err := s.del(r.Context(), req)
	if err != nil {
		writeErr(w, statusFor(err), err)
		return
	}
	writeJSON(w, res)
}

func (s *server) del(ctx context.Context, req deleteRequest) (*deleteResult, error) {
	cols, err := s.tableColumns(ctx, s.db, req.Table.Name)
	if err != nil {
		return nil, err
	}
	pks := pkColumns(cols)
	if len(pks) == 0 {
		return nil, fmt.Errorf("studio: cannot delete from %q: no primary key", req.Table.Name)
	}
	out := &deleteResult{Rows: []map[string]any{}}
	for _, row := range req.Rows {
		b := newBinder(s.db)
		where, err := pkWhere(s.db, pks, row, b)
		if err != nil {
			return nil, err
		}
		sql := "DELETE FROM " + qi(s.db, req.Table.Name) + where
		if _, err := s.db.ExecContext(ctx, sql, b.args...); err != nil {
			return nil, err
		}
		out.Rows = append(out.Rows, row)
		out.Query = queryEcho{SQL: sql, Parameters: append([]any{}, b.args...)}
	}
	return out, nil
}

// pkColumns returns the primary-key column names in key order.
func pkColumns(cols []orm.ColumnInfo) []string {
	type pk struct {
		name string
		pos  int
	}
	var ks []pk
	for _, c := range cols {
		if c.PKPos > 0 {
			ks = append(ks, pk{c.Name, c.PKPos})
		}
	}
	sort.Slice(ks, func(i, j int) bool { return ks[i].pos < ks[j].pos })
	out := make([]string, len(ks))
	for i, k := range ks {
		out[i] = k.name
	}
	return out
}

// pkWhere builds " WHERE pk1 = ? AND pk2 = ?" from a row's primary-key values.
func pkWhere(sess liteorm.Session, pks []string, row map[string]any, b *binder) (string, error) {
	var conds []string
	for _, pk := range pks {
		v, ok := row[pk]
		if !ok {
			return "", fmt.Errorf("studio: row is missing primary-key column %q", pk)
		}
		conds = append(conds, qi(sess, pk)+" = "+b.place(v))
	}
	return " WHERE " + strings.Join(conds, " AND "), nil
}

func sortedKeys(m map[string]any) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}
