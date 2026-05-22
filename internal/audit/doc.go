// Package audit provides the local HTTP audit proxy used by the MANAX supervisor.
//
// The package intentionally records operational and consent-bounded interaction telemetry
// without becoming a covert profiling layer. Request bodies are redacted before they are
// persisted, response body capture is opt-in, and the text analysis output is limited to
// coarse support signals such as frustration, urgency, confusion, and positive feedback.
// These signals are useful for debugging and adaptive assistance, but they must not be
// treated as medical, psychological, or personality diagnoses.
package audit
