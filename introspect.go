package studio

import (
	"context"
	"net/http"
	"reflect"
	"strings"

	"liteorm.org/orm"
)

func (s *server) handleIntrospect(w http.ResponseWriter, r *http.Request) {
	res, err := s.introspect(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, res)
}

// introspect builds the schemas→tables→columns map the UI consumes, unioning
// live-catalog introspection with registered-model metadata (relations refine
// foreign keys; Go field types refine datatype groups the catalog can't express,
// e.g. SQLite's bool-as-INTEGER).
func (s *server) introspect(ctx context.Context) (*introspectResult, error) {
	d := s.db.Dialect()
	schemaName := d.DefaultSchema()
	if schemaName == "" {
		schemaName = "default"
	}

	tables, err := orm.IntrospectTables(ctx, s.db)
	if err != nil {
		return nil, err
	}

	// Schema-wide introspection: one query for every column and one for every
	// foreign key in the whole schema, so this scales to hundreds of tables without
	// a per-table round trip. allColsOK is false on a dialect without the
	// capability — then we fall back to the per-table query below.
	allCols, allColsOK, err := orm.IntrospectAllColumnsFull(ctx, s.db)
	if err != nil {
		return nil, err
	}
	allFKs, err := orm.IntrospectForeignKeys(ctx, s.db)
	if err != nil {
		return nil, err
	}

	ops := []string{"=", "!=", ">", ">=", "<", "<=", "is", "is not", "like", "not like"}
	if d.Name() == "postgres" {
		ops = append(ops, "ilike", "not ilike")
	}

	sc := schemaJSON{Name: schemaName, Tables: map[string]tableJSON{}}
	for _, tname := range tables {
		cols := allCols[tname]
		if !allColsOK {
			if cols, err = orm.IntrospectColumnsFull(ctx, s.db, tname); err != nil {
				continue // a table we can't read shouldn't sink the whole schema
			}
		}
		if len(cols) == 0 {
			continue
		}
		sc.Tables[tname] = s.buildTableJSON(schemaName, tname, cols, allFKs[tname])
	}

	return &introspectResult{
		Schemas:         map[string]schemaJSON{schemaName: sc},
		Timezone:        "UTC",
		FilterOperators: ops,
	}, nil
}

type fkInfo struct{ schema, table, column string }

// buildTableJSON assembles a table's UI shape from pre-fetched columns and catalog
// foreign keys (no queries). Foreign-key overlays come from the live catalog and
// are then overridden by registered-model relations where present; Go field types
// refine datatype groups the catalog can't express (e.g. SQLite's bool-as-INTEGER).
func (s *server) buildTableJSON(schema, tname string, cols []orm.ColumnInfo, catalogFKs []orm.ForeignKey) tableJSON {
	fkByCol := map[string]fkInfo{}
	for _, fk := range catalogFKs {
		fkByCol[lower(fk.FromColumn)] = fkInfo{schema: schema, table: fk.RefTable, column: fk.RefColumn}
	}
	goTypeByCol := map[string]string{}
	if mt, ok := s.models[lower(tname)]; ok {
		if ms, err := orm.SchemaOfType(mt); err == nil {
			for _, rel := range ms.Relations {
				if rel.Kind == orm.RelBelongsTo {
					if ts, err := orm.SchemaOfType(rel.Target); err == nil {
						fkByCol[lower(rel.OwnerKey)] = fkInfo{schema: schema, table: ts.Table, column: rel.TargetKey}
					}
				}
			}
			for _, f := range ms.Fields {
				goTypeByCol[lower(f.Column)] = goFieldType(ms.Type, f.Index)
			}
		}
	}

	pkCount := 0
	for _, c := range cols {
		if c.PKPos > 0 {
			pkCount++
		}
	}

	tbl := &tableJSON{Name: tname, Schema: schema, Columns: map[string]columnJSON{}}
	for _, c := range cols {
		dt := classifyType(c.Type)
		if gt, ok := goTypeByCol[lower(c.Name)]; ok {
			refineDatatypeByGoType(&dt, gt)
		}
		autoinc := c.PKPos == 1 && pkCount == 1 && dt.Group == "numeric" && isIntegerType(c.Type)
		col := columnJSON{
			Name:            c.Name,
			Schema:          schema,
			Table:           tname,
			Datatype:        dt,
			Nullable:        !c.NotNull,
			IsAutoincrement: autoinc,
			// Required = must be supplied on insert: NOT NULL, no default, not generated.
			IsRequired: c.NotNull && c.Default == nil && !autoinc,
		}
		if c.Default != nil {
			d := unquoteDefault(*c.Default)
			col.DefaultValue = &d
		}
		if c.PKPos > 0 {
			p := c.PKPos
			col.PKPosition = &p
		}
		if fk, ok := fkByCol[lower(c.Name)]; ok {
			sch, tb, cl := fk.schema, fk.table, fk.column
			col.FKSchema, col.FKTable, col.FKColumn = &sch, &tb, &cl
		}
		tbl.Columns[c.Name] = col
	}
	return *tbl
}

