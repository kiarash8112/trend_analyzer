package mocks

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"trend_analyzer/src/adapters"
	"trend_analyzer/src/models"
	"trend_analyzer/src/providers/claude"
	"trend_analyzer/src/providers/codex"
	"trend_analyzer/src/services"
)

func TestDetectSpike(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 10, d, 0, 0, 0, 0, time.UTC) }
	points := []models.StarPoint{
		{Date: day(1), Count: 1},
		{Date: day(10), Count: 100},  // ~11/day
		{Date: day(12), Count: 3100}, // 1,500/day: the launch
		{Date: day(20), Count: 4000}, // ~112/day
	}

	spike := services.DetectSpike(points)
	if spike == nil {
		t.Fatal("expected a spike")
	}
	if !spike.Start.Equal(day(10)) || !spike.End.Equal(day(12)) || spike.StarsPerDay != 1500 {
		t.Errorf("spike = %+v, want Oct 10-12 at 1500/day", spike)
	}
	if services.DetectSpike(points[:1]) != nil {
		t.Error("expected no spike from a single point")
	}
}

func TestDecodeInsightFromCLIFixture(t *testing.T) {
	b, err := os.ReadFile("../fixtures/claude_cli_result.json")
	if err != nil {
		t.Fatal(err)
	}
	var res claude.CLIResult
	if err := json.Unmarshal(b, &res); err != nil {
		t.Fatal(err)
	}

	in, err := adapters.DecodeInsight(&res)
	if err != nil {
		t.Fatal(err)
	}
	if len(in.WhyPopular) != 2 || in.LaunchChannel != "Hacker News" || in.Confidence != "high" || len(in.Timeline) != 2 || len(in.Sources) == 0 {
		t.Errorf("unexpected insight: %+v", in)
	}
	if in.CostUSD == 0 {
		t.Error("expected cost to be copied from the CLI result")
	}
}

func TestCodexAnalysis(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake Codex CLI uses a POSIX shell")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	script := `#!/bin/sh
set -eu
test "$1" = exec
shift
while [ "$#" -gt 1 ]; do
  case "$1" in
    --output-schema) grep -q '"why_popular"' "$2"; grep -q 'at most 65 words' "$2"; schema_found=1; shift ;;
    --model) test "$2" = test-model; model_found=1; shift ;;
    --sandbox|-c|--disable) shift ;;
  esac
  shift
done
test "$1" = -
test "${schema_found:-}" = 1
test "${model_found:-}" = 1
test "$(cat)" = "research prompt"
printf '%s\n' '{"why_popular":["Launch attention"],"problem":"Slow builds","solution":"Rocket speeds up builds","target_users":"Developers","launch_channel":"Hacker News","launch_url":"https://news.ycombinator.com/item?id=1","launch_date":"2026-10-10","how_it_spread":"Through a launch post","timeline":[{"date":"2026-10-10","event":"Launch","source_url":"https://news.ycombinator.com/item?id=1"}],"confidence":"high","sources":["https://news.ycombinator.com/item?id=1"]}'
`
	if err := os.WriteFile(filepath.Join(dir, "codex"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}

	in, err := adapters.NewCodex(codex.New("test-model")).Analyze(context.Background(), "research prompt")
	if err != nil {
		t.Fatal(err)
	}
	if in.Problem != "Slow builds" || len(in.WhyPopular) != 1 || len(in.Timeline) != 1 ||
		in.Timeline[0].SourceURL == "" || len(in.Sources) != 1 {
		t.Errorf("unexpected insight: %+v", in)
	}
}

func TestBuildPromptIncludesEvidence(t *testing.T) {
	ev := models.Evidence{
		Repo:     models.Repo{Owner: "acme", Name: "rocket", URL: "https://github.com/acme/rocket", Period: "daily", Stars: 5000, StarsInPeriod: 900, Readme: "# Rocket"},
		Mentions: []models.Mention{{Source: "Hacker News", Title: "Show HN: Rocket", Points: 812, DiscussionURL: "https://news.ycombinator.com/item?id=1"}},
		Notes:    []string{"Star history: needs a GitHub token"},
	}
	prompt := services.BuildPrompt(ev)
	for _, want := range []string{"acme/rocket", "+900 today", "Show HN: Rocket", "needs a GitHub token", "<readme>"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt is missing %q", want)
		}
	}
	if !strings.Contains(prompt, "one short paragraph of two or three sentences, at most 65 words") ||
		!strings.Contains(prompt, "without Markdown headings, numbered questions, or copied source titles") ||
		strings.Contains(prompt, "### 3. How does it actually work?") {
		t.Error("expected the prompt to ask for a brief solution without article headings")
	}
}

func TestRecentInsights(t *testing.T) {
	dir := t.TempDir()
	write := func(date string, results ...services.Result) {
		t.Helper()
		b, err := json.Marshal(results)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, date+"-daily.json"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	result := func(name, problem string) services.Result {
		return services.Result{
			Evidence: models.Evidence{Repo: models.Repo{Owner: "acme", Name: name}},
			Insight:  &models.TrendInsight{Problem: problem},
		}
	}

	write("2026-09-30", result("too-old", "old"))
	write("2026-10-10", result("rocket", "older"), result("kept", "kept"))
	write("2026-10-20", result("rocket", "newer"), services.Result{
		Evidence: models.Evidence{Repo: models.Repo{Owner: "acme", Name: "failed"}},
		Err:      "analysis failed",
	})

	got, err := services.RecentInsights(dir, time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["acme/rocket"].Problem != "newer" || got["acme/kept"] == nil {
		t.Errorf("unexpected insights: %v", got)
	}
}

func TestAnalyzeReusesReportedRepo(t *testing.T) {
	reported := &models.TrendInsight{Repo: "acme/rocket"}
	// No GitHub client or analysis backend: reaching them would panic.
	a := &services.Analyzer{Reported: map[string]*models.TrendInsight{"acme/rocket": reported}}

	res := a.Analyze(context.Background(), models.Repo{Owner: "acme", Name: "rocket", StarsInPeriod: 900})
	if res.Insight != reported || !res.Cached {
		t.Errorf("expected the reported analysis to be reused, got %+v", res)
	}
	if res.Evidence.Repo.StarsInPeriod != 900 {
		t.Errorf("expected today's repo stats, got %+v", res.Evidence.Repo)
	}
}
