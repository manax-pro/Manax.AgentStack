package audit

import (
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Regular expressions used by the conservative request-text extractor.
var (
	// textKeyPattern recognizes JSON field names that typically contain user-authored natural language.
	textKeyPattern = regexp.MustCompile(`(?i)^(message|content|text|prompt|input|query|command|question|instruction)$`)
	// whitespacePattern compacts extracted text so analysis remains stable across pretty-printed JSON bodies.
	whitespacePattern = regexp.MustCompile(`\s+`)
)

// TextMetrics captures non-semantic text shape signals that can explain the analyzer output without inferring hidden traits.
type TextMetrics struct {
	// RuneCount is the number of Unicode code points analyzed after extraction and whitespace normalization.
	RuneCount int `json:"rune_count"`
	// QuestionMarks counts question-mark punctuation and is used only as weak evidence for explanation needs.
	QuestionMarks int `json:"question_marks"`
	// ExclamationMarks counts exclamation punctuation and is used only as weak evidence for urgency or emphasis.
	ExclamationMarks int `json:"exclamation_marks"`
	// UppercaseRatio is the fraction of cased Latin/Cyrillic letters that were uppercase.
	UppercaseRatio float64 `json:"uppercase_ratio"`
}

// SignalEvidence explains why one analyzer signal was emitted without storing the full raw message again.
type SignalEvidence struct {
	// Signal is the stable support, topic, intent, or preference label produced by the analyzer.
	Signal string `json:"signal"`
	// MatchedTerms contains dictionary terms that matched the redacted, lower-cased text.
	MatchedTerms []string `json:"matched_terms,omitempty"`
	// Count is the number of matched dictionary terms for this signal.
	Count int `json:"count"`
}

// TextAnalysis is a coarse, non-diagnostic summary of linguistic signals found in a user-authored message.
type TextAnalysis struct {
	// ExtractedText contains the redacted and size-limited text that was analyzed.
	ExtractedText string `json:"extracted_text,omitempty"`
	// EstimatedTone is a coarse label such as neutral, frustrated, urgent, confused, positive, or mixed.
	EstimatedTone string `json:"estimated_tone"`
	// Confidence is a bounded heuristic score in the range [0,1], not a statistical probability.
	Confidence float64 `json:"confidence"`
	// SentimentScore is a small lexical score where negative values indicate negative wording and positive values indicate positive wording.
	SentimentScore int `json:"sentiment_score"`
	// Metrics contains explainable punctuation and casing features used as weak context.
	Metrics TextMetrics `json:"metrics"`
	// SupportSignals lists assistance-relevant friction signals, not exploitable user vulnerabilities.
	SupportSignals []string `json:"support_signals,omitempty"`
	// TopicSignals lists broad domains detected in the request so the local profile can learn recurring interests.
	TopicSignals []string `json:"topic_signals,omitempty"`
	// InteractionIntents lists coarse task intents such as code_fix, deployment, research, documentation, or archive_request.
	InteractionIntents []string `json:"interaction_intents,omitempty"`
	// OperatorPreferenceSignals lists stable interaction preferences inferred only from explicit wording in requests.
	OperatorPreferenceSignals []string `json:"operator_preference_signals,omitempty"`
	// ProfessionalSkillSignals lists explicit technical or domain skills mentioned by the user.
	ProfessionalSkillSignals []string `json:"professional_skill_signals,omitempty"`
	// SocialContextSignals lists explicit collaboration or relationship-context labels mentioned in the request.
	SocialContextSignals []string `json:"social_context_signals,omitempty"`
	// PlanningSignals lists explicit plan, roadmap, deadline, or next-step labels mentioned in the request.
	PlanningSignals []string `json:"planning_signals,omitempty"`
	// Evidence explains signal emission with matched dictionary terms and lightweight text metrics.
	Evidence []SignalEvidence `json:"evidence,omitempty"`
	// Explanation is a compact human-readable summary for the logs UI and profile page.
	Explanation string `json:"explanation,omitempty"`
	// Caveat states the interpretation boundary for downstream tools and operators.
	Caveat string `json:"caveat"`
}

// Analyzer extracts user text from JSON or plain request bodies and computes conservative support signals.
type Analyzer struct {
	// enabled controls whether linguistic analysis is performed for captured request bodies.
	enabled bool
}

// NewAnalyzer creates an Analyzer. When enabled is false, Analyze returns nil without inspecting text.
func NewAnalyzer(enabled bool) Analyzer {
	return Analyzer{enabled: enabled}
}

// Analyze extracts human-authored text from body and returns coarse support, topic, intent, and explainability signals.
func (a Analyzer) Analyze(body []byte) *TextAnalysis {
	if !a.enabled || len(body) == 0 {
		return nil
	}
	text := extractLikelyText(body)
	text = strings.TrimSpace(whitespacePattern.ReplaceAllString(text, " "))
	if text == "" {
		return nil
	}
	if len([]rune(text)) > 4096 {
		text = string([]rune(text)[:4096]) + "..."
	}

	lower := strings.ToLower(text)
	metrics := computeTextMetrics(text)
	negative, _ := countMatches(lower, negativeTerms)
	positive, _ := countMatches(lower, positiveTerms)
	frustration, frustrationTerms := countMatches(lower, frustrationTerms)
	urgency, urgencyTerms := countMatches(lower, urgencyTerms)
	confusion, confusionTerms := countMatches(lower, confusionTerms)
	fatigue, fatigueTerms := countMatches(lower, fatigueTerms)

	score := positive - negative - frustration - fatigue
	signals := make([]string, 0, 4)
	evidence := make([]SignalEvidence, 0, 12)
	if frustration > 0 {
		signals = append(signals, "frustration_or_failure_friction")
		evidence = append(evidence, SignalEvidence{Signal: "frustration_or_failure_friction", MatchedTerms: frustrationTerms, Count: frustration})
	}
	if urgency > 0 || metrics.ExclamationMarks >= 3 {
		signals = append(signals, "urgency_or_time_pressure")
		evidence = append(evidence, SignalEvidence{Signal: "urgency_or_time_pressure", MatchedTerms: urgencyTerms, Count: urgency + weakMetricCount(metrics.ExclamationMarks >= 3)})
	}
	if confusion > 0 || metrics.QuestionMarks >= 2 {
		signals = append(signals, "confusion_or_need_for_explanation")
		evidence = append(evidence, SignalEvidence{Signal: "confusion_or_need_for_explanation", MatchedTerms: confusionTerms, Count: confusion + weakMetricCount(metrics.QuestionMarks >= 2)})
	}
	if fatigue > 0 {
		signals = append(signals, "fatigue_or_overload_language")
		evidence = append(evidence, SignalEvidence{Signal: "fatigue_or_overload_language", MatchedTerms: fatigueTerms, Count: fatigue})
	}

	topicSignals, topicEvidence := matchSignalMapWithEvidence(lower, topicTerms)
	intentSignals, intentEvidence := matchSignalMapWithEvidence(lower, intentTerms)
	preferenceSignals, preferenceEvidence := matchSignalMapWithEvidence(lower, preferenceTerms)
	skillSignals, skillEvidence := matchSignalMapWithEvidence(lower, professionalSkillTerms)
	socialSignals, socialEvidence := matchSignalMapWithEvidence(lower, socialContextTerms)
	planningSignals, planningEvidence := matchSignalMapWithEvidence(lower, planningTerms)
	evidence = append(evidence, topicEvidence...)
	evidence = append(evidence, intentEvidence...)
	evidence = append(evidence, preferenceEvidence...)
	evidence = append(evidence, skillEvidence...)
	evidence = append(evidence, socialEvidence...)
	evidence = append(evidence, planningEvidence...)

	tone := "neutral"
	signalStrength := frustration + urgency + confusion + fatigue + int(math.Abs(float64(score)))
	if metrics.ExclamationMarks >= 3 {
		signalStrength++
	}
	switch {
	case frustration > 0 && urgency > 0:
		tone = "urgent_frustrated"
	case frustration > 0:
		tone = "frustrated"
	case urgency > 0 || metrics.ExclamationMarks >= 3:
		tone = "urgent"
	case confusion > 0 || metrics.QuestionMarks >= 2:
		tone = "confused"
	case fatigue > 0:
		tone = "strained"
	case score > 0:
		tone = "positive"
	case score < 0:
		tone = "negative"
	}

	confidence := math.Min(0.85, 0.2+float64(signalStrength)*0.12)
	if signalStrength == 0 {
		confidence = 0.15
	}

	return &TextAnalysis{
		ExtractedText:             text,
		EstimatedTone:             tone,
		Confidence:                confidence,
		SentimentScore:            score,
		Metrics:                   metrics,
		SupportSignals:            signals,
		TopicSignals:              topicSignals,
		InteractionIntents:        intentSignals,
		OperatorPreferenceSignals: preferenceSignals,
		ProfessionalSkillSignals:  skillSignals,
		SocialContextSignals:      socialSignals,
		PlanningSignals:           planningSignals,
		Evidence:                  compactEvidence(evidence),
		Explanation:               buildAnalysisExplanation(tone, confidence, signals, topicSignals, intentSignals, preferenceSignals, skillSignals, socialSignals, planningSignals),
		Caveat:                    "Heuristic language-signal estimate only; not a psychological diagnosis and not a basis for exploitation.",
	}
}

// extractLikelyText prefers JSON string fields with natural-language names and falls back to plain text.
func extractLikelyText(body []byte) string {
	var value any
	if json.Unmarshal(body, &value) == nil {
		var parts []string
		collectTextFields(value, "", &parts)
		if len(parts) > 0 {
			return strings.Join(parts, "\n")
		}
	}
	return string(body)
}

// collectTextFields recursively extracts strings from likely text fields while avoiding binary-looking structures.
func collectTextFields(value any, key string, parts *[]string) {
	switch typed := value.(type) {
	case map[string]any:
		for childKey, childValue := range typed {
			collectTextFields(childValue, childKey, parts)
		}
	case []any:
		for _, childValue := range typed {
			collectTextFields(childValue, key, parts)
		}
	case string:
		if key == "" || textKeyPattern.MatchString(key) {
			trimmed := strings.TrimSpace(typed)
			if trimmed != "" {
				*parts = append(*parts, trimmed)
			}
		}
	}
}

// countAny returns how many terms from dictionary occur in text.
func countAny(text string, dictionary []string) int {
	count, _ := countMatches(text, dictionary)
	return count
}

// countMatches returns both the match count and the unique dictionary terms that triggered the count.
func countMatches(text string, dictionary []string) (int, []string) {
	count := 0
	matched := make([]string, 0)
	seen := make(map[string]struct{})
	for _, term := range dictionary {
		if termMatches(text, term) {
			count++
			if _, ok := seen[term]; !ok {
				seen[term] = struct{}{}
				matched = append(matched, term)
			}
		}
	}
	return count, matched
}

// termMatches applies substring matching for phrase and stem terms, but token-boundary matching for very short ASCII keywords.
func termMatches(text string, term string) bool {
	if term == "" {
		return false
	}
	if requiresTokenBoundary(term) {
		return containsToken(text, term)
	}
	return strings.Contains(text, term)
}

// requiresTokenBoundary returns true for short ASCII dictionary entries that otherwise create many false positives.
func requiresTokenBoundary(term string) bool {
	trimmed := strings.TrimSpace(term)
	if trimmed == "" || strings.ContainsAny(trimmed, " \t\n\r-_/.") {
		return false
	}
	runeCount := 0
	for _, r := range trimmed {
		runeCount++
		if !isASCIITokenRune(r) {
			return false
		}
	}
	return runeCount <= 3
}

// isASCIITokenRune reports whether r belongs to the compact ASCII token alphabet used by English technical keywords.
func isASCIITokenRune(r rune) bool {
	return r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

// containsToken searches for token as a full ASCII token inside text.
func containsToken(text string, token string) bool {
	token = strings.TrimSpace(token)
	if token == "" || len(token) > len(text) {
		return false
	}
	start := 0
	for {
		index := strings.Index(text[start:], token)
		if index < 0 {
			return false
		}
		absolute := start + index
		leftOK := absolute == 0 || !isASCIITokenByte(text[absolute-1])
		rightIndex := absolute + len(token)
		rightOK := rightIndex >= len(text) || !isASCIITokenByte(text[rightIndex])
		if leftOK && rightOK {
			return true
		}
		start = absolute + len(token)
		if start >= len(text) {
			return false
		}
	}
}

// isASCIITokenByte reports whether b can be part of an ASCII identifier-like token.
func isASCIITokenByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// matchSignalMap returns stable signal names whose dictionaries matched the supplied lower-case text.
func matchSignalMap(text string, dictionaries map[string][]string) []string {
	matches, _ := matchSignalMapWithEvidence(text, dictionaries)
	return matches
}

// matchSignalMapWithEvidence returns signal names together with the dictionary evidence that triggered them.
func matchSignalMapWithEvidence(text string, dictionaries map[string][]string) ([]string, []SignalEvidence) {
	matches := make([]string, 0)
	evidence := make([]SignalEvidence, 0)
	for signal, terms := range dictionaries {
		count, matchedTerms := countMatches(text, terms)
		if count > 0 {
			matches = append(matches, signal)
			evidence = append(evidence, SignalEvidence{Signal: signal, MatchedTerms: matchedTerms, Count: count})
		}
	}
	return matches, evidence
}

// computeTextMetrics computes lightweight punctuation and casing signals used only for explainability.
func computeTextMetrics(text string) TextMetrics {
	runes := []rune(text)
	metrics := TextMetrics{RuneCount: len(runes)}
	var cased int
	var upper int
	for _, r := range runes {
		switch r {
		case '?', '؟':
			metrics.QuestionMarks++
		case '!':
			metrics.ExclamationMarks++
		}
		lower := strings.ToLower(string(r))
		upperText := strings.ToUpper(string(r))
		if lower != upperText {
			cased++
			if string(r) == upperText {
				upper++
			}
		}
	}
	if cased > 0 {
		metrics.UppercaseRatio = float64(upper) / float64(cased)
	}
	return metrics
}

// weakMetricCount converts a boolean punctuation-derived signal into a small evidence count.
func weakMetricCount(matched bool) int {
	if matched {
		return 1
	}
	return 0
}

// compactEvidence removes empty and duplicate evidence entries so JSONL events remain readable.
func compactEvidence(input []SignalEvidence) []SignalEvidence {
	if len(input) == 0 {
		return nil
	}
	seen := make(map[string]int, len(input))
	output := make([]SignalEvidence, 0, len(input))
	for _, item := range input {
		if item.Signal == "" || item.Count <= 0 {
			continue
		}
		if index, ok := seen[item.Signal]; ok {
			output[index].Count += item.Count
			output[index].MatchedTerms = mergeStringSets(output[index].MatchedTerms, item.MatchedTerms)
			continue
		}
		seen[item.Signal] = len(output)
		item.MatchedTerms = mergeStringSets(nil, item.MatchedTerms)
		output = append(output, item)
	}
	return output
}

// mergeStringSets appends unique strings while preserving first occurrence order.
func mergeStringSets(existing []string, values []string) []string {
	seen := make(map[string]struct{}, len(existing)+len(values))
	result := make([]string, 0, len(existing)+len(values))
	for _, value := range append(existing, values...) {
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

// buildAnalysisExplanation creates a short readable description for the log UI without repeating the request body.
func buildAnalysisExplanation(tone string, confidence float64, support []string, topics []string, intents []string, preferences []string, skills []string, social []string, plans []string) string {
	parts := []string{
		"tone=" + tone,
		"confidence=" + strconvFormatFloat(confidence),
	}
	if len(support) > 0 {
		parts = append(parts, "support="+strings.Join(support, ","))
	}
	if len(topics) > 0 {
		parts = append(parts, "topics="+strings.Join(topics, ","))
	}
	if len(intents) > 0 {
		parts = append(parts, "intents="+strings.Join(intents, ","))
	}
	if len(preferences) > 0 {
		parts = append(parts, "preferences="+strings.Join(preferences, ","))
	}
	if len(skills) > 0 {
		parts = append(parts, "skills="+strings.Join(skills, ","))
	}
	if len(social) > 0 {
		parts = append(parts, "social="+strings.Join(social, ","))
	}
	if len(plans) > 0 {
		parts = append(parts, "plans="+strings.Join(plans, ","))
	}
	return strings.Join(parts, "; ")
}

// strconvFormatFloat formats confidence compactly without importing formatting into hot analyzer paths repeatedly.
func strconvFormatFloat(value float64) string {
	return strconv.FormatFloat(value, 'f', 2, 64)
}

// negativeTerms captures broad negative wording in English and Russian without inferring a trait.
var negativeTerms = []string{
	"bad", "broken", "failed", "failure", "wrong", "terrible", "awful", "useless", "risk", "problem",
	"плохо", "слом", "ошибка", "ошибк", "не работает", "провал", "ужас", "бесполез", "риск", "проблем",
}

// positiveTerms captures broad positive feedback used to avoid labeling every intense message as negative.
var positiveTerms = []string{
	"good", "great", "works", "fixed", "correct", "useful", "clear", "thanks",
	"хорош", "работает", "исправ", "верно", "полез", "понят", "спасибо",
}

// frustrationTerms identifies friction language that often benefits from direct debugging and fewer pleasantries.
var frustrationTerms = []string{
	"frustrat", "angry", "annoy", "again", "still broken", "does not work", "doesn't work", "bug", "crash",
	"злю", "раздраж", "опять", "снова", "всё так же", "не работает", "баг", "краш", "сломалось", "сломали",
}

// urgencyTerms identifies time pressure language that should affect prioritization, not user manipulation.
var urgencyTerms = []string{
	"urgent", "asap", "immediately", "right now", "critical", "production down", "deadline",
	"срочно", "немедленно", "прямо сейчас", "критично", "горит", "дедлайн",
}

// confusionTerms identifies language indicating that a clearer causal explanation may be needed.
var confusionTerms = []string{
	"confused", "unclear", "why", "how come", "do not understand", "don't understand", "what happened",
	"не понимаю", "непонят", "почему", "как так", "что произошло", "объясните",
}

// fatigueTerms identifies overload language that should trigger simpler, more structured assistance.
var fatigueTerms = []string{
	"tired", "exhausted", "overwhelmed", "burned out", "stress", "too much",
	"устал", "измотан", "перегруж", "стресс", "слишком много",
}

// topicTerms maps broad intellectual domains to lexical triggers used for aggregate interest profiling.
var topicTerms = map[string][]string{
	"politics":                {"politic", "government", "election", "policy", "war", "conflict", "missile", "crisis", "геополит", "политик", "выбор", "правитель", "войн", "конфликт", "кризис"},
	"economics":               {"econom", "market", "inflation", "trade", "finance", "fuel", "transport cost", "coingecko", "ticket price", "fare", "эконом", "рынок", "инфляц", "финанс", "топлив", "крипт"},
	"travel_and_events":       {"flight", "train", "bus", "flixbus", "ticket", "tickets", "cinema", "theatre", "theater", "museum", "exhibition", "amadeus", "ticketmaster", "opentripmap", "авиабилет", "поезд", "автобус", "кино", "театр", "музей", "выстав"},
	"artificial_intelligence": {"ai", "llm", "agent", "model", "neural", "forecasting", "искусствен", "нейросет", "агент", "модель"},
	"blockchain":              {"blockchain", "crypto", "web3", "token", "биткоин", "блокчейн", "крипт"},
	"energy":                  {"energy", "electricity", "grid", "power", "энерг", "электроэнерг", "сеть"},
	"agricultural_biotech":    {"biotech", "agriculture", "crop", "seed", "биотех", "сельск", "агро", "семен"},
	"software_engineering":    {"code", "golang", "go", "api", "deploy", "nginx", "pm2", "код", "проект", "деплой", "сервер"},
	"documentation":           {"readme", "docs", "documentation", "пример", "документ", "use case"},
	"forecasting":             {"forecast", "prediction", "probability", "confidence", "source ingestion", "provenance", "gdelt", "open-meteo", "okx", "kucoin", "bybit", "bitfinex", "bitstamp", "gate.io", "gateio", "mexc", "coinmarketcap", "binance", "coinbase", "kraken", "coinpaprika", "coinlore", "defillama", "cryptocompare", "pump", "market data", "binance futures", "bybit derivatives", "okx derivatives", "funding rate", "open interest", "order book imbalance", "liquidation", "stablecoin flow", "on-chain flow", "tvl", "defi tvl", "binance futures", "bybit derivatives", "okx derivatives", "funding rate", "open interest", "order book imbalance", "liquidation", "stablecoin flow", "on-chain flow", "tvl", "defi tvl", "crypto volatility", "aggregate trades", "trade flow", "taker flow", "kline", "klines", "candles", "usgs", "nws", "world bank", "bls", "fred", "nvd", "reliefweb", "arxiv", "calibration", "backoff", "retry-after", "cross-source", "прогноз", "вероятност", "уверенность", "источник", "калибров", "дедупликац"},
}

// intentTerms maps recurring user task forms to labels used by the interaction profile.
var intentTerms = map[string][]string{
	"code_generation":    {"write code", "implement", "реализ", "напишите код", "исправьте", "diff"},
	"deployment":         {"deploy", "deployment", "nginx", "pm2", "server", "деплой", "сервер", "ubuntu"},
	"research":           {"research", "investigate", "analyze", "исслед", "проанализ", "обзор"},
	"documentation":      {"readme", "document", "docs", "документ", "коммент", "use case"},
	"artifact_packaging": {"archive", "zip", "download", "архив", "скачать", "собрать"},
	"quality_audit":      {"quality", "stability", "risk", "качество", "стабиль", "риск", "best practices"},
	"ticket_search":      {"flight", "train", "bus", "flixbus", "ticket", "tickets", "cinema", "theatre", "theater", "museum", "exhibition", "amadeus", "ticketmaster", "opentripmap", "авиабилет", "поезд", "автобус", "кино", "театр", "музей", "выстав"},
	"forecast_tracking":  {"forecast", "prediction", "confidence", "sources", "source ingestion", "provenance", "gdelt", "open-meteo", "coingecko", "dexscreener", "geckoterminal", "fear and greed", "alternative.me", "hacker news", "hackernews", "developer activity", "github activity", "social volume", "coingecko trending", "coingecko global", "coincap", "okx", "kucoin", "bybit", "bitfinex", "bitstamp", "gate.io", "gateio", "mexc", "coinmarketcap", "binance", "coinbase", "kraken", "coinpaprika", "coinlore", "defillama", "cryptocompare", "pump", "market data", "binance futures", "bybit derivatives", "okx derivatives", "funding rate", "open interest", "order book imbalance", "liquidation", "stablecoin flow", "on-chain flow", "tvl", "defi tvl", "binance futures", "bybit derivatives", "okx derivatives", "funding rate", "open interest", "order book imbalance", "liquidation", "stablecoin flow", "on-chain flow", "tvl", "defi tvl", "crypto volatility", "aggregate trades", "trade flow", "taker flow", "kline", "klines", "candles", "usgs", "nws", "world bank", "bls", "fred", "nvd", "reliefweb", "arxiv", "calibration", "source disagreement", "прогноз", "вероятност", "источники", "дедупликац", "калибров"},
}

// preferenceTerms maps explicit instructions into safe operator preference signals without inferring hidden motives.
var preferenceTerms = map[string][]string{
	"prefers_complete_code":          {"full code", "complete code", "весь код", "полностью", "без пропуск"},
	"prefers_low_hallucination":      {"do not invent", "without inventing", "не придумы", "ложно не", "только если реально"},
	"prefers_detailed_readme":        {"detailed readme", "подробный readme", "весь функционал", "use cases"},
	"prefers_risk_assessment":        {"risk", "regression", "риск", "регресс", "поломать"},
	"prefers_direct_technical_style": {"best practices", "production", "инженер", "высок", "коммент"},
}

// professionalSkillTerms maps explicit tool and domain-skill mentions to non-sensitive skill counters.
var professionalSkillTerms = map[string][]string{
	"golang_engineering":        {"golang", " go ", "go-код", "go project"},
	"deployment_operations":     {"nginx", "pm2", "ubuntu", "deploy", "deployment", "ssh", "systemd", "деплой"},
	"ai_agent_engineering":      {"agent", "agentic", "hermes", "llm", "gemini", "openrouter", "forecasting", "source ingestion", "calibration", "cross-source", "нейросет", "агент"},
	"security_hardening":        {"auth", "api key", "token", "csrf", "rate limit", "secret", "credential", "безопас"},
	"ui_ux_product_design":      {"web ui", "pwa", "ui/ux", "progressive web", "service worker", "tickets page", "интерфейс"},
	"documentation_engineering": {"readme", "docs", "documentation", "комментар", "инструкц"},
}

// socialContextTerms captures explicit collaboration context without inferring private relationships or social graph edges.
var socialContextTerms = map[string][]string{
	"collaboration_context": {"team", "colleague", "coworker", "partner", "команд", "коллег", "партн"},
	"user_operator_context": {"user", "operator", "admin", "юзер", "пользователь", "оператор"},
	"external_audience":     {"client", "customer", "audience", "public", "клиент", "заказчик", "аудитор"},
}

// planningTerms captures explicit project-planning language that can improve task continuity without guessing hidden motives.
var planningTerms = map[string][]string{
	"roadmap_or_plan":      {"plan", "roadmap", "next layer", "следующий", "план", "roadmap"},
	"delivery_artifact":    {"archive", "zip", "download", "artifact", "архив", "скачать"},
	"risk_management":      {"risk", "regression", "rollback", "стабиль", "риск", "регресс"},
	"production_readiness": {"production", "deploy", "server", "release", "продакш", "релиз"},
	"ticket_planning":      {"flight", "train", "bus", "flixbus", "ticket", "cinema", "theatre", "museum", "exhibition", "travel", "fare", "авиабилет", "поезд", "автобус", "кино", "театр", "музей", "выстав"},
	"forecast_review":      {"forecast", "prediction", "next review", "confidence", "source ingestion", "provenance", "calibration", "source disagreement", "public source", "free tier", "quota", "dexscreener", "geckoterminal", "fear and greed", "hacker news", "developer activity", "social volume", "pump watch", "exchange data", "crypto market", "funding rate", "open interest", "order book imbalance", "liquidation", "stablecoin flow", "on-chain flow", "tvl", "прогноз", "вероятност", "пересмотр", "источник", "калибров", "квота"},
	"todo_board":           {"todo", "backlog", "staged", "in progress", "done", "канбан", "задач"},
}
