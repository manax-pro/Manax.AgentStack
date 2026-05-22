package manaxui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"manax/agent-stack/internal/auth"
	"manax/agent-stack/internal/config"
)

func TestLayer98ProviderPnLPageAndRoutes(t *testing.T) {
	cfg := config.Default()
	cfg.Auth.Enabled = false
	cfg.Runtime.LogDir = t.TempDir()
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(cfg, manager)
	page := httptest.NewRecorder()
	if !handler.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/manax/crypto/pnl", nil)) {
		t.Fatal("provider PnL page route was not handled")
	}
	for _, want := range []string{"Provider PnL attribution", "/manax/api/crypto/provider-pnl-attribution", "/manax/api/crypto/provider-fixtures", "manax-shell-v98"} {
		if !strings.Contains(page.Body.String(), want) && !strings.Contains(serviceWorkerJS, want) {
			t.Fatalf("provider PnL UI missing %q", want)
		}
	}
	api := httptest.NewRecorder()
	if !handler.ServeHTTP(api, httptest.NewRequest(http.MethodGet, "/manax/api/crypto/provider-pnl-attribution", nil)) {
		t.Fatal("provider PnL API route was not handled")
	}
	if api.Code != http.StatusOK {
		t.Fatalf("provider PnL API returned %d: %s", api.Code, api.Body.String())
	}
}
