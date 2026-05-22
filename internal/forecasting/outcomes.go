package forecasting

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"manax/agent-stack/internal/assistant"
	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/fileops"
)

// OutcomeDataset stores operator-labeled historical outcomes used for empirical forecast calibration.
type OutcomeDataset struct {
	// Version identifies the outcome-file schema for future migrations.
	Version int `json:"version"`
	// UpdatedAt is the UTC time when the outcome dataset was most recently written.
	UpdatedAt time.Time `json:"updated_at"`
	// Records contains individual forecast-outcome labels.
	Records []OutcomeRecord `json:"records"`
}

// OutcomeRecord captures one resolved forecast label and its original score context.
type OutcomeRecord struct {
	// ID is a stable local identifier for this label.
	ID string `json:"id"`
	// ForecastID is the assistant forecast ID that the operator labeled, when known.
	ForecastID string `json:"forecast_id,omitempty"`
	// DedupeKey is the source-ingestion deduplication key associated with the labeled forecast.
	DedupeKey string `json:"dedupe_key,omitempty"`
	// SourceKind is the normalized source kind from the forecast record.
	SourceKind string `json:"source_kind"`
	// Subject is the canonical entity or topic associated with the forecast.
	Subject string `json:"subject,omitempty"`
	// Signal is the most relevant normalized signal bucket chosen for calibration.
	Signal string `json:"signal,omitempty"`
	// PredictedProbability is the probability value that was visible before the outcome was known.
	PredictedProbability float64 `json:"predicted_probability"`
	// PredictedConfidence is the confidence value that was visible before the outcome was known.
	PredictedConfidence float64 `json:"predicted_confidence"`
	// Happened records whether the forecasted or watched event occurred.
	Happened bool `json:"happened"`
	// ObservedAt is the UTC time at which the outcome became known.
	ObservedAt time.Time `json:"observed_at"`
	// LabeledAt is the UTC time at which the operator entered the label.
	LabeledAt time.Time `json:"labeled_at"`
	// Note stores a bounded operator explanation for auditability.
	Note string `json:"note,omitempty"`
}

// OutcomeSummary contains small aggregate counts for Web UI status panels.
type OutcomeSummary struct {
	// Total is the number of labeled outcome records.
	Total int `json:"total"`
	// Positive is the number of records whose event occurred.
	Positive int `json:"positive"`
	// Negative is the number of records whose event did not occur.
	Negative int `json:"negative"`
	// BySourceKind contains outcome counts keyed by source kind.
	BySourceKind map[string]int `json:"by_source_kind"`
}

// CalibrationReport summarizes empirical forecast calibration quality over labeled outcomes.
type CalibrationReport struct {
	// Total is the number of labeled outcomes included in the report.
	Total int `json:"total"`
	// BrierScore is the mean squared error between predicted probabilities and binary outcomes.
	BrierScore float64 `json:"brier_score"`
	// ExpectedCalibrationError is the weighted average absolute gap between bucket mean prediction and observed frequency.
	ExpectedCalibrationError float64 `json:"expected_calibration_error"`
	// PositiveRate is the empirical event frequency across all labeled outcomes.
	PositiveRate float64 `json:"positive_rate"`
	// BucketCount is the number of non-empty probability buckets used for ECE.
	BucketCount int `json:"bucket_count"`
	// Buckets contains non-empty probability-bucket diagnostics ordered by lower probability bound.
	Buckets []CalibrationBucketReport `json:"buckets"`
	// BySourceKind contains source-specific calibration reports for sources with at least one label.
	BySourceKind map[string]CalibrationSourceReport `json:"by_source_kind"`
}

// CalibrationBucketReport contains one probability-bucket reliability diagnostic.
type CalibrationBucketReport struct {
	// LowerBound is the inclusive lower probability bound for this bucket.
	LowerBound float64 `json:"lower_bound"`
	// UpperBound is the exclusive upper probability bound except for the final bucket.
	UpperBound float64 `json:"upper_bound"`
	// SampleCount is the number of outcome labels assigned to the bucket.
	SampleCount int `json:"sample_count"`
	// PredictedMean is the mean predicted probability inside the bucket.
	PredictedMean float64 `json:"predicted_mean"`
	// ObservedFrequency is the empirical positive frequency inside the bucket.
	ObservedFrequency float64 `json:"observed_frequency"`
	// AbsoluteGap is the absolute difference between PredictedMean and ObservedFrequency.
	AbsoluteGap float64 `json:"absolute_gap"`
}

