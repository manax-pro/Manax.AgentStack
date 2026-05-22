package people

import (
	"sort"
	"strings"
)

// EntityLinkEvaluationCase stores one labeled duplicate-linking pair for offline quality measurement.
type EntityLinkEvaluationCase struct {
	// ID is an optional stable row identifier from the labeled corpus or evaluation fixture.
	ID string `json:"id,omitempty"`
	// Left is the first entity record participating in the pairwise duplicate-linking decision.
	Left PersonRecord `json:"left"`
	// Right is the second entity record participating in the pairwise duplicate-linking decision.
	Right PersonRecord `json:"right"`
	// SameEntity is true when the two records should be linked or merged according to the gold label.
	SameEntity bool `json:"same_entity"`
}

// EntityLinkCaseResult stores the model score and binary decision for one labeled pair.
type EntityLinkCaseResult struct {
	// ID is copied from the input case for traceability.
	ID string `json:"id,omitempty"`
	// Score is the deterministic duplicate-linking score in the [0,1] range.
	Score float64 `json:"score"`
	// PredictedSameEntity records whether Score reached the configured threshold.
	PredictedSameEntity bool `json:"predicted_same_entity"`
	// SameEntity is the gold label supplied by the evaluation fixture.
	SameEntity bool `json:"same_entity"`
	// Reasons explains the matching signals that contributed to Score.
	Reasons []string `json:"reasons,omitempty"`
	// LeftID is the normalized local identifier of the left entity record.
	LeftID string `json:"left_id,omitempty"`
	// RightID is the normalized local identifier of the right entity record.
	RightID string `json:"right_id,omitempty"`
}

// EntityLinkEvaluationResult summarizes pairwise duplicate-linking precision, recall, and false-merge budget usage.
type EntityLinkEvaluationResult struct {
	// Threshold is the minimum duplicate-linking score that produced PredictedSameEntity decisions.
	Threshold float64 `json:"threshold"`
	// Total is the number of labeled cases evaluated.
	Total int `json:"total"`
	// TruePositive is the number of correctly linked duplicate pairs.
	TruePositive int `json:"true_positive"`
	// FalsePositive is the number of non-duplicate pairs incorrectly linked together.
	FalsePositive int `json:"false_positive"`
	// TrueNegative is the number of correctly separated non-duplicate pairs.
	TrueNegative int `json:"true_negative"`
	// FalseNegative is the number of duplicate pairs missed by the threshold.
	FalseNegative int `json:"false_negative"`
	// Precision is true_positive / predicted_positive.
	Precision float64 `json:"precision"`
	// Recall is true_positive / actual_positive.
	Recall float64 `json:"recall"`
	// F1 is the harmonic mean of precision and recall.
	F1 float64 `json:"f1"`
	// FalseMergeRate is false_positive / actual_negative and measures unsafe merge pressure.
	FalseMergeRate float64 `json:"false_merge_rate"`
	// FalseMergeBudget is the operator-supplied maximum acceptable false-merge rate for this evaluation run.
	FalseMergeBudget float64 `json:"false_merge_budget"`
	// BudgetExceeded reports whether FalseMergeRate is above FalseMergeBudget.
	BudgetExceeded bool `json:"budget_exceeded"`
	// Cases contains bounded per-case diagnostics sorted by descending score.
	Cases []EntityLinkCaseResult `json:"cases"`
}

// EvaluateEntityLinking measures deterministic duplicate-linking quality against a labeled pair corpus.
func EvaluateEntityLinking(cases []EntityLinkEvaluationCase, threshold float64, falseMergeBudget float64) EntityLinkEvaluationResult {
	threshold = clamp01(threshold)
	if threshold == 0 {
		threshold = 0.7
	}
	falseMergeBudget = clamp01(falseMergeBudget)
	result := EntityLinkEvaluationResult{Threshold: threshold, FalseMergeBudget: falseMergeBudget, Cases: make([]EntityLinkCaseResult, 0, len(cases))}
	for _, item := range cases {
		left := normalizedEvaluationRecord(item.Left, "left")
		right := normalizedEvaluationRecord(item.Right, "right")
		score, reasons := duplicateScore(left, right)
		predicted := score >= threshold
		caseResult := EntityLinkCaseResult{ID: item.ID, Score: score, PredictedSameEntity: predicted, SameEntity: item.SameEntity, Reasons: reasons, LeftID: left.ID, RightID: right.ID}
		result.Cases = append(result.Cases, caseResult)
		result.Total++
		switch {
		case predicted && item.SameEntity:
			result.TruePositive++
		case predicted && !item.SameEntity:
			result.FalsePositive++
		case !predicted && item.SameEntity:
			result.FalseNegative++
		default:
			result.TrueNegative++
		}
	}
	result.Precision = safeRatio(result.TruePositive, result.TruePositive+result.FalsePositive)
	result.Recall = safeRatio(result.TruePositive, result.TruePositive+result.FalseNegative)
	if result.Precision+result.Recall > 0 {
		result.F1 = 2 * result.Precision * result.Recall / (result.Precision + result.Recall)
	}
	result.FalseMergeRate = safeRatio(result.FalsePositive, result.FalsePositive+result.TrueNegative)
	result.BudgetExceeded = result.FalseMergeRate > result.FalseMergeBudget
	sort.SliceStable(result.Cases, func(left int, right int) bool {
		if result.Cases[left].Score == result.Cases[right].Score {
			return result.Cases[left].ID < result.Cases[right].ID
		}
		return result.Cases[left].Score > result.Cases[right].Score
	})
	return result
}

func safeRatio(numerator int, denominator int) float64 {
	if denominator <= 0 {
		return 0
	}
	return float64(numerator) / float64(denominator)
}

func normalizedEvaluationRecord(record PersonRecord, fallback string) PersonRecord {
	originalID := strings.TrimSpace(record.ID)
	record = NormalizeRecord(record)
	if originalID == "" {
		record.ID = deterministicRecordID(record) + "-" + fallback
	}
	if record.ID == "" {
		record.ID = fallback
	}
	return record
}
