package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/fileops"
)

// ProfileObservation stores one bounded, redacted interaction observation for recent-context diagnostics.
type ProfileObservation struct {
	// Timestamp is the UTC time when the observation was persisted.
	Timestamp time.Time `json:"timestamp"`
	// RequestID correlates the observation with lower-level HTTP audit events.
	RequestID string `json:"request_id"`
	// Path is the WebUI API path that carried the user-authored text.
	Path string `json:"path"`
	// EstimatedTone is the coarse non-diagnostic tone label produced by Analyzer.
	EstimatedTone string `json:"estimated_tone"`
	// Confidence is the bounded heuristic confidence score produced by Analyzer.
	Confidence float64 `json:"confidence"`
	// SentimentScore is the small lexical sentiment score produced by Analyzer.
	SentimentScore int `json:"sentiment_score"`
	// SupportSignals contains assistance-oriented friction signals, never exploitable weakness labels.
	SupportSignals []string `json:"support_signals,omitempty"`
	// TopicSignals contains broad topic labels found in the request.
	TopicSignals []string `json:"topic_signals,omitempty"`
	// InteractionIntents contains broad task-form labels found in the request.
	InteractionIntents []string `json:"interaction_intents,omitempty"`
	// OperatorPreferenceSignals contains explicit instruction-derived preference labels.
	OperatorPreferenceSignals []string `json:"operator_preference_signals,omitempty"`
	// ProfessionalSkillSignals contains explicit technical or domain skill labels mentioned in the request.
	ProfessionalSkillSignals []string `json:"professional_skill_signals,omitempty"`
	// SocialContextSignals contains explicit collaboration-context labels without constructing a hidden social graph.
	SocialContextSignals []string `json:"social_context_signals,omitempty"`
	// PlanningSignals contains explicit project-planning and delivery-context labels.
	PlanningSignals []string `json:"planning_signals,omitempty"`
	// Explanation contains the analyzer's compact non-diagnostic rationale for this observation.
	Explanation string `json:"explanation,omitempty"`
	// TextPreview contains a short redacted snippet when captureTextPreview is enabled.
	TextPreview string `json:"text_preview,omitempty"`
}

// ProfileCurrentState summarizes the most recent high-confidence observation in a UI-friendly form.
type ProfileCurrentState struct {
	// UpdatedAt is the UTC time of the observation that produced this state.
	UpdatedAt time.Time `json:"updated_at"`
	// EstimatedTone is the latest coarse non-diagnostic tone label.
	EstimatedTone string `json:"estimated_tone"`
	// Confidence is the analyzer confidence associated with the latest state.
	Confidence float64 `json:"confidence"`
	// SentimentScore is the latest lexical sentiment score.
	SentimentScore int `json:"sentiment_score"`
	// SupportSignals contains assistance-oriented friction labels from the latest observation.
	SupportSignals []string `json:"support_signals,omitempty"`
	// TopicSignals contains broad topic labels from the latest observation.
	TopicSignals []string `json:"topic_signals,omitempty"`
	// InteractionIntents contains task-form labels from the latest observation.
	InteractionIntents []string `json:"interaction_intents,omitempty"`
	// ProfessionalSkillSignals contains explicit skill labels from the latest observation.
	ProfessionalSkillSignals []string `json:"professional_skill_signals,omitempty"`
	// SocialContextSignals contains explicit collaboration-context labels from the latest observation.
	SocialContextSignals []string `json:"social_context_signals,omitempty"`
	// PlanningSignals contains explicit planning labels from the latest observation.
	PlanningSignals []string `json:"planning_signals,omitempty"`
	// Explanation explains the current state without exposing the full message body.
	Explanation string `json:"explanation,omitempty"`
}

