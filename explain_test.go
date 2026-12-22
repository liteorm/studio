package studio_test

import (
	"context"
	"strings"
	"testing"

	"liteorm.org/studio"
)

// TestExplainEndpoint drives POST /api/explain: it returns a rendered plan tree
// plus structured nodes, and rejects empty SQL.
func TestExplainEndpoint(t *testing.T) {
	h := setup(t)
	code, res := post(t, h, "/api/explain", map[string]any{"sql": "SELECT * FROM users WHERE email = 'x'"})
	if code != 200 {
		t.Fatalf("explain %d: %v", code, res)
	}
	if text, _ := res["text"].(string); !strings.HasPrefix(text, "QUERY PLAN") {
		t.Errorf("explain text should render a plan tree, got: %q", text)
	}
	if nodes, _ := res["nodes"].([]any); len(nodes) == 0 {
		t.Error("explain should return structured nodes")
	}
	if code, _ := post(t, h, "/api/explain", map[string]any{"sql": ""}); code != 400 {
		t.Errorf("empty SQL should be 400, got %d", code)
	}
}

// TestAIGroundingWithPlan proves the AI handler augments the prompt with the real
// query plan when a statement is supplied.
func TestAIGroundingWithPlan(t *testing.T) {
	echo := func(_ context.Context, req studio.AIRequest) (string, error) { return req.Prompt, nil }
	h := setup(t, studio.WithAI(echo))
	code, res := post(t, h, "/api/ai", map[string]any{
		"task": "query-insights", "prompt": "analyze this", "sql": "SELECT * FROM users WHERE email = 'x'",
	})
	if code != 200 {
		t.Fatalf("ai %d: %v", code, res)
	}
	text, _ := res["text"].(string)
	if !strings.Contains(text, "EXPLAIN QUERY PLAN") || !strings.Contains(text, "analyze this") {
		t.Errorf("AI prompt should keep the ask and add the plan, got: %q", text)
	}
}
