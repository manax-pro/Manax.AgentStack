package people

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"sort"
	"strings"
	"time"
)

// EntityLinkFixtureFile stores CI-loadable labeled entity-linking cases and gate thresholds.
type EntityLinkFixtureFile struct {
	// Cases contains labeled duplicate and non-duplicate record pairs.
	Cases []EntityLinkEvaluationCase `json:"cases"`
	// Threshold is the duplicate score threshold used by the evaluator.
	Threshold float64 `json:"threshold,omitempty"`
	// FalseMergeBudget is the maximum accepted false-merge rate for the fixture.
	FalseMergeBudget float64 `json:"false_merge_budget,omitempty"`
	// Gate contains CI-style thresholds applied after pairwise evaluation.
	Gate EntityLinkGateThresholds `json:"gate,omitempty"`
}

// RetentionCalendarBucket groups retention actions by operator-facing deadline horizon.
type RetentionCalendarBucket struct {
	// ID is the stable bucket identifier used by the Web UI.
	ID string `json:"id"`
	// Label is the human-readable bucket label.
	Label string `json:"label"`
	// Items contains retention review or erase actions inside this bucket.
	Items []RetentionReviewItem `json:"items"`
}

// RetentionCalendarReport turns retention labels into a deadline-oriented work queue.
type RetentionCalendarReport struct {
	// GeneratedAt is the UTC time used to compute deadline buckets.
	GeneratedAt time.Time `json:"generated_at"`
	// Buckets contains past-due, due-this-week, due-this-month, future, and no-deadline groups.
	Buckets []RetentionCalendarBucket `json:"buckets"`
	// Total is the number of retention actions in all buckets.
	Total int `json:"total"`
	// DueNow is the number of actions whose Due flag is already true.
	DueNow int `json:"due_now"`
	// Explanation describes how to use this report safely.
	Explanation string `json:"explanation"`
}

// LoadEntityLinkFixtureFile reads JSON or JSONL entity-linking fixtures from disk for CI regression gates.
func LoadEntityLinkFixtureFile(path string) (EntityLinkFixtureFile, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return EntityLinkFixtureFile{}, errors.New("fixture path is required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return EntityLinkFixtureFile{}, err
	}
	if strings.HasSuffix(strings.ToLower(path), ".jsonl") {
		cases, err := decodeEntityLinkJSONL(data)
		if err != nil {
			return EntityLinkFixtureFile{}, err
		}
		return EntityLinkFixtureFile{Cases: cases, Threshold: 0.7, FalseMergeBudget: 0.02, Gate: EntityLinkGateThresholds{MinPrecision: 0.95, MinRecall: 0.8, MinF1: 0.85, MaxFalseMergeRate: 0.02, MinTotal: len(cases)}}, nil
	}
	var fixture EntityLinkFixtureFile
	if err := json.Unmarshal(data, &fixture); err != nil {
		return EntityLinkFixtureFile{}, err
	}
	fixture.Cases = normalizeEntityLinkCases(fixture.Cases)
	return fixture, nil
}

// RetentionCalendar returns a deadline-first view of retention review and erasure actions.
func (s *Store) RetentionCalendar(now time.Time) (RetentionCalendarReport, error) {
	report, err := s.RetentionReport(now)
	if err != nil {
		return RetentionCalendarReport{}, err
	}
	return BuildRetentionCalendar(report, now), nil
}

// BuildRetentionCalendar converts a retention report into stable deadline buckets.
func BuildRetentionCalendar(report RetentionSweepReport, now time.Time) RetentionCalendarReport {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	week := now.Add(7 * 24 * time.Hour)
	month := now.Add(30 * 24 * time.Hour)
	buckets := []RetentionCalendarBucket{
		{ID: "past_due", Label: "Past due / due now"},
		{ID: "week", Label: "Due within 7 days"},
		{ID: "month", Label: "Due within 30 days"},
		{ID: "future", Label: "Future deadline"},
		{ID: "no_deadline", Label: "No explicit deadline"},
	}
	for _, item := range report.Items {
		index := 4
		if item.Due || (!item.DueAt.IsZero() && !item.DueAt.After(now)) {
			index = 0
		} else if !item.DueAt.IsZero() && !item.DueAt.After(week) {
			index = 1
		} else if !item.DueAt.IsZero() && !item.DueAt.After(month) {
			index = 2
		} else if !item.DueAt.IsZero() {
			index = 3
		}
		buckets[index].Items = append(buckets[index].Items, item)
	}
	total := 0
	dueNow := 0
	for index := range buckets {
		sort.SliceStable(buckets[index].Items, func(left int, right int) bool {
			l := buckets[index].Items[left]
			r := buckets[index].Items[right]
			if l.DueAt.IsZero() != r.DueAt.IsZero() {
				return !l.DueAt.IsZero()
			}
			if !l.DueAt.Equal(r.DueAt) {
				return l.DueAt.Before(r.DueAt)
			}
			return l.DisplayName < r.DisplayName
		})
		total += len(buckets[index].Items)
		for _, item := range buckets[index].Items {
			if item.Due {
				dueNow++
			}
		}
	}
	return RetentionCalendarReport{GeneratedAt: now.UTC(), Buckets: buckets, Total: total, DueNow: dueNow, Explanation: "The retention calendar is a review queue, not a destructive process. Erasure still requires the retention sweeper endpoint."}
}

func decodeEntityLinkJSONL(data []byte) ([]EntityLinkEvaluationCase, error) {
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	scanner.Buffer(make([]byte, 4096), 2<<20)
	cases := make([]EntityLinkEvaluationCase, 0)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		var item EntityLinkEvaluationCase
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			return nil, err
		}
		cases = append(cases, item)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return normalizeEntityLinkCases(cases), nil
}

func normalizeEntityLinkCases(cases []EntityLinkEvaluationCase) []EntityLinkEvaluationCase {
	result := make([]EntityLinkEvaluationCase, 0, len(cases))
	for _, item := range cases {
		item.ID = boundedHumanText(item.ID, 120)
		item.Left = NormalizeRecord(item.Left)
		item.Right = NormalizeRecord(item.Right)
		if item.ID == "" {
			item.ID = item.Left.ID + "__" + item.Right.ID
		}
		result = append(result, item)
	}
	return result
}
