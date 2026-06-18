package studio

// This file defines the JSON wire types the embedded UI's data adapter speaks.
// They mirror the Prisma Studio `Adapter` contract (data/adapter.ts) field-for-
// field, because the frontend's thin adapter (studio/web/src/adapter.ts) maps
// the `Adapter` interface straight onto these endpoints. Keep the json tags in
// lock-step with that contract; see dev/studio-ui-upgrade.md.

// ---- introspection ----

type introspectResult struct {
	Schemas         map[string]schemaJSON `json:"schemas"`
	Timezone        string                `json:"timezone"`
	FilterOperators []string              `json:"filterOperators"`
}

type schemaJSON struct {
	Name   string               `json:"name"`
	Tables map[string]tableJSON `json:"tables"`
}

type tableJSON struct {
	Name    string                `json:"name"`
	Schema  string                `json:"schema"`
	Columns map[string]columnJSON `json:"columns"`
}

type columnJSON struct {
	Name            string   `json:"name"`
	Schema          string   `json:"schema"`
	Table           string   `json:"table"`
	Datatype        dataType `json:"datatype"`
	DefaultValue    *string  `json:"defaultValue"`
	FKColumn        *string  `json:"fkColumn"`
	FKSchema        *string  `json:"fkSchema"`
	FKTable         *string  `json:"fkTable"`
	IsAutoincrement bool     `json:"isAutoincrement"`
	IsComputed      bool     `json:"isComputed"`
	IsRequired      bool     `json:"isRequired"`
	Nullable        bool     `json:"nullable"`
	PKPosition      *int     `json:"pkPosition"`
}

type dataType struct {
	Affinity string   `json:"affinity,omitempty"`
	Format   string   `json:"format,omitempty"`
	Group    string   `json:"group"` // string|datetime|boolean|enum|time|raw|numeric|json
	IsArray  bool     `json:"isArray"`
	IsNative bool     `json:"isNative"`
	Name     string   `json:"name"`
	Options  []string `json:"options"`
	Schema   string   `json:"schema"`
}

// ---- query (read rows) ----

type queryRequest struct {
	PageIndex           int          `json:"pageIndex"`
	PageSize            int          `json:"pageSize"`
	SortOrder           []sortItem   `json:"sortOrder"`
	Table               tableRef     `json:"table"`
	Filter              *filterGroup `json:"filter"`
	FullTableSearchTerm string       `json:"fullTableSearchTerm"`
}

type sortItem struct {
	Column    string `json:"column"`
	Direction string `json:"direction"` // asc | desc
}

// tableRef is the subset of the UI's Table object the backend reads. The UI
// sends the full Table; extra fields are ignored.
type tableRef struct {
	Name   string `json:"name"`
	Schema string `json:"schema"`
}

type queryResult struct {
	FilteredRowCount int64            `json:"filteredRowCount"`
	Rows             []map[string]any `json:"rows"`
	Query            queryEcho        `json:"query"`
}

// queryEcho echoes the executed SQL for the UI's operation console.
type queryEcho struct {
	SQL        string `json:"sql"`
	Parameters []any  `json:"parameters"`
}

// ---- filter tree (mirrors ColumnFilter | SqlFilter | FilterGroup) ----

type filterGroup struct {
	Kind    string       `json:"kind"` // "FilterGroup"
	Filters []filterNode `json:"filters"`
	After   string       `json:"after"` // "and" | "or"
	ID      string       `json:"id"`
}

// filterNode is a discriminated union decoded by Kind: "ColumnFilter",
// "SqlFilter", or "FilterGroup".
type filterNode struct {
	Kind     string       `json:"kind"`
	Column   string       `json:"column"`
	Operator string       `json:"operator"`
	Value    any          `json:"value"`
	SQL      string       `json:"sql"`
	After    string       `json:"after"`
	ID       string       `json:"id"`
	Filters  []filterNode `json:"filters"` // for nested groups
}

// ---- mutations ----

type insertRequest struct {
	Table tableRef         `json:"table"`
	Rows  []map[string]any `json:"rows"`
}
type insertResult struct {
	Rows  []map[string]any `json:"rows"`
	Query queryEcho        `json:"query"`
}

type updateRequest struct {
	Table   tableRef       `json:"table"`
	Row     map[string]any `json:"row"`
	Changes map[string]any `json:"changes"`
}
type updateResult struct {
	Row   map[string]any `json:"row"`
	Query queryEcho      `json:"query"`
}

type updateManyRequest struct {
	Table   tableRef        `json:"table"`
	Updates []updateRequest `json:"updates"`
}
type updateManyResult struct {
	Rows    []map[string]any `json:"rows"`
	Queries []queryEcho      `json:"queries"`
}

type deleteRequest struct {
	Table tableRef         `json:"table"`
	Rows  []map[string]any `json:"rows"`
}
type deleteResult struct {
	Rows  []map[string]any `json:"rows"`
	Query queryEcho        `json:"query"`
}

// ---- import ----

type importResult struct {
	RowsInserted   int64    `json:"rowsInserted"`
	TablesAffected []string `json:"tablesAffected"`
}

// ---- raw SQL editor ----

type rawRequest struct {
	SQL    string `json:"sql"`
	Schema string `json:"schema"`
}
type rawResult struct {
	RowCount int              `json:"rowCount"`
	Rows     []map[string]any `json:"rows"`
	Query    queryEcho        `json:"query"`
}

// ---- sql editor autocomplete + lint ----

type sqlSchemaResult struct {
	DefaultSchema string                         `json:"defaultSchema,omitempty"`
	Dialect       string                         `json:"dialect"` // postgresql|mysql|sqlite
	Namespace     map[string]map[string][]string `json:"namespace"`
	Version       string                         `json:"version"`
}

type sqlLintResult struct {
	Diagnostics []lintDiagnostic `json:"diagnostics"`
}
type lintDiagnostic struct {
	Code     string `json:"code,omitempty"`
	From     int    `json:"from"`
	Message  string `json:"message"`
	Severity string `json:"severity"` // error|warning|info|hint
	Source   string `json:"source,omitempty"`
	To       int    `json:"to"`
}