// InteractionProfile is the durable redacted aggregate used to understand recurring conversation needs.
type InteractionProfile struct {
	// Version identifies the profile schema so future migrations can be explicit.
	Version int `json:"version"`
	// CreatedAt is the UTC time when this profile file was first created.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the profile was last modified.
	UpdatedAt time.Time `json:"updated_at"`
	// CurrentState summarizes the latest high-confidence interaction signal for UI display.
	CurrentState ProfileCurrentState `json:"current_state"`
	// TotalObservations counts observations that passed the configured confidence threshold.
	TotalObservations int `json:"total_observations"`
	// ToneCounts aggregates estimated tones seen across observed messages.
	ToneCounts map[string]int `json:"tone_counts,omitempty"`
	// SupportSignalCounts aggregates assistance-oriented friction signals.
	SupportSignalCounts map[string]int `json:"support_signal_counts,omitempty"`
	// TopicCounts aggregates broad recurring subject-matter domains.
	TopicCounts map[string]int `json:"topic_counts,omitempty"`
	// InteractionIntentCounts aggregates broad recurring task forms.
	InteractionIntentCounts map[string]int `json:"interaction_intent_counts,omitempty"`
	// OperatorPreferenceCounts aggregates explicit request-style preferences.
	OperatorPreferenceCounts map[string]int `json:"operator_preference_counts,omitempty"`
	// ProfessionalSkillCounts aggregates explicit technical and domain skill mentions.
	ProfessionalSkillCounts map[string]int `json:"professional_skill_counts,omitempty"`
	// SocialContextCounts aggregates explicit collaboration-context mentions without inferring relationship strength.
	SocialContextCounts map[string]int `json:"social_context_counts,omitempty"`
	// PlanningSignalCounts aggregates explicit plan, roadmap, delivery, and risk-management mentions.
	PlanningSignalCounts map[string]int `json:"planning_signal_counts,omitempty"`
	// RecentObservations keeps a bounded chronological tail for operator debugging and profile explainability.
	RecentObservations []ProfileObservation `json:"recent_observations,omitempty"`
	// Caveat states the strict interpretation boundary for this file.
	Caveat string `json:"caveat"`
}

// ProfileUpdate summarizes a successful profile change for compact audit logging.
type ProfileUpdate struct {
	// TotalObservations is the profile total after the update.
	TotalObservations int `json:"total_observations"`
	// EstimatedTone is the tone label from the observation that caused this update.
	EstimatedTone string `json:"estimated_tone"`
	// SupportSignals contains assistance-oriented friction labels from the triggering observation.
	SupportSignals []string `json:"support_signals,omitempty"`
	// TopicSignals contains broad topic labels from the triggering observation.
	TopicSignals []string `json:"topic_signals,omitempty"`
	// InteractionIntents contains task-form labels from the triggering observation.
	InteractionIntents []string `json:"interaction_intents,omitempty"`
	// ProfessionalSkillSignals contains explicit skill labels from the triggering observation.
	ProfessionalSkillSignals []string `json:"professional_skill_signals,omitempty"`
	// SocialContextSignals contains explicit collaboration-context labels from the triggering observation.
	SocialContextSignals []string `json:"social_context_signals,omitempty"`
	// PlanningSignals contains explicit planning labels from the triggering observation.
	PlanningSignals []string `json:"planning_signals,omitempty"`
	// Explanation gives a compact rationale suitable for audit log tables.
	Explanation string `json:"explanation,omitempty"`
}

// ProfileStore maintains a private JSON profile derived from redacted, consent-bounded audit observations.
type ProfileStore struct {
	// cfg controls path, retention, confidence threshold, and text-preview persistence.
	cfg config.InteractionMemoryConfig
	// redactor is applied defensively before storing text previews.
	redactor Redactor
	// mu serializes read-modify-write operations on the profile JSON file.
	mu sync.Mutex
}

