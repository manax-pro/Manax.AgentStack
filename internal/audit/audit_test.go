package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/config"
)

// TestRedactorMasksCommonSecrets verifies that audit body capture does not persist obvious credentials verbatim.
func TestRedactorMasksCommonSecrets(t *testing.T) {
	redactor := NewRedactor(true)
	text := redactor.Redact(`{"password":"correct horse battery staple","email":"user@example.com","authorization":"Bearer abcdefghijklmnop"}`)
	if strings.Contains(text, "correct horse") || strings.Contains(text, "user@example.com") || strings.Contains(text, "abcdefghijklmnop") {
		t.Fatalf("redactor leaked sensitive text: %s", text)
	}
}

// TestAnalyzerProducesSupportSignals verifies that linguistic analysis reports assistance signals, not exploitable weaknesses.
func TestAnalyzerProducesSupportSignals(t *testing.T) {
	analysis := NewAnalyzer(true).Analyze([]byte(`{"message":"Срочно объясните почему опять не работает deployment"}`))
	if analysis == nil {
		t.Fatal("expected an analysis result")
	}
	if analysis.EstimatedTone != "urgent_frustrated" {
		t.Fatalf("unexpected tone: %s", analysis.EstimatedTone)
	}
	if strings.Contains(strings.Join(analysis.SupportSignals, ","), "weakness") {
		t.Fatalf("support signals must not encode exploitable weaknesses: %#v", analysis.SupportSignals)
	}
}

// TestAnalyzerExtractsTopicIntentAndPreferenceSignals verifies that profile inputs reflect explicit user wording.
func TestAnalyzerExtractsTopicIntentAndPreferenceSignals(t *testing.T) {
	analysis := NewAnalyzer(true).Analyze([]byte(`{"message":"Проанализируйте Go deployment, nginx, README, risks, and give me a full ZIP archive without inventing facts."}`))
	if analysis == nil {
		t.Fatal("expected an analysis result")
	}
	joined := strings.Join(append(append(analysis.TopicSignals, analysis.InteractionIntents...), analysis.OperatorPreferenceSignals...), ",")
	for _, expected := range []string{"software_engineering", "documentation", "deployment", "artifact_packaging", "prefers_low_hallucination", "prefers_risk_assessment"} {
		if !strings.Contains(joined, expected) {
			t.Fatalf("expected %s in analysis signals: %#v", expected, analysis)
		}
	}
}

// TestAnalyzerUsesTokenBoundariesForShortTechnicalTerms verifies that short terms such as ai and go do not match inside unrelated words.
func TestAnalyzerUsesTokenBoundariesForShortTechnicalTerms(t *testing.T) {
	analysis := NewAnalyzer(true).Analyze([]byte(`{"message":"Google said this is a plain archive note."}`))
	if analysis == nil {
		t.Fatal("expected an analysis result")
	}
	joined := strings.Join(append(analysis.TopicSignals, analysis.ProfessionalSkillSignals...), ",")
	if strings.Contains(joined, "artificial_intelligence") || strings.Contains(joined, "software_engineering") || strings.Contains(joined, "golang_engineering") {
		t.Fatalf("short token false positive detected: %#v", analysis)
	}

	technical := NewAnalyzer(true).Analyze([]byte(`{"message":"Use AI and Go for deployment."}`))
	if technical == nil {
		t.Fatal("expected a technical analysis result")
	}
	technicalJoined := strings.Join(append(technical.TopicSignals, technical.ProfessionalSkillSignals...), ",")
	for _, expected := range []string{"artificial_intelligence", "software_engineering", "golang_engineering"} {
		if !strings.Contains(technicalJoined, expected) {
			t.Fatalf("expected %s in boundary-aware analysis: %#v", expected, technical)
		}
	}
}

// TestRedactorMasksQuotedSecretValuesWithSpaces verifies that JSON secret values are redacted as complete strings.
func TestRedactorMasksQuotedSecretValuesWithSpaces(t *testing.T) {
	redacted := NewRedactor(true).Redact(`{"password":"correct horse battery staple","token":"abcd efgh ijkl mnop"}`)
	if strings.Contains(redacted, "correct horse") || strings.Contains(redacted, "battery staple") || strings.Contains(redacted, "abcd efgh") {
		t.Fatalf("quoted secret value leaked: %s", redacted)
	}
}

// TestLoggerWritesPrivateJSONL verifies that audit events are appended as private JSON lines.
func TestLoggerWritesPrivateJSONL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit-events.jsonl")
	logger, err := NewLogger(path, false, NewRedactor(true))
	if err != nil {
		t.Fatalf("NewLogger failed: %v", err)
	}
	if err := logger.Emit(Event{Type: "unit_test", Body: `{"token":"abcdefghijklmnop"}`}); err != nil {
		t.Fatalf("Emit failed: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat failed: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("expected private audit log mode 0600, got %o", mode)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	if strings.Contains(string(data), "abcdefghijklmnop") {
		t.Fatalf("audit log leaked token: %s", string(data))
	}
}