// CalibrationSourceReport contains source-specific calibration metrics.
type CalibrationSourceReport struct {
	// SampleCount is the number of labels for this source kind.
	SampleCount int `json:"sample_count"`
	// BrierScore is the source-specific mean squared probability error.
	BrierScore float64 `json:"brier_score"`
	// PositiveRate is the source-specific empirical event frequency.
	PositiveRate float64 `json:"positive_rate"`
}

// LoadOutcomeDataset reads a labeled-outcome file or returns an initialized empty dataset.
func LoadOutcomeDataset(path string) (OutcomeDataset, error) {
	dataset := newOutcomeDataset()
	if strings.TrimSpace(path) == "" {
		return dataset, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) || len(data) == 0 {
		return dataset, nil
	}
	if err != nil {
		return OutcomeDataset{}, err
	}
	if err := json.Unmarshal(data, &dataset); err != nil {
		return OutcomeDataset{}, err
	}
	dataset.ensure()
	return dataset, nil
}

// SaveOutcomeDataset writes a labeled-outcome file with private filesystem permissions.
func SaveOutcomeDataset(path string, dataset OutcomeDataset) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("forecasting outcome file path is empty")
	}
	dataset.ensure()
	dataset.UpdatedAt = time.Now().UTC()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(dataset, "", "  ")
	if err != nil {
		return err
	}
	return fileops.WriteFileAtomic(path, append(data, '\n'), 0o600)
}

// ListOutcomes returns the labeled outcomes currently visible to this ingestor.
func (i *Ingestor) ListOutcomes() (OutcomeDataset, error) {
	if i == nil {
		return newOutcomeDataset(), nil
	}
	return LoadOutcomeDataset(i.cfg.Calibration.OutcomesFile)
}

// UpsertOutcome validates, normalizes, and stores one labeled outcome record.
func (i *Ingestor) UpsertOutcome(record OutcomeRecord) (OutcomeRecord, error) {
	if i == nil {
		return OutcomeRecord{}, errors.New("forecasting ingestor is disabled")
	}
	dataset, err := LoadOutcomeDataset(i.cfg.Calibration.OutcomesFile)
	if err != nil {
		return OutcomeRecord{}, err
	}
	record = normalizeOutcomeRecord(record, time.Now().UTC())
	if record.SourceKind == "" {
		return OutcomeRecord{}, errors.New("outcome source_kind is required")
	}
	if record.PredictedProbability < 0 || record.PredictedProbability > 1 {
		return OutcomeRecord{}, errors.New("outcome predicted_probability must be between 0 and 1")
	}
	if record.PredictedConfidence < 0 || record.PredictedConfidence > 1 {
		return OutcomeRecord{}, errors.New("outcome predicted_confidence must be between 0 and 1")
	}
	updated := false
	for index := range dataset.Records {
		if dataset.Records[index].ID == record.ID {
			dataset.Records[index] = record
			updated = true
			break
		}
	}
	if !updated {
		dataset.Records = append(dataset.Records, record)
	}
	if err := SaveOutcomeDataset(i.cfg.Calibration.OutcomesFile, dataset); err != nil {
		return OutcomeRecord{}, err
	}
	return record, nil
}

// DeleteOutcome removes one labeled outcome by ID and reports whether it existed.
func (i *Ingestor) DeleteOutcome(id string) (bool, error) {
	if i == nil {
		return false, errors.New("forecasting ingestor is disabled")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return false, errors.New("outcome id is required")
	}
	dataset, err := LoadOutcomeDataset(i.cfg.Calibration.OutcomesFile)
	if err != nil {
		return false, err
	}
	kept := dataset.Records[:0]
	deleted := false
	for _, record := range dataset.Records {
		if record.ID == id {
			deleted = true
			continue
		}
		kept = append(kept, record)
	}
	dataset.Records = kept
	if err := SaveOutcomeDataset(i.cfg.Calibration.OutcomesFile, dataset); err != nil {
		return false, err
	}
	return deleted, nil
}

// OutcomeSummary returns aggregate outcome counts for status responses.
func (d OutcomeDataset) OutcomeSummary() OutcomeSummary {
	d.ensure()
	summary := OutcomeSummary{Total: len(d.Records), BySourceKind: map[string]int{}}
	for _, record := range d.Records {
		if record.Happened {
			summary.Positive++
		} else {
			summary.Negative++
		}
		kind := normalizeToken(record.SourceKind, 64)
		if kind != "" {
			summary.BySourceKind[kind]++
		}
	}
	return summary
}

