package services

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"trend_analyzer/src/models"
)

// ReportSummary describes one saved report file.
type ReportSummary struct {
	Name      string `json:"name"` // file name without .json, e.g. 2026-10-27-daily
	Date      string `json:"date"`
	Since     string `json:"since"`
	RepoCount int    `json:"repo_count"`
}

// ErrReportNotFound is returned for unknown or invalid report names.
var ErrReportNotFound = errors.New("report not found")

var reportName = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})-(daily|weekly|monthly)$`)

// ListReports returns the JSON reports in dir, newest first.
func ListReports(dir string) ([]ReportSummary, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}

	out := []ReportSummary{}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".json")
		m := reportName.FindStringSubmatch(name)
		if m == nil {
			continue
		}
		var results []json.RawMessage
		if b, err := os.ReadFile(f); err != nil || json.Unmarshal(b, &results) != nil {
			continue
		}
		out = append(out, ReportSummary{Name: name, Date: m[1], Since: m[2], RepoCount: len(results)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out, nil
}

// ReadReport returns the raw JSON of the named report.
func ReadReport(dir, name string) ([]byte, error) {
	if !reportName.MatchString(name) {
		return nil, ErrReportNotFound
	}
	b, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrReportNotFound
	}
	return b, err
}

// RecentInsights returns the newest analysis of each repo in the reports dated
// on or after since, keyed by "owner/name". Failed analyses are left out, so
// those repos get another try.
func RecentInsights(dir string, since time.Time) (map[string]*models.TrendInsight, error) {
	reports, err := ListReports(dir)
	if err != nil {
		return nil, err
	}
	cutoff := since.Format(time.DateOnly)

	insights := map[string]*models.TrendInsight{}
	for _, report := range reports { // newest first, so the first analysis seen wins
		if report.Date < cutoff {
			continue
		}
		b, err := ReadReport(dir, report.Name)
		if err != nil {
			return nil, err
		}
		var results []Result
		if err := json.Unmarshal(b, &results); err != nil {
			return nil, err
		}
		for _, res := range results {
			name := res.Evidence.Repo.FullName()
			if _, seen := insights[name]; !seen && res.Insight != nil {
				insights[name] = res.Insight
			}
		}
	}
	return insights, nil
}
