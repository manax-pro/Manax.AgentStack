package manaxui

import (
	"strings"
	"testing"
)

func TestLayer77KnowledgePageContainsCIGateSummaryDeepLinkControls(t *testing.T) {
	page := knowledgeTemplate
	for _, want := range []string{"github-step-summary", "override-template", "applyKnowledgeDeepLinkPrefill", "kg_drill_task", "webui_base_url", "manax-shell-v77"} {
		if !strings.Contains(page, want) && !strings.Contains(serviceWorkerJS, want) {
			t.Fatalf("Knowledge WebUI is missing Layer 77 marker %q", want)
		}
	}
}