// CalibrationReport builds reliability, Brier-score, and bucket diagnostics from labeled outcomes.
func (d OutcomeDataset) CalibrationReport(bucketCount int) CalibrationReport {
	d.ensure()
	if bucketCount <= 0 {
		bucketCount = 10
	}
	if bucketCount > 100 {
		bucketCount = 100
	}
	report := CalibrationReport{Total: len(d.Records), Buckets: []CalibrationBucketReport{}, BySourceKind: map[string]CalibrationSourceReport{}}
	if len(d.Records) == 0 {
		return report
	}
	buckets := make([]calibrationAccumulator, bucketCount)
	bySource := map[string]calibrationAccumulator{}
	var brier float64
	var positive float64
	for _, record := range d.Records {
		prediction := clamp01(record.PredictedProbability)
		outcome := 0.0
		if record.Happened {
			outcome = 1
			positive++
		}
		delta := prediction - outcome
		brier += delta * delta
		index := int(math.Floor(prediction * float64(bucketCount)))
		if index >= bucketCount {
			index = bucketCount - 1
		}
		buckets[index].Add(prediction, outcome)
		kind := normalizeToken(record.SourceKind, 64)
		if kind != "" {
			accumulator := bySource[kind]
			accumulator.Add(prediction, outcome)
			bySource[kind] = accumulator
		}
	}
	report.BrierScore = brier / float64(len(d.Records))
	report.PositiveRate = positive / float64(len(d.Records))
	for index, bucket := range buckets {
		if bucket.Count == 0 {
			continue
		}
		entry := bucket.Report(float64(index)/float64(bucketCount), float64(index+1)/float64(bucketCount))
		report.ExpectedCalibrationError += float64(bucket.Count) / float64(len(d.Records)) * entry.AbsoluteGap
		report.Buckets = append(report.Buckets, entry)
	}
	report.BucketCount = len(report.Buckets)
	for source, accumulator := range bySource {
		if accumulator.Count == 0 {
			continue
		}
		report.BySourceKind[source] = CalibrationSourceReport{SampleCount: accumulator.Count, BrierScore: accumulator.Brier / float64(accumulator.Count), PositiveRate: accumulator.Observed / float64(accumulator.Count)}
	}
	return report
}

// calibrationAccumulator stores enough aggregate statistics to build calibration reports without retaining raw records.
type calibrationAccumulator struct {
	// Count is the number of records accumulated.
	Count int
	// Predicted is the sum of predicted probabilities.
	Predicted float64
	// Observed is the sum of binary outcomes.
	Observed float64
	// Brier is the sum of squared probability errors.
	Brier float64
}

// Add includes one prediction/outcome pair in the accumulator.
func (a *calibrationAccumulator) Add(prediction float64, outcome float64) {
	prediction = clamp01(prediction)
	outcome = clamp01(outcome)
	a.Count++
	a.Predicted += prediction
	a.Observed += outcome
	delta := prediction - outcome
	a.Brier += delta * delta
}

// Report converts aggregate bucket statistics into a UI-facing calibration bucket entry.
func (a calibrationAccumulator) Report(lowerBound float64, upperBound float64) CalibrationBucketReport {
	if a.Count == 0 {
		return CalibrationBucketReport{LowerBound: lowerBound, UpperBound: upperBound}
	}
	predictedMean := a.Predicted / float64(a.Count)
	observedFrequency := a.Observed / float64(a.Count)
	return CalibrationBucketReport{LowerBound: lowerBound, UpperBound: upperBound, SampleCount: a.Count, PredictedMean: predictedMean, ObservedFrequency: observedFrequency, AbsoluteGap: math.Abs(predictedMean - observedFrequency)}
}

