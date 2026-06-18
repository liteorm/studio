package main

import (
	"context"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"

	"liteorm.org/studio"
)

// claudeAI backs studio.WithAI with Anthropic's Claude. The studio passes the
// fully-built prompt (it already carries the schema context and the required
// output format), so this just relays prompt → Claude → text. Haiku is the
// fast/cheap fit for short SQL/filter generation; swap to claude-sonnet-4-6 or
// claude-opus-4-8 for higher quality.
func claudeAI(client anthropic.Client) studio.AIFunc {
	return func(ctx context.Context, req studio.AIRequest) (string, error) {
		resp, err := client.Messages.New(ctx, anthropic.MessageNewParams{
			Model:     anthropic.ModelClaudeHaiku4_5_20251001,
			MaxTokens: 1024,
			Messages: []anthropic.MessageParam{
				anthropic.NewUserMessage(anthropic.NewTextBlock(req.Prompt)),
			},
		})
		if err != nil {
			return "", err
		}
		var b strings.Builder
		for _, block := range resp.Content {
			if t, ok := block.AsAny().(anthropic.TextBlock); ok {
				b.WriteString(t.Text)
			}
		}
		return b.String(), nil
	}
}
