// Package codex runs analyses through the local Codex CLI.
package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"trend_analyzer/src/models"
)

// Provider runs prompts through Codex using its saved CLI authentication.
type Provider struct {
	model string
}

// New creates a Provider. An empty model uses the CLI default.
func New(model string) *Provider {
	return &Provider{model: model}
}

// Run returns the final response from Codex as JSON matching jsonSchema.
func (p *Provider) Run(ctx context.Context, prompt, jsonSchema string) ([]byte, *models.TokenUsage, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	dir, err := os.MkdirTemp("", "trend-analyzer-codex-")
	if err != nil {
		return nil, nil, fmt.Errorf("codex CLI: create working directory: %w", err)
	}
	defer os.RemoveAll(dir)

	schemaPath := filepath.Join(dir, "schema.json")
	if err := os.WriteFile(schemaPath, []byte(jsonSchema), 0o600); err != nil {
		return nil, nil, fmt.Errorf("codex CLI: write output schema: %w", err)
	}

	args := []string{
		"exec", "--json",
		"--skip-git-repo-check",
		"--ephemeral",
		"--ignore-user-config",
		"--sandbox", "read-only",
		"--disable", "shell_tool",
		"--disable", "apps",
		"-c", "approval_policy=never",
		"-c", `web_search="live"`,
		"--output-schema", schemaPath,
	}
	if p.model != "" {
		args = append(args, "--model", p.model)
	}
	cmd := exec.CommandContext(ctx, "codex", append(args, "-")...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(prompt)

	out, err := cmd.Output()
	if err == nil {
		return parseEvents(out)
	}
	if ctx.Err() != nil {
		return nil, nil, fmt.Errorf("codex CLI: %w", ctx.Err())
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		details := strings.TrimSpace(string(exitErr.Stderr))
		if len(details) > 500 {
			details = "..." + details[len(details)-500:]
		}
		if details != "" {
			return nil, nil, fmt.Errorf("codex CLI: %w: %s", err, details)
		}
	}
	return nil, nil, fmt.Errorf("codex CLI: %w", err)
}

func parseEvents(out []byte) ([]byte, *models.TokenUsage, error) {
	var answer string
	var usage *models.TokenUsage
	dec := json.NewDecoder(bytes.NewReader(out))
	for dec.More() {
		var e struct {
			Type  string
			Item  struct{ Type, Text string }
			Usage *models.TokenUsage
		}
		if err := dec.Decode(&e); err != nil {
			return nil, nil, fmt.Errorf("codex events: %w", err)
		}
		switch e.Type {
		case "item.completed":
			if e.Item.Type == "agent_message" {
				answer = e.Item.Text
			}
		case "turn.completed":
			usage = e.Usage
		case "turn.failed":
			return nil, nil, errors.New("codex turn failed")
		}
	}
	if answer == "" {
		return nil, usage, errors.New("codex returned no answer")
	}
	return []byte(answer), usage, nil
}
