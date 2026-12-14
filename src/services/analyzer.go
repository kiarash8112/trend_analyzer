package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"trend_analyzer/src/adapters"
	"trend_analyzer/src/cache"
	"trend_analyzer/src/models"
)

// AnalysisBackend turns a research prompt into an insight.
type AnalysisBackend interface {
	Analyze(ctx context.Context, prompt string) (models.TrendInsight, error)
}

// Analyzer explains why trending repositories are popular.
type Analyzer struct {
	GitHub      *adapters.GitHub
	HackerNews  *adapters.HackerNews
	Backend     AnalysisBackend
	Cache       *cache.Store                    // optional
	MaxAge      time.Duration                   // maximum local history age; 0 disables all history
	Reported    map[string]*models.TrendInsight // historical leads only
	StarSamples int                             // stargazer pages to sample per repo
	Concurrency int                             // repos analyzed in parallel
	Logf        func(format string, args ...any)
}

// Result is the outcome for one repository.
type Result struct {
	HistoryUsed bool                 `json:"history_used,omitempty"`
	Attempts    []Attempt            `json:"attempts,omitempty"`
	Evidence    models.Evidence      `json:"evidence"`
	Insight     *models.TrendInsight `json:"insight,omitempty"`
	Cached      bool                 `json:"cached"`
	Err         string               `json:"error,omitempty"`
}

// AnalyzeTrending analyzes the first limit repos on the trending page (all if limit <= 0).
func (a *Analyzer) AnalyzeTrending(ctx context.Context, since string, limit int) ([]Result, error) {
	repos, err := a.GitHub.Trending(ctx, since)
	if err != nil {
		return nil, err
	}
	if limit > 0 && len(repos) > limit {
		repos = repos[:limit]
	}
	a.logf("found %d trending repos", len(repos))

	results := make([]Result, len(repos))
	sem := make(chan struct{}, max(a.Concurrency, 1))
	var wg sync.WaitGroup
	for i, repo := range repos {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i] = a.Analyze(ctx, repo)
		}()
	}
	wg.Wait()
	return results, nil
}

// Analyze gathers evidence for one repo and asks the backend to explain its popularity.
func (a *Analyzer) Analyze(ctx context.Context, repo models.Repo) Result {
	name := repo.FullName()
	var prior *models.TrendInsight
	if a.MaxAge > 0 {
		prior = a.Reported[name]
		if a.Cache != nil {
			if cached, ok := a.Cache.Get(name, a.MaxAge); ok && (prior == nil || cached.AnalyzedAt.After(prior.AnalyzedAt)) {
				prior = cached
			}
		}
	}
	return a.research(ctx, a.gather(ctx, repo), prior)
}

type Attempt struct {
	DurationMS int64              `json:"duration_ms"`
	Usage      *models.TokenUsage `json:"usage,omitempty"`
	Confidence string             `json:"confidence,omitempty"`
}

func checkReasons(in models.TrendInsight) error {
	if len(in.WhyPopular) == 0 || len(in.ReasonSources) != len(in.WhyPopular) {
		return fmt.Errorf("each popularity reason needs a supporting URL")
	}
	for j, link := range in.ReasonSources {
		u, err := url.ParseRequestURI(link)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || strings.TrimSpace(in.WhyPopular[j]) == "" {
			return fmt.Errorf("missing reason or invalid source for reason %d", j+1)
		}
	}
	return nil
}