// TestProxyForwardsFullBodyAndAuditsRedactedText verifies that audited forwarding does not truncate the upstream request body.
func TestProxyForwardsFullBodyAndAuditsRedactedText(t *testing.T) {
	upstreamBody := make(chan string, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		if request.Method == http.MethodPost {
			upstreamBody <- string(body)
		}
		writer.WriteHeader(http.StatusOK)
		_, _ = writer.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	upstreamURL := strings.TrimPrefix(upstream.URL, "http://")
	host, portText, err := net.SplitHostPort(upstreamURL)
	if err != nil {
		t.Fatalf("SplitHostPort failed: %v", err)
	}
	port := mustAtoi(t, portText)
	listen := freeLocalAddress(t)
	listenHost, listenPortText, err := net.SplitHostPort(listen)
	if err != nil {
		t.Fatalf("SplitHostPort listen failed: %v", err)
	}
	listenPort := mustAtoi(t, listenPortText)

	dir, err := os.MkdirTemp("", "manax-audit-proxy-*")
	if err != nil {
		t.Fatalf("MkdirTemp failed: %v", err)
	}
	defer removeAllRetry(t, dir)

	cfg := config.Default()
	cfg.WebUI.Host = listenHost
	cfg.WebUI.Port = listenPort
	cfg.Audit.Enabled = true
	cfg.Audit.UpstreamHost = host
	cfg.Audit.UpstreamPort = port
	cfg.Audit.LogToConsole = false
	cfg.Audit.LogFile = filepath.Join(dir, "audit.jsonl")
	cfg.Audit.CaptureRequestBodies = true
	cfg.Audit.RedactSecrets = true
	cfg.Audit.AnalysisEnabled = true
	cfg.Audit.MaxBodyBytes = 4096
	cfg.InteractionMemory.ProfileFile = filepath.Join(dir, "interaction-profile.json")
	cfg.InteractionMemory.MinConfidence = 0.1
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("unit-test-api-key-123456")}

	logger, err := NewLogger(cfg.Audit.LogFile, false, NewRedactor(true))
	if err != nil {
		t.Fatalf("NewLogger failed: %v", err)
	}
	proxy, err := NewProxy(cfg, logger)
	if err != nil {
		t.Fatalf("NewProxy failed: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errc := make(chan error, 1)
	go func() { errc <- proxy.Serve(ctx) }()
	waitForHTTP(t, "http://"+listen+"/health")

	payload := `{"message":"urgent bug with password=supersecretvalue123"}`
	req, err := http.NewRequest(http.MethodPost, "http://"+listen+"/api/chat/start", bytes.NewBufferString(payload))
	if err != nil {
		t.Fatalf("new request failed: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Api-Key", "unit-test-api-key-123456")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post failed: %v", err)
	}
	_ = resp.Body.Close()
	if got := <-upstreamBody; got != payload {
		t.Fatalf("upstream body was changed: %q", got)
	}

	cancel()
	select {
	case err := <-errc:
		if err != nil {
			t.Fatalf("proxy exited with error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("proxy did not stop")
	}

	data, err := os.ReadFile(cfg.Audit.LogFile)
	if err != nil {
		t.Fatalf("read audit log failed: %v", err)
	}
	if strings.Contains(string(data), "supersecretvalue123") {
		t.Fatalf("audit log leaked secret: %s", string(data))
	}
	if !strings.Contains(string(data), "http_request") || !strings.Contains(string(data), "urgency_or_time_pressure") {
		t.Fatalf("audit log did not include expected request analysis: %s", string(data))
	}
}

// TestProfileStoreAggregatesRedactedSignals verifies that the local interaction profile learns safe aggregate signals.
func TestProfileStoreAggregatesRedactedSignals(t *testing.T) {
	path := filepath.Join(t.TempDir(), "interaction-profile.json")
	store, err := NewProfileStore(config.InteractionMemoryConfig{
		Enabled:            true,
		ProfileFile:        path,
		CaptureTextPreview: true,
		MaxObservations:    2,
		MinConfidence:      0.1,
		LogProfileUpdates:  true,
	}, NewRedactor(true))
	if err != nil {
		t.Fatalf("NewProfileStore failed: %v", err)
	}
	analysis := NewAnalyzer(true).Analyze([]byte(`{"message":"Срочно исправьте deployment bug and do not invent facts, password=supersecretvalue123"}`))
	update, err := store.Observe("req-1", "/api/chat/start", analysis)
	if err != nil {
		t.Fatalf("Observe failed: %v", err)
	}
	if update == nil || update.TotalObservations != 1 {
		t.Fatalf("unexpected update: %#v", update)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read profile failed: %v", err)
	}
	text := string(data)
	if strings.Contains(text, "supersecretvalue123") || strings.Contains(text, "exploitable_weakness") {
		t.Fatalf("profile persisted unsafe content: %s", text)
	}
	if !strings.Contains(text, "prefers_low_hallucination") || !strings.Contains(text, "deployment") {
		t.Fatalf("profile did not aggregate expected signals: %s", text)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat profile failed: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("expected profile file mode 0600, got %o", mode)
	}
}

// removeAllRetry removes a test directory while tolerating short-lived file creation races from HTTP shutdown on slow filesystems.
func removeAllRetry(t *testing.T, path string) {
	t.Helper()
	var err error
	for attempt := 0; attempt < 10; attempt++ {
		err = os.RemoveAll(path)
		if err == nil {
			return
		}
		time.Sleep(time.Duration(attempt+1) * 20 * time.Millisecond)
	}
	t.Fatalf("RemoveAll failed for %s: %v", path, err)
}

// mustAtoi parses an integer test fixture and fails the test on invalid input.
func mustAtoi(t *testing.T, value string) int {
	t.Helper()
	var parsed int
	if _, err := fmt.Sscanf(value, "%d", &parsed); err != nil {
		t.Fatalf("parse int failed: %v", err)
	}
	return parsed
}

// freeLocalAddress returns a currently free loopback address for proxy tests.
func freeLocalAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("close listener failed: %v", err)
	}
	return addr
}

// waitForHTTP waits until the proxy listener accepts connections; the upstream may still return any status.
func waitForHTTP(t *testing.T, target string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get(target)
		if err == nil {
			_ = resp.Body.Close()
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("HTTP endpoint did not become reachable: %s", target)
}

// TestEventJSONShape verifies the audit record structure remains JSONL-friendly for downstream ingestion.
func TestEventJSONShape(t *testing.T) {
	data, err := json.Marshal(Event{Type: "unit", Analysis: &TextAnalysis{EstimatedTone: "neutral", Caveat: "test"}})
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	if !strings.Contains(string(data), "estimated_tone") {
		t.Fatalf("unexpected event JSON: %s", data)
	}
}

// TestProxyRejectsUnauthenticatedAPI verifies programmatic WebUI API calls require the configured Manax API-key header.
func TestProxyRejectsUnauthenticatedAPI(t *testing.T) {
	cfg := config.Default()
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("unit-test-api-key-material-abcdef")}
	cfg.Audit.LogFile = filepath.Join(t.TempDir(), "audit.jsonl")
	logger, err := NewLogger(cfg.Audit.LogFile, false, NewRedactor(true))
	if err != nil {
		t.Fatalf("NewLogger failed: %v", err)
	}
	proxy, err := NewProxy(cfg, logger)
	if err != nil {
		t.Fatalf("NewProxy failed: %v", err)
	}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/session/new", nil)
	proxy.handler(nil).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated API request, got %d", recorder.Code)
	}
}

// TestInjectPWAAddsManifestAndRegistrationScript verifies upstream HTML receives installable-app metadata without forking Hermes WebUI.
func TestInjectPWAAddsManifestAndRegistrationScript(t *testing.T) {
	injected := string(injectPWA([]byte("<html><head><title>x</title></head><body><main>Hermes</main></body></html>")))
	if !strings.Contains(injected, "manifest.webmanifest") || !strings.Contains(injected, "/manax/app.js") {
		t.Fatalf("PWA resources were not injected: %s", injected)
	}
}

// TestLoggerEnrichesEventsForExplainableLogUI verifies emitted events carry derived fields used by the Web UI log table.
func TestLoggerEnrichesEventsForExplainableLogUI(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit-events.jsonl")
	logger, err := NewLogger(path, false, NewRedactor(true))
	if err != nil {
		t.Fatalf("NewLogger failed: %v", err)
	}
	if err := logger.Emit(Event{Type: "http_response", Method: http.MethodGet, Path: "/api/chat/stream", Status: 503}); err != nil {
		t.Fatalf("Emit failed: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read log failed: %v", err)
	}
	var event Event
	if err := json.Unmarshal(bytes.TrimSpace(data), &event); err != nil {
		t.Fatalf("unmarshal event failed: %v", err)
	}
	if event.Severity != "error" || event.Category != "http" || event.Actor != "hermes_webui_proxy" {
		t.Fatalf("unexpected enrichment: %#v", event)
	}
	if event.Summary == "" || len(event.Tags) == 0 {
		t.Fatalf("expected summary and tags, got %#v", event)
	}
}

// TestAnalyzerIncludesExplainabilityEvidence verifies logs can explain emitted tone and support labels.
func TestAnalyzerIncludesExplainabilityEvidence(t *testing.T) {
	analysis := NewAnalyzer(true).Analyze([]byte(`{"message":"Срочно почему опять не работает deployment??"}`))
	if analysis == nil {
		t.Fatal("expected analysis")
	}
	if analysis.Explanation == "" || len(analysis.Evidence) == 0 || analysis.Metrics.QuestionMarks == 0 {
		t.Fatalf("expected explainability fields, got %#v", analysis)
	}
}

// TestProfileCurrentStateTracksLatestObservation verifies the profile exposes a current non-diagnostic state summary.
func TestProfileCurrentStateTracksLatestObservation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profile.json")
	store, err := NewProfileStore(config.InteractionMemoryConfig{Enabled: true, ProfileFile: path, MaxObservations: 4, MinConfidence: 0.1}, NewRedactor(true))
	if err != nil {
		t.Fatalf("NewProfileStore failed: %v", err)
	}
	analysis := NewAnalyzer(true).Analyze([]byte(`{"message":"urgent deployment bug!!!"}`))
	if _, err := store.Observe("req-state", "/api/chat/start", analysis); err != nil {
		t.Fatalf("Observe failed: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read profile failed: %v", err)
	}
	var profile InteractionProfile
	if err := json.Unmarshal(data, &profile); err != nil {
		t.Fatalf("unmarshal profile failed: %v", err)
	}
	if profile.CurrentState.EstimatedTone == "" || profile.CurrentState.Explanation == "" {
		t.Fatalf("expected current state explanation, got %#v", profile.CurrentState)
	}
}

