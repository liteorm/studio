package studio

import (
	"fmt"
	"strings"

	"liteorm.org/orm"
)

// buildWhere renders the combined WHERE clause from the UI's filter tree and the
// full-table search term (ANDed together). Returns "" when neither is present.
// Column names in column-filters and sort are validated against cols; the raw
// SqlFilter escape hatch is passed through verbatim (an admin power feature, same
// trust level as the SQL editor).
func (s *server) buildWhere(tname string, fg *filterGroup, search string, cols []orm.ColumnInfo, b *binder) (string, error) {
	valid := validColumnSet(cols)
	var parts []string

	if fg != nil && len(fg.Filters) > 0 {
		frag, err := s.buildGroup(fg.Filters, valid, b)
		if err != nil {
			return "", err
		}
		if frag != "" {
			parts = append(parts, "("+frag+")")
		}
	}

	if strings.TrimSpace(search) != "" {
		if frag := s.buildSearch(search, cols, b); frag != "" {
			parts = append(parts, "("+frag+")")
		}
	}

	if len(parts) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(parts, " AND "), nil
}

// buildGroup renders a sibling list joined by each node's `after` connector
// (the connector binds a node to the PREVIOUS sibling).
func (s *server) buildGroup(nodes []filterNode, valid map[string]bool, b *binder) (string, error) {
	var sb strings.Builder
	for _, n := range nodes {
		frag, err := s.buildNode(n, valid, b)
		if err != nil {
			return "", err
		}
		if frag == "" {
			continue
		}
		if sb.Len() > 0 {
			conn := " AND "
			if strings.EqualFold(n.After, "or") {
				conn = " OR "
			}
			sb.WriteString(conn)
		}
		sb.WriteString(frag)
	}
	return sb.String(), nil
}

func (s *server) buildNode(n filterNode, valid map[string]bool, b *binder) (string, error) {
	switch n.Kind {
	case "FilterGroup":
		inner, err := s.buildGroup(n.Filters, valid, b)
		if err != nil {
			return "", err
		}
		if inner == "" {
			return "", nil
		}
		return "(" + inner + ")", nil
	case "SqlFilter":
		if strings.TrimSpace(n.SQL) == "" {
			return "", nil
		}
		return "(" + n.SQL + ")", nil
	case "ColumnFilter", "":
		if !valid[n.Column] {
			return "", fmt.Errorf("studio: unknown filter column %q", n.Column)
		}
		return s.buildColumnFilter(n, b)
	default:
		return "", fmt.Errorf("studio: unknown filter kind %q", n.Kind)
	}
}

func (s *server) buildColumnFilter(n filterNode, b *binder) (string, error) {
	col := qi(s.db, n.Column)
	switch n.Operator {
	case "=", "!=", ">", ">=", "<", "<=":
		return col + " " + n.Operator + " " + b.place(n.Value), nil
	case "is":
		if n.Value == nil {
			return col + " IS NULL", nil
		}
		return col + " = " + b.place(n.Value), nil
	case "is not":
		if n.Value == nil {
			return col + " IS NOT NULL", nil
		}
		return col + " <> " + b.place(n.Value), nil
	case "like":
		return col + " LIKE " + b.place(n.Value), nil
	case "not like":
		return col + " NOT LIKE " + b.place(n.Value), nil
	case "ilike":
		if s.db.Dialect().Name() == "postgres" {
			return col + " ILIKE " + b.place(n.Value), nil
		}
		return col + " LIKE " + b.place(n.Value), nil
	case "not ilike":
		if s.db.Dialect().Name() == "postgres" {
			return col + " NOT ILIKE " + b.place(n.Value), nil
		}
		return col + " NOT LIKE " + b.place(n.Value), nil
	default:
		return "", fmt.Errorf("studio: unsupported operator %q", n.Operator)
	}
}

// buildSearch renders a basic full-table search: a substring match against every
// non-binary column, cast to text, OR'd together. (A later phase adds typed
// predicate planning and an FTS5 fast path for SQLite.)
func (s *server) buildSearch(term string, cols []orm.ColumnInfo, b *binder) string {
	like := "%" + term + "%"
	var ors []string
	for _, c := range cols {
		if classifyType(c.Type).Group == "raw" {
			continue // skip blob/binary columns
		}
		ors = append(ors, "CAST("+qi(s.db, c.Name)+" AS TEXT) LIKE "+b.place(like))
	}
	return strings.Join(ors, " OR ")
}
