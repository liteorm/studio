package studio

import (
	"context"

	liteorm "liteorm.org"
)

// The studio is an inherently dynamic tool (runtime table names, map-shaped
// rows), which liteorm's typed front-ends deliberately don't model — so it talks
// to liteorm through the raw Session layer plus the dialect contract. This file
// holds that thin layer: dialect-correct identifier quoting and placeholders, and
// a dynamic Rows→map scanner.

// binder accumulates bind arguments and emits dialect-correct placeholders
// (`?` on SQLite/MySQL, `$N` on Postgres, `@pN` on SQL Server) so dynamically
// built SQL stays portable across every backend liteorm supports.
type binder struct {
	sess liteorm.Session
	args []any
}

func newBinder(sess liteorm.Session) *binder { return &binder{sess: sess} }

// place records v as the next bind argument and returns its placeholder token.
func (b *binder) place(v any) string {
	b.args = append(b.args, v)
	return string(b.sess.Dialect().AppendPlaceholder(nil, len(b.args)))
}

// qi quotes an identifier for the session's dialect.
func qi(sess liteorm.Session, ident string) string {
	return string(sess.Dialect().QuoteIdent(nil, ident))
}

// scanMaps drains a liteorm.Rows cursor into []map[string]any, coercing []byte to
// string so values stay JSON-friendly (a text column surfacing as bytes would
// otherwise marshal to base64).
func scanMaps(rows liteorm.Rows) ([]map[string]any, error) {
	defer func() { _ = rows.Close() }()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, err
		}
		m := make(map[string]any, len(cols))
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				m[c] = string(b)
			} else {
				m[c] = vals[i]
			}
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// queryMaps runs a query and returns its rows as maps.
func queryMaps(ctx context.Context, sess liteorm.Session, query string, args ...any) ([]map[string]any, error) {
	rows, err := sess.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return scanMaps(rows)
}

// queryScalarInt runs a single-value query (e.g. COUNT(*)) and returns it.
func queryScalarInt(ctx context.Context, sess liteorm.Session, query string, args ...any) (int64, error) {
	rows, err := sess.QueryContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()
	var n int64
	if rows.Next() {
		if err := rows.Scan(&n); err != nil {
			return 0, err
		}
	}
	return n, rows.Err()
}
