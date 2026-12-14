package services

import (
	"context"
	"errors"
	"strings"
	"testing"

	"trend_analyzer/src/models"
)

type fakeResearch struct {
	prompts []string
	results []models.TrendInsight
}

func (f *fakeResearch) Analyze(_ context.Context, prompt string) (models.TrendInsight, error) {
	f.prompts = append(f.prompts, prompt)
	if len(f.results) == 0 {
		return models.TrendInsight{}, errors.New("backend unavailable")
	}
	in := f.results[0]
	f.results = f.results[1:]
	return in, nil
}

func TestRefreshHistory(t *testing.T) {
	prior := &models.TrendInsight{
		LaunchURL: "https://example.com/launch", WhyPopular: []string{"old explanation"},
		Timeline: []models.TimelineEvent{
			{Event: "Prior milestone", SourceURL: "https://example.com/history"},
			{Event: "Trending yesterday", SourceURL: "https://github.com/trending"},
		},
	}
	ev := models.Evidence{Repo: models.Repo{Owner: "a", Name: "b", StarsInPeriod: 900, Period: "daily"}}
	f := &fakeResearch{results: []models.TrendInsight{{Confidence: "medium", WhyPopular: []string{"fresh"}, ReasonSources: []string{"https://example.com/new"}}}}
	a := Analyzer{Backend: f}
	r := a.research(context.Background(), ev, prior)
	if r.Cached || !r.HistoryUsed || r.Insight == nil || r.Insight.WhyPopular[0] != "fresh" || len(f.prompts) != 1 {
		t.Fatalf("expected new research: %+v", r)
	}
	p := f.prompts[0]
	if !strings.Contains(p, "Prior milestone") || !strings.Contains(p, "+900 today") || strings.Contains(p, "old explanation") || strings.Contains(p, "Trending yesterday") {
		t.Fatal("incorrect historical context")
	}
}

func TestQualityRetry(t *testing.T) {
	low := models.TrendInsight{Confidence: "low", WhyPopular: []string{"limited"}, ReasonSources: []string{"https://example.com/post"}}
	good := low
	good.Confidence = "medium"
	bad := good
	bad.ReasonSources = []string{"javascript:invalid"}
	for _, tt := range []struct {
		name    string
		results []models.TrendInsight
		want    string
	}{
		{"improved", []models.TrendInsight{low, good}, "medium"},
		{"bounded", []models.TrendInsight{low, low, good}, "low"},
		{"fallback", []models.TrendInsight{low}, "low"},
		{"fixed evidence", []models.TrendInsight{bad, good}, "medium"},
		{"invalid evidence", []models.TrendInsight{bad, bad}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeResearch{results: tt.results}
			a := Analyzer{Backend: f}
			r := a.research(context.Background(), models.Evidence{}, nil)
			if len(r.Attempts) != 2 || len(f.prompts) != 2 || r.HistoryUsed {
				t.Fatalf("unexpected attempts: %+v", r)
			}
			if tt.want == "" {
				if r.Insight != nil || r.Err == "" {
					t.Fatal("unsupported answer accepted")
				}
			} else if r.Insight == nil || r.Insight.Confidence != tt.want || r.Err != "" {
				t.Fatalf("unexpected answer: %+v", r)
			}
		})
	}
}
