// Command analyze_trending uses Claude Code or Codex to research why GitHub
// Trending repositories are popular and what problems they solve.
//
//	go run ./cmd/analyze_trending
//	go run ./cmd/analyze_trending -since weekly -limit 5
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"trend_analyzer/src/adapters"
	"trend_analyzer/src/cache"
	"trend_analyzer/src/config"
	"trend_analyzer/src/models"
	"trend_analyzer/src/providers/claude"
	"trend_analyzer/src/providers/codex"
	"trend_analyzer/src/providers/github"
	"trend_analyzer/src/providers/hackernews"
	"trend_analyzer/src/services"
)

func main() {
	since := flag.String("since", github.SinceDaily, "date range: daily, weekly or monthly")
	limit := flag.Int("limit", 0, "analyze at most this many repos (0 = all)")
	concurrency := flag.Int("concurrency", 2, "repos analyzed in parallel")
	maxAge := flag.Duration("max-age", 72*time.Hour, "maximum age of local history (0 ignores local history and previous reports)")
	starSamples := flag.Int("star-samples", 10, "stargazer pages to sample per repo (needs GITHUB_TOKEN; 0 = skip)")
	provider := flag.String("provider", "", "analysis provider: claude or codex (default: ANALYSIS_PROVIDER or claude)")
	model := flag.String("model", "", "model alias or id (default: CLAUDE_MODEL, CODEX_MODEL or the selected CLI's default)")
	flag.Parse()

	settings := config.Load()
	if *provider == "" {
		*provider = settings.AnalysisProvider
	}
	var backend services.AnalysisBackend
	switch *provider {
	case "claude":
		if *model == "" {
			*model = settings.ClaudeModel
		}
		backend = adapters.NewClaude(claude.New(*model))
	case "codex":
		if *model == "" {
			*model = settings.CodexModel
		}
		backend = adapters.NewCodex(codex.New(*model))
	default:
		fmt.Fprintf(os.Stderr, "error: unknown analysis provider %q (choose claude or codex)\n", *provider)
		os.Exit(2)
	}
	logf := func(format string, args ...any) {
		fmt.Fprintf(os.Stderr, time.Now().Format("15:04:05")+" "+format+"\n", args...)
	}

	gh := github.New(settings.GitHubToken)
	if !gh.HasToken() && *starSamples > 0 {
		logf("GITHUB_TOKEN not set: skipping star history (GitHub API limit is also only 60 requests/hour)")
		*starSamples = 0
	}

	analyzer := &services.Analyzer{
		GitHub:      adapters.NewGitHub(gh),
		HackerNews:  adapters.NewHackerNews(hackernews.New()),
		Backend:     backend,
		Cache:       cache.New(settings.CacheDir),
		MaxAge:      *maxAge,
		StarSamples: *starSamples,
		Concurrency: *concurrency,
		Logf:        logf,
	}

	if *maxAge > 0 {
		reported, err := services.RecentInsights(settings.ReportsDir, time.Now().AddDate(0, -1, 0))
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		analyzer.Reported = reported
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	started := time.Now()
	results, err := analyzer.AnalyzeTrending(ctx, *since, *limit)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}

	now := time.Now()
	base := filepath.Join(settings.ReportsDir, now.Format("2006-01-02")+"-"+*since)
	if err := writeReports(base, results, *since, now); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}

	failed, attempts, measured := 0, 0, 0
	var tokens models.TokenUsage
	for _, r := range results {
		for _, attempt := range r.Attempts {
			attempts++
			if u := attempt.Usage; u != nil {
				measured++
				tokens.Input += u.Input
				tokens.Cached += u.Cached
				tokens.Output += u.Output
				tokens.Reasoning += u.Reasoning
			}
		}
		if r.Insight == nil {
			failed++
		}
	}
	fmt.Printf("Analyzed %d repos (%d failed).\nReport: %s.md\nData:   %s.json\n", len(results), failed, base, base)
	fmt.Printf("%d research attempts in %s.\n", attempts, time.Since(started).Round(time.Second))
	if measured > 0 {
		fmt.Printf("Codex usage (%d/%d attempts) — %d input (%d cached), %d output (%d reasoning)\n", measured, attempts, tokens.Input, tokens.Cached, tokens.Output, tokens.Reasoning)
	}
	if failed > 0 {
		os.Exit(1)
	}
}

func writeReports(base string, results []services.Result, since string, now time.Time) error {
	if err := os.MkdirAll(filepath.Dir(base), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(base+".md", []byte(services.RenderMarkdown(results, since, now)), 0o644); err != nil {
		return err
	}
	data, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(base+".json", data, 0o644)
}
