package forecasting

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"time"

	"manax/agent-stack/internal/assistant"
	"manax/agent-stack/internal/config"
)

// CalibrationDataset stores empirically observed outcome frequencies for source/signal buckets.
type CalibrationDataset struct {
	// Version identifies the calibration-file schema for future migrations.
	Version int `json:"version"`
	// UpdatedAt is the UTC time when the dataset was produced or last curated.
	UpdatedAt time.Time `json:"updated_at"`
	// Buckets contains independent source/signal calibration records.
	Buckets []CalibrationBucket `json:"buckets"`
}

// CalibrationBucket defines one empirical score-adjustment bucket.
type CalibrationBucket struct {
	// SourceKind is the normalized live-ingestion adapter kind matched against an observation.
	SourceKind string `json:"source_kind"`
	// Signal is an optional normalized signal that must be present for this bucket to match.
	Signal string `json:"signal,omitempty"`
	// SampleCount is the number of historical labeled outcomes behind the bucket.
	SampleCount int `json:"sample_count"`
	// PredictedMean is the average uncalibrated probability observed in the historical bucket.
	PredictedMean float64 `json:"predicted_mean"`
	// ObservedFrequency is the empirical event frequency observed for the bucket.
	ObservedFrequency float64 `json:"observed_frequency"`
	// ConfidenceMultiplier scales confidence when the bucket has enough samples.
	ConfidenceMultiplier float64 `json:"confidence_multiplier"`
}

// Calibrator applies optional empirical calibration buckets to live observations.
type Calibrator struct {
	// enabled reports whether a non-empty calibration dataset is available.
	enabled bool
	// minSamples is the minimum bucket support before applying adjustments.
	minSamples int
	// buckets contains normalized calibration records.
	buckets []CalibrationBucket
}

// LoadCalibrator loads curated and outcome-derived calibration buckets when calibration is enabled.
func LoadCalibrator(cfg config.ForecastingCalibrationConfig) Calibrator {
	if !cfg.Enabled {
		return Calibrator{minSamples: maxInt(cfg.MinSamples, 1)}
	}
	var rawBuckets []CalibrationBucket
	if strings.TrimSpace(cfg.File) != "" {
		data, err := os.ReadFile(cfg.File)
		if err == nil && len(data) > 0 {
			var dataset CalibrationDataset
			if json.Unmarshal(data, &dataset) == nil {
				rawBuckets = append(rawBuckets, dataset.Buckets...)
			}
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return Calibrator{minSamples: maxInt(cfg.MinSamples, 1)}
		}
	}
	rawBuckets = append(rawBuckets, outcomeBucketsFromFile(cfg)...)
	buckets := make([]CalibrationBucket, 0, len(rawBuckets))
	for _, bucket := range rawBuckets {
		bucket.SourceKind = normalizeToken(bucket.SourceKind, 64)
		bucket.Signal = normalizeToken(bucket.Signal, 64)
		bucket.PredictedMean = clamp01(bucket.PredictedMean)
		bucket.ObservedFrequency = clamp01(bucket.ObservedFrequency)
		if bucket.ConfidenceMultiplier <= 0 {
			bucket.ConfidenceMultiplier = 1
		}
		if bucket.SourceKind == "" || bucket.SampleCount < maxInt(cfg.MinSamples, 1) {
			continue
		}
		buckets = append(buckets, bucket)
	}
	return Calibrator{enabled: len(buckets) > 0, minSamples: maxInt(cfg.MinSamples, 1), buckets: buckets}
}

// Apply adjusts one observation and reports whether any calibration bucket was applied.
func (c Calibrator) Apply(observation SourceObservation) (SourceObservation, bool) {
	if !c.enabled || len(c.buckets) == 0 {
		return observation, false
	}
	matched := false
	for _, bucket := range c.buckets {
		if !bucketMatchesObservation(bucket, observation) {
			continue
		}
		matched = true
		if observation.Probability != nil {
			adjusted := calibratedProbability(*observation.Probability, bucket)
			observation.Probability = &adjusted
		}
		observation.Confidence = clamp01(observation.Confidence * bucket.ConfidenceMultiplier)
		observation.Signals = append(observation.Signals, "calibrated")
	}
	if matched {
		observation.Signals = normalizeSignals(observation.Signals)
		observation.Fingerprint = shortHash(observation.Fingerprint+"|calibrated", 24)
	}
	return observation, matched
}

// applyCalibration applies the current calibrator to observations and matching forecast records.
func (i *Ingestor) applyCalibration(observations []SourceObservation, forecasts []assistant.ForecastItem) ([]SourceObservation, []assistant.ForecastItem, int) {
	if !i.calibrator.enabled || len(observations) == 0 {
		return observations, forecasts, 0
	}
	adjustedByKey := make(map[string]SourceObservation, len(observations))
	count := 0
	for index, observation := range observations {
		adjusted, ok := i.calibrator.Apply(observation)
		if !ok {
			continue
		}
		observations[index] = adjusted
		adjustedByKey[adjusted.DedupKey] = adjusted
		count++
	}
	for index, forecast := range forecasts {
		adjusted, ok := adjustedByKey[forecast.DedupeKey]
		if !ok {
			continue
		}
		forecasts[index] = forecastFromObservation(adjusted, forecast.ID, forecast.Horizon, nextReviewDuration(forecast, adjusted.ObservedAt))
	}
	return observations, forecasts, count
}

// bucketMatchesObservation checks source kind and optional signal membership.
func bucketMatchesObservation(bucket CalibrationBucket, observation SourceObservation) bool {
	if normalizeToken(observation.Kind, 64) != bucket.SourceKind {
		return false
	}
	if bucket.Signal == "" {
		return true
	}
	for _, signal := range observation.Signals {
		if normalizeToken(signal, 64) == bucket.Signal {
			return true
		}
	}
	return false
}

// calibratedProbability shrinks an uncalibrated probability toward the empirical observed frequency.
func calibratedProbability(value float64, bucket CalibrationBucket) float64 {
	if bucket.SampleCount <= 0 {
		return clamp01(value)
	}
	weight := clamp01(float64(bucket.SampleCount) / float64(bucket.SampleCount+100))
	return clamp01(value*(1-weight) + bucket.ObservedFrequency*weight)
}

// nextReviewDuration reconstructs a positive review interval from a forecast record when possible.
func nextReviewDuration(forecast assistant.ForecastItem, observedAt time.Time) time.Duration {
	if forecast.NextReviewAt == nil || forecast.NextReviewAt.IsZero() {
		return 2 * time.Hour
	}
	duration := forecast.NextReviewAt.UTC().Sub(observedAt.UTC())
	if duration <= 0 {
		return 2 * time.Hour
	}
	return duration
}