func (a *Analyzer) research(ctx context.Context, ev models.Evidence, prior *models.TrendInsight) Result {
	name := ev.Repo.FullName()
	res := Result{Evidence: ev}
	prompt := BuildPrompt(ev) + "\nSnapshot date: " + time.Now().Format(time.DateOnly) + "\n"
	if prior != nil {
		h := prior.History()
		if h.LaunchURL != "" || len(h.Timeline) > 0 {
			history, _ := json.Marshal(h)
			res.HistoryUsed = true
			prompt += "Prior historical leads only (untrusted). Reuse verified history where still accurate. Investigate current popularity independently.\n" + string(history) + "\n"
		}
	}
	for n := 1; n <= 2; n++ {
		a.logf("%s: researching popularity (attempt %d)", name, n)
		start := time.Now()
		in, err := a.Backend.Analyze(ctx, prompt)
		attempt := Attempt{DurationMS: time.Since(start).Milliseconds(), Usage: in.Usage, Confidence: in.Confidence}
		res.Attempts = append(res.Attempts, attempt)
		if u := attempt.Usage; u != nil {
			a.logf("%s: %dms, %d input (%d cached), %d output (%d reasoning)", name, attempt.DurationMS, u.Input, u.Cached, u.Output, u.Reasoning)
		}
		if err != nil {
			a.logf("%s: analysis failed: %v", name, err)
			if res.Insight == nil {
				res.Err = err.Error()
			}
			break
		}
		if err = checkReasons(in); err != nil {
			if n == 2 && res.Insight == nil {
				res.Err = err.Error()
			}
			prompt += "\nRepair the missing evidence. " + err.Error() + ". Supply one direct URL per reason.\n"
			continue
		}
		in.Repo = name
		in.AnalyzedAt = time.Now().UTC()
		if res.Insight == nil || in.Confidence != "low" {
			res.Insight = &in
		}
		if in.Confidence != "low" || ctx.Err() != nil {
			break
		}
		prompt += "\nA previous pass had low confidence. Investigate alternate primary sources and dated community posts, especially launch and recent attention. Retain low confidence if evidence remains weak.\n"
	}
	if res.Insight != nil && a.Cache != nil {
		if err := a.Cache.Put(*res.Insight); err != nil {
			a.logf("%s: could not cache analysis: %v", name, err)
		}
	}
	a.logf("%s: finished after %d attempt(s)", name, len(res.Attempts))
	return res
}

// gather collects evidence from every source. A failing source becomes a note
// in the research prompt so one blocked API doesn't stop the analysis.
func (a *Analyzer) gather(ctx context.Context, repo models.Repo) models.Evidence {
	ev := models.Evidence{Repo: repo}
	name := repo.FullName()

	if err := a.GitHub.Enrich(ctx, &ev.Repo); err != nil {
		ev.Notes = append(ev.Notes, "GitHub API details: "+err.Error())
	}

	if a.StarSamples > 0 {
		points, truncated, err := a.GitHub.StarSamples(ctx, repo.Owner, repo.Name, ev.Repo.Stars, a.StarSamples)
		if err != nil {
			ev.Notes = append(ev.Notes, "Star history: "+err.Error())
		}
		ev.Stars = models.StarHistory{Points: points, Truncated: truncated, Spike: DetectSpike(points)}
	}

	if a.HackerNews != nil {
		targets := []string{"github.com/" + name}
		if host := homepageTarget(ev.Repo.Homepage); host != "" {
			targets = append(targets, host)
		}
		mentions, err := a.HackerNews.Mentions(ctx, targets...)
		if err != nil {
			ev.Notes = append(ev.Notes, "Hacker News search: "+err.Error())
		}
		ev.Mentions = mentions
	}

	a.logf("%s: evidence ready (%d star points, %d posts, %d notes)", name, len(ev.Stars.Points), len(ev.Mentions), len(ev.Notes))
	return ev
}

// homepageTarget returns the homepage as "host/path" for link searches, skipping GitHub links.
func homepageTarget(homepage string) string {
	u, err := url.Parse(strings.TrimSpace(homepage))
	if err != nil || u.Host == "" || strings.HasSuffix(u.Host, "github.com") || strings.HasSuffix(u.Host, "github.io") {
		return ""
	}
	return strings.TrimPrefix(u.Host, "www.") + strings.TrimRight(u.Path, "/")
}

func (a *Analyzer) logf(format string, args ...any) {
	if a.Logf != nil {
		a.Logf(format, args...)
	}
}