// goFieldType returns the Go type name of the struct field at the given index.
func goFieldType(t reflect.Type, index []int) string {
	if t == nil || len(index) == 0 {
		return ""
	}
	return t.FieldByIndex(index).Type.String()
}

// classifyType maps a declared/affinity SQL type string to a UI DataType. Checks
// are ordered so DATETIME/TIMESTAMP win over the bare TIME match.
func classifyType(raw string) dataType {
	up := strings.ToUpper(raw)
	group := "string"
	switch {
	// BOOL/BOOLEAN (most), MSSQL BIT, and MySQL's BOOLEAN alias TINYINT(1). The
	// TINYINT(1) check must precede the generic INT→numeric case below.
	case strings.Contains(up, "BOOL"), up == "BIT", strings.HasPrefix(up, "TINYINT(1)"):
		group = "boolean"
	case strings.Contains(up, "TIMESTAMP"), strings.Contains(up, "DATETIME"), up == "DATE":
		group = "datetime"
	case strings.Contains(up, "TIME"):
		group = "time"
	case strings.Contains(up, "INT"), strings.Contains(up, "REAL"),
		strings.Contains(up, "FLOA"), strings.Contains(up, "DOUBLE"),
		strings.Contains(up, "NUMERIC"), strings.Contains(up, "DECIMAL"):
		group = "numeric"
	case strings.Contains(up, "JSON"):
		group = "json"
	case strings.Contains(up, "BLOB"), strings.Contains(up, "BINARY"), strings.Contains(up, "BYTEA"):
		group = "raw"
	case strings.Contains(up, "CHAR"), strings.Contains(up, "TEXT"), strings.Contains(up, "CLOB"):
		group = "string"
	}
	return dataType{Name: raw, Group: group, IsNative: true, Options: []string{}}
}

// refineDatatypeByGoType upgrades a catalog-derived group using the model's Go
// type — the model-aware edge a catalog-only studio lacks (e.g. SQLite stores
// bool and time.Time as INTEGER/TIMESTAMP, indistinguishable from int/datetime
// at the catalog level).
func refineDatatypeByGoType(dt *dataType, goType string) {
	switch goType {
	case "bool":
		dt.Group = "boolean"
	case "time.Time", "sql.NullTime":
		dt.Group = "datetime"
	case "[]uint8", "[]byte":
		dt.Group = "raw"
	case "int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64",
		"float32", "float64":
		dt.Group = "numeric"
	case "string", "sql.NullString":
		if dt.Group != "json" {
			dt.Group = "string"
		}
	}
}

func isIntegerType(raw string) bool {
	return strings.Contains(strings.ToUpper(raw), "INT")
}

// unquoteDefault strips one layer of surrounding single quotes from a plain
// string-literal default (so `'#fff'` shows as `#fff`), leaving expressions
// like CURRENT_TIMESTAMP or numeric literals untouched.
func unquoteDefault(s string) string {
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
	}
	return s
}
