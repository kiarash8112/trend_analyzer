package models

import (
	"strings"
	"time"
)

// History is the reusable subset of a report. Its JSON keys also match older
// cache files that stored a complete insight.
type History struct {
	Repo          string          `json:"repo"`
	AnalyzedAt    time.Time       `json:"analyzed_at"`
	LaunchChannel string          `json:"launch_channel,omitempty"`
	LaunchDate    string          `json:"launch_date,omitempty"`
	LaunchURL     string          `json:"launch_url,omitempty"`
	Timeline      []TimelineEvent `json:"timeline,omitempty"`
}

func (in TrendInsight) History() History {
	h := History{Repo: in.Repo, AnalyzedAt: in.AnalyzedAt}
	if in.LaunchURL != "" {
		h.LaunchChannel, h.LaunchDate, h.LaunchURL = in.LaunchChannel, in.LaunchDate, in.LaunchURL
	}
	for _, e := range in.Timeline {
		if e.SourceURL != "" && !strings.Contains(strings.ToLower(e.Event), "trending") && !strings.HasPrefix(e.SourceURL, "https://github.com/trending") {
			h.Timeline = append(h.Timeline, e)
		}
	}
	return h
}