// TestProxyLogsAuthenticationSuccess verifies browser sign-in outcomes become explicit audit events.
func TestProxyLogsAuthenticationSuccess(t *testing.T) {
	cfg := config.Default()
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("unit-test-api-key-material-abcdef")}
	cfg.Audit.LogFile = filepath.Join(t.TempDir(), "audit.jsonl")
	cfg.Audit.LogToConsole = false
	logger, err := NewLogger(cfg.Audit.LogFile, false, NewRedactor(true))
	if err != nil {
		t.Fatalf("NewLogger failed: %v", err)
	}
	proxy, err := NewProxy(cfg, logger)
	if err != nil {
		t.Fatalf("NewProxy failed: %v", err)
	}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, cfg.Auth.LoginPath, strings.NewReader("username=manax&password=unit-test-api-key-material-abcdef"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	proxy.handler(nil).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("expected successful sign-in redirect, got %d", recorder.Code)
	}
	data, err := os.ReadFile(cfg.Audit.LogFile)
	if err != nil {
		t.Fatalf("read log failed: %v", err)
	}
	if !strings.Contains(string(data), "auth_success") {
		t.Fatalf("expected auth_success event, got %s", string(data))
	}
}

// TestLoggerRotatesPrivateJSONL verifies that the audit logger bounds the active JSONL file
// while preserving private permissions on the next active stream.
func TestLoggerRotatesPrivateJSONL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	logger, err := NewLoggerWithRotation(path, false, NewRedactor(true), RotationConfig{MaxBytes: 220, MaxBackups: 2})
	if err != nil {
		t.Fatalf("NewLoggerWithRotation failed: %v", err)
	}
	for i := 0; i < 8; i++ {
		if err := logger.Emit(Event{Type: "http_response", Status: 200, Detail: strings.Repeat("x", 80)}); err != nil {
			t.Fatalf("Emit failed: %v", err)
		}
	}
	if _, err := os.Stat(path + ".1"); err != nil {
		t.Fatalf("expected first rotated backup: %v", err)
	}
	if _, err := os.Stat(path + ".3"); !os.IsNotExist(err) {
		t.Fatalf("expected backups to be capped at two, stat err=%v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("expected active log file: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("expected active log mode 0600, got %o", mode)
	}
}

// TestLoggerRotationCanDiscardBackups verifies that MaxBackups=0 removes the old stream
// instead of leaving stale sensitive audit files on disk.
func TestLoggerRotationCanDiscardBackups(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	logger, err := NewLoggerWithRotation(path, false, NewRedactor(true), RotationConfig{MaxBytes: 160, MaxBackups: 0})
	if err != nil {
		t.Fatalf("NewLoggerWithRotation failed: %v", err)
	}
	for i := 0; i < 4; i++ {
		if err := logger.Emit(Event{Type: "http_response", Status: 200, Detail: strings.Repeat("y", 90)}); err != nil {
			t.Fatalf("Emit failed: %v", err)
		}
	}
	if _, err := os.Stat(path + ".1"); !os.IsNotExist(err) {
		t.Fatalf("expected no rotated backup when MaxBackups is zero, stat err=%v", err)
	}
}
