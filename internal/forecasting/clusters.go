package forecasting

import (
	"sort"
	"strings"
	"time"

	"manax/agent-stack/internal/assistant"
)

// BuildClusterReports groups observations by normalized subject and computes cross-source disagreement metrics.
func BuildClusterReports(observations []SourceObservation) []ClusterReport {
	if len(observations) == 0 {
		return nil
	}
	groups := make(map[string][]SourceObservation, len(observations))
	for _, observation := range observations {
		key := clusterKey(observation)
		if key == "" {
			continue
		}
		groups[key] = append(groups[key], observation)
	}
	reports := make([]ClusterReport, 0, len(groups))
	for key, group := range groups {
		report := clusterReportFromGroup(key, group)
		if len(report.SourceKinds) < 2 && !report.Disagreement {
			continue
		}
		reports = append(reports, report)
	}
	sort.SliceStable(reports, func(left int, right int) bool {
		if reports[left].Disagreement != reports[right].Disagreement {
			return reports[left].Disagreement
		}
		if reports[left].SourceKinds != nil && reports[right].SourceKinds != nil && len(reports[left].SourceKinds) != len(reports[right].SourceKinds) {
			return len(reports[left].SourceKinds) > len(reports[right].SourceKinds)
		}
		return reports[left].Key < reports[right].Key
	})
	if len(reports) > 20 {
		reports = reports[:20]
	}
	return reports
}

// clusterForecastsFromReports creates explicit review forecasts for source-disagreement clusters.
func clusterForecastsFromReports(reports []ClusterReport, now time.Time) []assistant.ForecastItem {
	forecasts := make([]assistant.ForecastItem, 0)
	for _, report := range reports {
		if !report.Disagreement || len(report.SourceKinds) < 2 {
			continue
		}
		probability := clamp01(maxFloat([]float64{report.ProbabilitySpread, report.ConfidenceSpread}))
		reviewAt := now.Add(2 * time.Hour)
		rationale := "Cross-source cluster " + report.Subject + " has material disagreement across " + strings.Join(report.SourceKinds, ", ") + ". This is a monitoring-priority record, not an autonomous final prediction."
		forecasts = append(forecasts, assistant.ForecastItem{
			ID:                  "live-cluster-" + shortHash(report.Key, 12),
			Topic:               "Source disagreement watch: " + report.Subject,
			Horizon:             "review",
			State:               assistant.ForecastActive,
			Confidence:          clamp01(0.45 + float64(len(report.SourceKinds))*0.08),
			Probability:         &probability,
			Rationale:           rationale,
			Signals:             []string{"cross_source_cluster", "source_disagreement"},
			Sources:             []assistant.Source{{Label: "Manax source-ingestion cluster", Note: rationale}},
			Origin:              "live_ingestion",
			SourceKind:          "cross_source_cluster",
			Subject:             report.Subject,
			DedupeKey:           "cross_source_cluster:" + report.Key,
			EvidenceFingerprint: shortHash(report.Key+strings.Join(report.SourceKinds, ","), 24),
			LastObservedAt:      &now,
			NextReviewAt:        &reviewAt,
		})
	}
	return forecasts
}

// clusterReportFromGroup computes one report from a subject cluster.
func clusterReportFromGroup(key string, group []SourceObservation) ClusterReport {
	sourceSet := make(map[string]struct{}, len(group))
	sources := make([]string, 0, len(group))
	subject := key
	minConfidence := 1.0
	maxConfidence := 0.0
	minProbability := 1.0
	maxProbability := 0.0
	probabilityCount := 0
	for _, observation := range group {
		if observation.Subject != "" {
			subject = observation.Subject
		}
		kind := normalizeToken(observation.Kind, 64)
		if kind != "" {
			if _, ok := sourceSet[kind]; !ok {
				sourceSet[kind] = struct{}{}
				sources = append(sources, kind)
			}
		}
		if observation.Confidence < minConfidence {
			minConfidence = observation.Confidence
		}
		if observation.Confidence > maxConfidence {
			maxConfidence = observation.Confidence
		}
		if observation.Probability != nil {
			value := *observation.Probability
			if probabilityCount == 0 || value < minProbability {
				minProbability = value
			}
			if probabilityCount == 0 || value > maxProbability {
				maxProbability = value
			}
			probabilityCount++
		}
	}
	sort.Strings(sources)
	probabilitySpread := 0.0
	if probabilityCount >= 2 {
		probabilitySpread = clamp01(maxProbability - minProbability)
	}
	confidenceSpread := clamp01(maxConfidence - minConfidence)
	disagreement := len(sources) >= 2 && (probabilitySpread >= 0.35 || confidenceSpread >= 0.40)
	return ClusterReport{Key: key, Subject: subject, SourceKinds: sources, ObservationCount: len(group), ConfidenceSpread: confidenceSpread, ProbabilitySpread: probabilitySpread, Disagreement: disagreement}
}

// clusterKey derives a cross-source grouping key from subject terms while avoiding source-specific prefixes.
func clusterKey(observation SourceObservation) string {
	subject := strings.ToLower(strings.TrimSpace(observation.Subject))
	if subject == "" {
		subject = strings.ToLower(strings.TrimSpace(observation.Title))
	}
	for _, old := range []string{"/usd", " usd", "weather watch:", "crypto volatility watch:", "technology release watch:", "news risk watch:"} {
		subject = strings.ReplaceAll(subject, old, " ")
	}
	return normalizeDedupeKey(strings.Join(strings.Fields(subject), "-"))
}
