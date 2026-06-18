package studio

import "testing"

// TestClassifyType covers the cross-dialect boolean cases (MSSQL bit, MySQL's
// TINYINT(1) BOOLEAN alias) and guards the numeric/datetime/string fallbacks so
// the boolean refinement doesn't capture BIGINT or a plain TINYINT.
func TestClassifyType(t *testing.T) {
	cases := map[string]string{
		"boolean":       "boolean", // Postgres / generic
		"bit":           "boolean", // SQL Server
		"BIT":           "boolean",
		"tinyint(1)":    "boolean", // MySQL BOOLEAN alias
		"tinyint":       "numeric", // plain tinyint is an int, not a bool
		"bigint":        "numeric", // must NOT be caught by the BIT check
		"int":           "numeric",
		"numeric(10,2)": "numeric",
		"varchar(255)":  "string",
		"text":          "string",
		"datetime2":     "datetime",
		"timestamptz":   "datetime",
	}
	for raw, want := range cases {
		if g := classifyType(raw).Group; g != want {
			t.Errorf("classifyType(%q).Group = %q, want %q", raw, g, want)
		}
	}
}
