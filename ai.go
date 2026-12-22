package studio

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"liteorm.org"
)

// AIRequest is one natural-language request from the studio's AI features. Task
// is one of the Prisma StudioLlm tasks — "table-filter", "sql-generation",
// "sql-visualization", "query-insights" — and Prompt is the user's text plus the
// schema context the UI assembled (column names/types; never row data).
type AIRequest struct {
	Prompt string `json:"prompt"`
	Task   string `json:"task"`
	// SQL is the statement under analysis, when the caller supplies one (e.g. the
	// "query-insights" task). When present, the studio grounds the request with
	// the statement's real EXPLAIN QUERY PLAN before calling the AIFunc — schema
	// and index names only, never row data. Empty for tasks without a statement.
	SQL string `json:"sql,omitempty"`
}

// AIFunc answers an AIRequest by calling an LLM and returning its text. The
// studio is LLM-agnostic: the host supplies this — e.g. backed by Anthropic's
// Claude (see docs/guides/studio.md). Provide it with WithAI; when unset, the
// studio hides its AI affordances entirely (the /api/ai route isn't registered).
type AIFunc func(ctx context.Context, req AIRequest) (string, error)

// handleAI proxies one AI request to the configured AIFunc. It is registered
// only when WithAI was supplied.
func (s *server) handleAI(w http.ResponseWriter, r *http.Request) {
	if s.cfg.AI == nil {
		writeErr(w, http.StatusNotFound, errors.New("studio: AI is not configured"))
		return
	}
	var req AIRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	// Ground statement-analysis requests with the real query plan when a
	// statement is supplied — best-effort, so a plan error never fails the
	// request (the AIFunc still runs on the original prompt).
	if sql := strings.TrimSpace(req.SQL); sql != "" {
		if plan, err := liteorm.ExplainPlan(r.Context(), s.db, sql); err == nil {
			req.Prompt += "\n\nEXPLAIN QUERY PLAN:\n" + plan.String()
		}
	}
	text, err := s.cfg.AI(r.Context(), req)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, map[string]any{"text": text})
}
