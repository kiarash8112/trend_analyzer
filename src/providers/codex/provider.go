// Package codex runs analyses through the local Codex CLI.
package codex

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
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
func (p *Provider) Run(ctx context.Context, prompt, jsonSchema string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	dir, err := os.MkdirTemp("", "trend-analyzer-codex-")
	if err != nil {
		return nil, fmt.Errorf("codex CLI: create working directory: %w", err)
	}
	defer os.RemoveAll(dir)

	schemaPath := filepath.Join(dir, "schema.json")
	if err := os.WriteFile(schemaPath, []byte(jsonSchema), 0o600); err != nil {
		return nil, fmt.Errorf("codex CLI: write output schema: %w", err)
	}

	args := []string{
		"exec",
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
		return out, nil
	}
	if ctx.Err() != nil {
		return nil, fmt.Errorf("codex CLI: %w", ctx.Err())
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		details := strings.TrimSpace(string(exitErr.Stderr))
		if len(details) > 500 {
			details = "..." + details[len(details)-500:]
		}
		if details != "" {
			return nil, fmt.Errorf("codex CLI: %w: %s", err, details)
		}
	}
	return nil, fmt.Errorf("codex CLI: %w", err)
}
