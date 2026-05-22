package forecasting

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/fileops"
)

// EntityLinkEvaluationCase describes one labeled pair used to estimate false merges and misses.
type EntityLinkEvaluationCase struct {
	// Left is the first entity mention evaluated by the resolver.
	Left string `json:"left"`
	// Right is the second entity mention evaluated by the resolver.
	Right string `json:"right"`
	// ShouldMatch is true when the pair should resolve to the same canonical entity.
	ShouldMatch bool `json:"should_match"`
	// LanguageHint contains a compact optional language or script hint for report readability.
	LanguageHint string `json:"language_hint,omitempty"`
}

// EntityLinkEvaluationResult records one evaluated pair and the resolver decision.
type EntityLinkEvaluationResult struct {
	// Case is the labeled input pair that was evaluated.
	Case EntityLinkEvaluationCase `json:"case"`
	// Matched is true when the resolver mapped both mentions to the same canonical entity.
	Matched bool `json:"matched"`
	// LeftCanonical is the canonical label selected for the left mention when available.
	LeftCanonical string `json:"left_canonical,omitempty"`
	// RightCanonical is the canonical label selected for the right mention when available.
	RightCanonical string `json:"right_canonical,omitempty"`
	// ErrorType is empty for correct decisions, false_merge for unsafe joins, or false_split for missed matches.
	ErrorType string `json:"error_type,omitempty"`
}

// EntityLinkEvaluationReport summarizes resolver behavior on configured and built-in multilingual seed cases.
type EntityLinkEvaluationReport struct {
	// GeneratedAt is the UTC time when the report was computed.
	GeneratedAt time.Time `json:"generated_at"`
	// CaseCount is the total number of labeled pairs evaluated.
	CaseCount int `json:"case_count"`
	// PositiveCount is the number of pairs that should match.
	PositiveCount int `json:"positive_count"`
	// NegativeCount is the number of pairs that should not match.
	NegativeCount int `json:"negative_count"`
	// FalseMergeCount is the number of negative pairs incorrectly joined.
	FalseMergeCount int `json:"false_merge_count"`
	// FalseSplitCount is the number of positive pairs incorrectly separated.
	FalseSplitCount int `json:"false_split_count"`
	// FalseMergeRate is false merges divided by negative cases.
	FalseMergeRate float64 `json:"false_merge_rate"`
	// FalseSplitRate is false splits divided by positive cases.
	FalseSplitRate float64 `json:"false_split_rate"`
	// FalseMergeBudget is the configured maximum tolerated false-merge rate.
	FalseMergeBudget float64 `json:"false_merge_budget"`
	// Accepted is true when the false-merge rate stays within the configured safety budget.
	Accepted bool `json:"accepted"`
	// Results contains bounded per-case diagnostics for operator review.
	Results []EntityLinkEvaluationResult `json:"results"`
}

// EvaluateEntityLinking computes a conservative multilingual resolver report from configured aliases and built-in seed cases.
func EvaluateEntityLinking(cfg config.ForecastingConfig) EntityLinkEvaluationReport {
	cfg.Normalize()
	resolver := NewEntityResolver(cfg)
	cases := entityEvaluationCases(cfg)
	report := EntityLinkEvaluationReport{GeneratedAt: time.Now().UTC(), FalseMergeBudget: cfg.EntityLinking.FalseMergeBudget, Results: make([]EntityLinkEvaluationResult, 0, len(cases))}
	for _, tc := range cases {
		left, leftOK := resolver.Resolve(tc.Left)
		right, rightOK := resolver.Resolve(tc.Right)
		matched := leftOK && rightOK && strings.EqualFold(strings.TrimSpace(left.Canonical), strings.TrimSpace(right.Canonical)) && strings.TrimSpace(left.Canonical) != ""
		result := EntityLinkEvaluationResult{Case: tc, Matched: matched}
		if leftOK {
			result.LeftCanonical = left.Canonical
		}
		if rightOK {
			result.RightCanonical = right.Canonical
		}
		if tc.ShouldMatch {
			report.PositiveCount++
			if !matched {
				report.FalseSplitCount++
				result.ErrorType = "false_split"
			}
		} else {
			report.NegativeCount++
			if matched {
				report.FalseMergeCount++
				result.ErrorType = "false_merge"
			}
		}
		report.Results = append(report.Results, result)
	}
	report.CaseCount = len(cases)
	if report.NegativeCount > 0 {
		report.FalseMergeRate = float64(report.FalseMergeCount) / float64(report.NegativeCount)
	}
	if report.PositiveCount > 0 {
		report.FalseSplitRate = float64(report.FalseSplitCount) / float64(report.PositiveCount)
	}
	report.Accepted = report.FalseMergeRate <= report.FalseMergeBudget
	return report
}

