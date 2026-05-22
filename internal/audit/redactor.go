package audit

import "regexp"

// Redaction patterns for common credentials and direct identifiers in captured audit text.
var (
	// bearerPattern redacts HTTP bearer tokens and similar Authorization header values.
	bearerPattern = regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._~+/=-]{12,}`)
	// jsonQuotedSecretPattern redacts complete quoted JSON/YAML-like secret string values, including values with spaces.
	jsonQuotedSecretPattern = regexp.MustCompile(`(?i)("(?:password|passphrase|token|api[_-]?key|secret|authorization|cookie)"\s*:\s*")[^"]*(")`)
	// assignmentSecretPattern redacts unquoted dotenv, query, and shell-style secret assignments.
	assignmentSecretPattern = regexp.MustCompile(`(?i)((?:password|passphrase|token|api[_-]?key|secret|authorization|cookie)\s*=\s*)[^&\s,}]{6,}`)
	// openAIKeyPattern redacts common OpenAI-style secret keys.
	openAIKeyPattern = regexp.MustCompile(`sk-[A-Za-z0-9_-]{16,}`)
	// jwtPattern redacts compact JWT-like tokens.
	jwtPattern = regexp.MustCompile(`[A-Za-z0-9_-]{16,}\.[A-Za-z0-9_-]{16,}\.[A-Za-z0-9_-]{16,}`)
	// emailPattern redacts email addresses before audit persistence.
	emailPattern = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
)

// Redactor removes common credentials and personal identifiers from captured audit text.
type Redactor struct {
	// enabled controls whether redaction is applied before persistence.
	enabled bool
}

// NewRedactor creates a Redactor. Redaction should remain enabled for production deployments.
func NewRedactor(enabled bool) Redactor {
	return Redactor{enabled: enabled}
}

// Redact returns text with common secrets and direct email identifiers replaced by markers.
func (r Redactor) Redact(text string) string {
	if !r.enabled || text == "" {
		return text
	}
	text = bearerPattern.ReplaceAllString(text, `${1}[REDACTED]`)
	text = jsonQuotedSecretPattern.ReplaceAllString(text, `${1}[REDACTED]${2}`)
	text = assignmentSecretPattern.ReplaceAllString(text, `${1}[REDACTED]`)
	text = openAIKeyPattern.ReplaceAllString(text, `[REDACTED_OPENAI_KEY]`)
	text = jwtPattern.ReplaceAllString(text, `[REDACTED_JWT]`)
	text = emailPattern.ReplaceAllString(text, `[REDACTED_EMAIL]`)
	return text
}