// outcomeBucketsFromFile builds empirical calibration buckets from operator-labeled historical outcomes.
func outcomeBucketsFromFile(cfg config.ForecastingCalibrationConfig) []CalibrationBucket {
	if !cfg.AutoBuildFromOutcomes || strings.TrimSpace(cfg.OutcomesFile) == "" {
		return nil
	}
	dataset, err := LoadOutcomeDataset(cfg.OutcomesFile)
	if err != nil || len(dataset.Records) == 0 {
		return nil
	}
	minSamples := maxInt(cfg.OutcomeMinSamples, maxInt(cfg.MinSamples, 1))
	groups := map[string][]OutcomeRecord{}
	for _, record := range dataset.Records {
		kind := normalizeToken(record.SourceKind, 64)
		if kind == "" {
			continue
		}
		signal := normalizeToken(record.Signal, 64)
		groups[kind+"|"+signal] = append(groups[kind+"|"+signal], record)
		groups[kind+"|"] = append(groups[kind+"|"], record)
	}
	buckets := make([]CalibrationBucket, 0, len(groups))
	for key, records := range groups {
		if len(records) < minSamples {
			continue
		}
		parts := strings.SplitN(key, "|", 2)
		bucket := CalibrationBucket{SourceKind: parts[0], SampleCount: len(records), ConfidenceMultiplier: 1}
		if len(parts) > 1 {
			bucket.Signal = parts[1]
		}
		var predicted float64
		var observed float64
		var confidence float64
		for _, record := range records {
			predicted += clamp01(record.PredictedProbability)
			confidence += clamp01(record.PredictedConfidence)
			if record.Happened {
				observed++
			}
		}
		bucket.PredictedMean = predicted / float64(len(records))
		bucket.ObservedFrequency = observed / float64(len(records))
		meanConfidence := confidence / float64(len(records))
		bucket.ConfidenceMultiplier = clampFloat(0.75+meanConfidence*0.35, 0.5, 1.25)
		buckets = append(buckets, bucket)
	}
	return buckets
}

// OutcomeRecordFromForecast creates a prefilled outcome label from an existing forecast record.
func OutcomeRecordFromForecast(forecast assistant.ForecastItem, happened bool, note string, observedAt time.Time) OutcomeRecord {
	probability := 0.5
	if forecast.Probability != nil {
		probability = clamp01(*forecast.Probability)
	}
	signal := ""
	if len(forecast.Signals) > 0 {
		signal = forecast.Signals[0]
	}
	return normalizeOutcomeRecord(OutcomeRecord{
		ForecastID:           forecast.ID,
		DedupeKey:            forecast.DedupeKey,
		SourceKind:           forecast.SourceKind,
		Subject:              forecast.Subject,
		Signal:               signal,
		PredictedProbability: probability,
		PredictedConfidence:  clamp01(forecast.Confidence),
		Happened:             happened,
		ObservedAt:           observedAt,
		Note:                 note,
	}, time.Now().UTC())
}

// newOutcomeDataset returns an empty labeled-outcome file model.
func newOutcomeDataset() OutcomeDataset {
	return OutcomeDataset{Version: 1, UpdatedAt: time.Now().UTC(), Records: []OutcomeRecord{}}
}

// ensure repairs missing fields after JSON loading or client submission.
func (d *OutcomeDataset) ensure() {
	if d.Version == 0 {
		d.Version = 1
	}
	if d.UpdatedAt.IsZero() {
		d.UpdatedAt = time.Now().UTC()
	}
	if d.Records == nil {
		d.Records = []OutcomeRecord{}
	}
}

// normalizeOutcomeRecord fills IDs, timestamps, bounded strings, and normalized buckets for one outcome label.
func normalizeOutcomeRecord(record OutcomeRecord, now time.Time) OutcomeRecord {
	record.ForecastID = boundedString(strings.TrimSpace(record.ForecastID), 120)
	record.DedupeKey = normalizeDedupeKey(record.DedupeKey)
	record.SourceKind = normalizeToken(record.SourceKind, 64)
	record.Subject = boundedString(strings.TrimSpace(record.Subject), 240)
	record.Signal = normalizeToken(record.Signal, 64)
	record.PredictedProbability = clamp01(record.PredictedProbability)
	record.PredictedConfidence = clamp01(record.PredictedConfidence)
	record.Note = boundedString(strings.TrimSpace(record.Note), 1000)
	if record.ObservedAt.IsZero() {
		record.ObservedAt = now
	}
	record.ObservedAt = record.ObservedAt.UTC()
	if record.LabeledAt.IsZero() {
		record.LabeledAt = now
	}
	record.LabeledAt = record.LabeledAt.UTC()
	if strings.TrimSpace(record.ID) == "" {
		seed := record.ForecastID + "|" + record.DedupeKey + "|" + record.SourceKind + "|" + record.Signal + "|" + record.ObservedAt.Format(time.RFC3339Nano)
		record.ID = "outcome-" + shortHash(seed, 16)
	}
	record.ID = normalizeDedupeKey(record.ID)
	return record
}
