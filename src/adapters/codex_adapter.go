package adapters

import (
	"context"
	"fmt"

	"trend_analyzer/src/models"
	"trend_analyzer/src/providers/codex"
)

// Codex turns Codex analyses into TrendInsights.
type Codex struct {
	p *codex.Provider
}

// NewCodex wraps a Codex provider.
func NewCodex(p *codex.Provider) *Codex {
	return &Codex{p: p}
}

// Analyze runs the prompt and returns Codex's structured answer.
func (a *Codex) Analyze(ctx context.Context, prompt string) (models.TrendInsight, error) {
	raw, usage, err := a.p.Run(ctx, prompt, analysisSchema)
	if err != nil {
		return models.TrendInsight{}, err
	}
	in, err := decodeAnalysis(raw)
	if err != nil {
		return models.TrendInsight{Usage: usage}, fmt.Errorf("decode codex analysis: %w", err)
	}
	in.Usage = usage
	return in, nil
}
