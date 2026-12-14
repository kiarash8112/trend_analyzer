package cache

import (
	"os"
	"strings"
	"testing"
	"time"

	"trend_analyzer/src/models"
)

func TestOnlyHistoryPersisted(t *testing.T) {
	store := New(t.TempDir())
	in := models.TrendInsight{
		Repo: "org/project", AnalyzedAt: time.Now(), LaunchURL: "https://example.com/launch",
		WhyPopular: []string{"stale analysis"},
		Timeline: []models.TimelineEvent{
			{Event: "Launch", SourceURL: "https://example.com/launch"},
			{Event: "Trending spike", SourceURL: "https://github.com/trending"},
			{Event: "Unsourced"},
		},
	}
	if err := store.Put(in); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(store.path(in.Repo))
	if err != nil {
		t.Fatal(err)
	}
	for _, unwanted := range []string{"why_popular", "Trending spike", "Unsourced"} {
		if strings.Contains(string(b), unwanted) {
			t.Fatalf("cached %q", unwanted)
		}
	}
	got, ok := store.Get(in.Repo, time.Hour)
	if !ok || len(got.Timeline) != 1 || got.LaunchURL != in.LaunchURL {
		t.Fatal("missing launch history")
	}
}