// NewProfileStore creates a local profile store when interaction memory is enabled.
func NewProfileStore(cfg config.InteractionMemoryConfig, redactor Redactor) (*ProfileStore, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	if cfg.ProfileFile == "" {
		return nil, errors.New("interaction memory profile path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(cfg.ProfileFile), 0o755); err != nil {
		return nil, fmt.Errorf("failed to create interaction profile directory: %w", err)
	}
	if err := fileops.EnsurePrivateFile(cfg.ProfileFile, 0o600); err != nil {
		return nil, fmt.Errorf("failed to prepare interaction profile file: %w", err)
	}
	return &ProfileStore{cfg: cfg, redactor: redactor}, nil
}

// Observe adds one analyzed WebUI request to the aggregate profile when it passes the configured threshold.
func (s *ProfileStore) Observe(requestID string, path string, analysis *TextAnalysis) (*ProfileUpdate, error) {
	if s == nil || analysis == nil || analysis.Confidence < s.cfg.MinConfidence {
		return nil, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	profile, err := s.load()
	if err != nil {
		return nil, err
	}
	observation := ProfileObservation{
		Timestamp:                 time.Now().UTC(),
		RequestID:                 requestID,
		Path:                      path,
		EstimatedTone:             analysis.EstimatedTone,
		Confidence:                analysis.Confidence,
		SentimentScore:            analysis.SentimentScore,
		SupportSignals:            cloneStrings(analysis.SupportSignals),
		TopicSignals:              cloneStrings(analysis.TopicSignals),
		InteractionIntents:        cloneStrings(analysis.InteractionIntents),
		OperatorPreferenceSignals: cloneStrings(analysis.OperatorPreferenceSignals),
		ProfessionalSkillSignals:  cloneStrings(analysis.ProfessionalSkillSignals),
		SocialContextSignals:      cloneStrings(analysis.SocialContextSignals),
		PlanningSignals:           cloneStrings(analysis.PlanningSignals),
		Explanation:               analysis.Explanation,
	}
	if s.cfg.CaptureTextPreview {
		observation.TextPreview = truncateRunes(s.redactor.Redact(analysis.ExtractedText), 512)
	}

	profile.UpdatedAt = observation.Timestamp
	profile.CurrentState = ProfileCurrentState{
		UpdatedAt:                observation.Timestamp,
		EstimatedTone:            analysis.EstimatedTone,
		Confidence:               analysis.Confidence,
		SentimentScore:           analysis.SentimentScore,
		SupportSignals:           cloneStrings(analysis.SupportSignals),
		TopicSignals:             cloneStrings(analysis.TopicSignals),
		InteractionIntents:       cloneStrings(analysis.InteractionIntents),
		ProfessionalSkillSignals: cloneStrings(analysis.ProfessionalSkillSignals),
		SocialContextSignals:     cloneStrings(analysis.SocialContextSignals),
		PlanningSignals:          cloneStrings(analysis.PlanningSignals),
		Explanation:              analysis.Explanation,
	}
	profile.TotalObservations++
	increment(profile.ToneCounts, analysis.EstimatedTone)
	incrementAll(profile.SupportSignalCounts, analysis.SupportSignals)
	incrementAll(profile.TopicCounts, analysis.TopicSignals)
	incrementAll(profile.InteractionIntentCounts, analysis.InteractionIntents)
	incrementAll(profile.OperatorPreferenceCounts, analysis.OperatorPreferenceSignals)
	incrementAll(profile.ProfessionalSkillCounts, analysis.ProfessionalSkillSignals)
	incrementAll(profile.SocialContextCounts, analysis.SocialContextSignals)
	incrementAll(profile.PlanningSignalCounts, analysis.PlanningSignals)
	profile.RecentObservations = append(profile.RecentObservations, observation)
	if overflow := len(profile.RecentObservations) - s.cfg.MaxObservations; overflow > 0 {
		profile.RecentObservations = append([]ProfileObservation(nil), profile.RecentObservations[overflow:]...)
	}

	data, err := json.MarshalIndent(profile, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := fileops.WriteFileAtomic(s.cfg.ProfileFile, append(data, '\n'), 0o600); err != nil {
		return nil, err
	}

	return &ProfileUpdate{
		TotalObservations:        profile.TotalObservations,
		EstimatedTone:            analysis.EstimatedTone,
		SupportSignals:           cloneStrings(analysis.SupportSignals),
		TopicSignals:             cloneStrings(analysis.TopicSignals),
		InteractionIntents:       cloneStrings(analysis.InteractionIntents),
		ProfessionalSkillSignals: cloneStrings(analysis.ProfessionalSkillSignals),
		SocialContextSignals:     cloneStrings(analysis.SocialContextSignals),
		PlanningSignals:          cloneStrings(analysis.PlanningSignals),
		Explanation:              analysis.Explanation,
	}, nil
}

// load reads the existing profile or returns a initialized empty profile when none exists yet.
func (s *ProfileStore) load() (InteractionProfile, error) {
	profile := newInteractionProfile()
	data, err := os.ReadFile(s.cfg.ProfileFile)
	if errors.Is(err, os.ErrNotExist) {
		return profile, nil
	}
	if err != nil {
		return InteractionProfile{}, fmt.Errorf("failed to read interaction profile: %w", err)
	}
	if len(data) == 0 {
		return profile, nil
	}
	if err := json.Unmarshal(data, &profile); err != nil {
		return InteractionProfile{}, fmt.Errorf("failed to parse interaction profile: %w", err)
	}
	profile.ensureMaps()
	if profile.Version == 0 {
		profile.Version = 1
	}
	if profile.CreatedAt.IsZero() {
		profile.CreatedAt = time.Now().UTC()
	}
	if profile.Caveat == "" {
		profile.Caveat = profileCaveat
	}
	return profile, nil
}

// newInteractionProfile creates an empty profile with initialized counters and interpretation caveat.
func newInteractionProfile() InteractionProfile {
	now := time.Now().UTC()
	profile := InteractionProfile{Version: 1, CreatedAt: now, UpdatedAt: now, Caveat: profileCaveat}
	profile.ensureMaps()
	return profile
}

// ensureMaps initializes nil counter maps after JSON loading.
func (p *InteractionProfile) ensureMaps() {
	if p.ToneCounts == nil {
		p.ToneCounts = make(map[string]int)
	}
	if p.SupportSignalCounts == nil {
		p.SupportSignalCounts = make(map[string]int)
	}
	if p.TopicCounts == nil {
		p.TopicCounts = make(map[string]int)
	}
	if p.InteractionIntentCounts == nil {
		p.InteractionIntentCounts = make(map[string]int)
	}
	if p.OperatorPreferenceCounts == nil {
		p.OperatorPreferenceCounts = make(map[string]int)
	}
	if p.ProfessionalSkillCounts == nil {
		p.ProfessionalSkillCounts = make(map[string]int)
	}
	if p.SocialContextCounts == nil {
		p.SocialContextCounts = make(map[string]int)
	}
	if p.PlanningSignalCounts == nil {
		p.PlanningSignalCounts = make(map[string]int)
	}
}

// increment adds one count for a non-empty signal.
func increment(counts map[string]int, signal string) {
	if signal != "" {
		counts[signal]++
	}
}

// incrementAll adds one count for each non-empty signal.
func incrementAll(counts map[string]int, signals []string) {
	for _, signal := range signals {
		increment(counts, signal)
	}
}

// cloneStrings copies a string slice so stored observations cannot be mutated by the caller.
func cloneStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	return append([]string(nil), values...)
}

// truncateRunes trims text to a maximum number of Unicode code points without splitting runes.
func truncateRunes(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "..."
}

// profileCaveat is persisted with every profile so exported files carry their own interpretation boundary.
const profileCaveat = "Local heuristic interaction profile for consent-bounded assistance only; not a psychological diagnosis, not a weakness dossier, and not a basis for manipulation."