// SaveEntityLinkEvaluationReport writes the latest entity-linking safety report when a path is configured.
func SaveEntityLinkEvaluationReport(path string, report EntityLinkEvaluationReport) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	return fileops.WriteFileAtomic(path, append(data, '\n'), 0o600)
}

// builtinMultilingualAliases returns high-precision aliases that are stable enough to use without downloading a model.
func builtinMultilingualAliases() []config.ForecastingEntityAlias {
	return []config.ForecastingEntityAlias{
		{Canonical: "Bitcoin", Aliases: []string{"BTC", "XBT", "Биткоин", "Біткоїн", "比特币", "ビットコイン", "بيتكوين"}, Tags: []string{"crypto", "multilingual_entity"}},
		{Canonical: "Ethereum", Aliases: []string{"ETH", "Ether", "Эфириум", "Ефіріум", "以太坊", "イーサリアム", "إيثريوم"}, Tags: []string{"crypto", "multilingual_entity"}},
		{Canonical: "Solana", Aliases: []string{"SOL", "Солана", "Соляна", "ソラナ"}, Tags: []string{"crypto", "multilingual_entity"}},
		{Canonical: "Kyiv, Ukraine", Aliases: []string{"Kyiv", "Kiev", "Київ", "Киев", "Київ Україна"}, Tags: []string{"ukraine", "multilingual_entity"}},
		{Canonical: "Moscow, Russia", Aliases: []string{"Moscow", "Москва", "Moskva", "Moscou", "Moskwa"}, Tags: []string{"russia", "multilingual_entity"}},
		{Canonical: "London, United Kingdom", Aliases: []string{"London", "Londres", "Londyn", "Лондон", "伦敦"}, Tags: []string{"united_kingdom", "multilingual_entity"}},
		{Canonical: "Chisinau, Moldova", Aliases: []string{"Chisinau", "Chișinău", "Кишинёв", "Кишинев", "Кишинів"}, Tags: []string{"moldova", "multilingual_entity"}},
	}
}

// entityEvaluationCases builds labeled positive and negative resolver cases from aliases and built-in multilingual seeds.
func entityEvaluationCases(cfg config.ForecastingConfig) []EntityLinkEvaluationCase {
	groups := append([]config.ForecastingEntityAlias{}, cfg.EntityAliases...)
	groups = append(groups, builtinMultilingualAliases()...)
	if doc, err := LoadEntityAliasDocument(cfg.EntityAliasesFile); err == nil {
		groups = append(groups, doc.Aliases...)
	}
	cases := make([]EntityLinkEvaluationCase, 0, len(groups)*3)
	for _, group := range groups {
		canonical := strings.TrimSpace(group.Canonical)
		aliases := uniqueEntityLabels(append([]string{canonical}, group.Aliases...))
		if canonical == "" || len(aliases) < 2 {
			continue
		}
		for index := 1; index < len(aliases) && index <= 3; index++ {
			cases = append(cases, EntityLinkEvaluationCase{Left: canonical, Right: aliases[index], ShouldMatch: true, LanguageHint: scriptHint(aliases[index])})
		}
	}
	canonicals := uniqueCanonicals(groups)
	for left := 0; left < len(canonicals); left++ {
		for right := left + 1; right < len(canonicals) && right < left+4; right++ {
			cases = append(cases, EntityLinkEvaluationCase{Left: canonicals[left], Right: canonicals[right], ShouldMatch: false})
		}
	}
	return cases
}

// uniqueEntityLabels returns non-empty labels deduplicated case-insensitively.
func uniqueEntityLabels(values []string) []string {
	seen := map[string]struct{}{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		key := strings.ToLower(value)
		if value == "" || key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, value)
	}
	return result
}

// uniqueCanonicals returns sorted unique canonical names from alias groups.
func uniqueCanonicals(groups []config.ForecastingEntityAlias) []string {
	seen := map[string]struct{}{}
	result := make([]string, 0, len(groups))
	for _, group := range groups {
		value := strings.TrimSpace(group.Canonical)
		key := strings.ToLower(value)
		if value == "" || key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

// scriptHint returns a compact description of the dominant script family in one label.
func scriptHint(value string) string {
	for _, r := range value {
		switch {
		case unicode.In(r, unicode.Cyrillic):
			return "cyrillic"
		case unicode.In(r, unicode.Han):
			return "han"
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			return "japanese"
		case unicode.In(r, unicode.Arabic):
			return "arabic"
		}
	}
	return "latin"
}
