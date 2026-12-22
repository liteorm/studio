package studio

import (
	"errors"
	"net/http"
	"strings"

	"liteorm.org"
)

// explainRequest is the POST /api/explain body: the statement to plan.
type explainRequest struct {
	SQL string `json:"sql"`
}

// planNodeJSON is one query-plan step on the wire (a recursive tree).
type planNodeJSON struct {
	ID       int            `json:"id"`
	Parent   int            `json:"parent"`
	Detail   string         `json:"detail"`
	Children []planNodeJSON `json:"children,omitempty"`
}

// explainResult carries both a ready-to-print tree and the structured nodes.
type explainResult struct {
	Text  string         `json:"text"`
	Nodes []planNodeJSON `json:"nodes"`
}

// handleExplain returns the query plan (EXPLAIN QUERY PLAN) for a statement,
// rendered and structured. It never executes the statement — EXPLAIN QUERY PLAN
// only plans — so it is safe (and available) in read-only mode; it is registered
// alongside the SQL editor (skipped when SQL is disabled).
func (s *server) handleExplain(w http.ResponseWriter, r *http.Request) {
	var req explainRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	sql := strings.TrimSpace(req.SQL)
	if sql == "" {
		writeErr(w, http.StatusBadRequest, errors.New("studio: empty SQL"))
		return
	}
	plan, err := liteorm.ExplainPlan(r.Context(), s.db, sql)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, explainResult{Text: plan.String(), Nodes: planNodesJSON(plan.Nodes)})
}

func planNodesJSON(ns []liteorm.PlanNode) []planNodeJSON {
	if len(ns) == 0 {
		return nil
	}
	out := make([]planNodeJSON, len(ns))
	for i, n := range ns {
		out[i] = planNodeJSON{ID: n.ID, Parent: n.Parent, Detail: n.Detail, Children: planNodesJSON(n.Children)}
	}
	return out
}
