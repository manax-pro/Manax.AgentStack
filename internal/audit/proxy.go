package audit

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"manax/agent-stack/internal/assistant"
	"manax/agent-stack/internal/auth"
	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/forecasting"
	"manax/agent-stack/internal/knowledgegraph"
	"manax/agent-stack/internal/llmgateway"
	"manax/agent-stack/internal/manaxui"
	"manax/agent-stack/internal/people"
)

// Proxy forwards browser traffic to Hermes WebUI while emitting redacted JSONL audit events.
type Proxy struct {
	// cfg contains proxy bind addresses, capture limits, and privacy controls.
	cfg config.StackConfig
	// logger receives structured audit events.
	logger *Logger
	// analyzer computes coarse linguistic support signals for captured user-authored request bodies.
	analyzer Analyzer
	// redactor removes common secrets from captured text.
	redactor Redactor
	// profileStore maintains a local aggregate of consent-bounded conversation and support signals.
	profileStore *ProfileStore
	// authManager enforces Manax-owned sign-in sessions and API-key headers before upstream WebUI access.
	authManager *auth.Manager
	// uiHandler serves Manax-owned sign-in, logs, profile, and PWA resources.
	uiHandler manaxui.Handler
	// llmGateway forwards local OpenAI-compatible provider traffic while keeping provider keys server-side.
	llmGateway *llmgateway.Gateway
	// assistantStore is shared by the Manax UI and live forecasting so both update one serialized workspace.
	assistantStore *assistant.Store
	// assistantStoreError records initialization failure details for status and startup diagnostics.
	assistantStoreError string
	// forecastingIngestor collects public-source live signals and writes assistant forecast records.
	forecastingIngestor *forecasting.Ingestor
	// peopleStore maintains structured contacts, relationships, dates, and preference memory.
	peopleStore *people.Store
	// peopleStoreError records initialization failure details for startup diagnostics.
	peopleStoreError string
	// graphStore maintains the local knowledge-graph projection.
	graphStore *knowledgegraph.Store
	// graphStoreError records initialization failure details for startup diagnostics.
	graphStoreError string
	// requestCounter provides short monotonic request identifiers within one supervisor process.
	requestCounter atomic.Uint64
}

// NewProxy creates a configured audit/auth proxy for one supervisor process.
func NewProxy(cfg config.StackConfig, logger *Logger) (*Proxy, error) {
	redactor := NewRedactor(cfg.Audit.RedactSecrets)
	authManager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize authentication manager: %w", err)
	}
	profileStore, err := NewProfileStore(cfg.InteractionMemory, redactor)
	if err != nil && logger != nil {
		_ = logger.Emit(Event{Type: "profile_store_error", Error: err.Error()})
	}
	proxy := Proxy{
		cfg:          cfg,
		logger:       logger,
		analyzer:     NewAnalyzer(cfg.Audit.AnalysisEnabled),
		redactor:     redactor,
		profileStore: profileStore,
		authManager:  authManager,
	}
	if cfg.Assistant.Enabled {
		store, err := assistant.NewStore(cfg.Assistant.WorkspaceFile, cfg.Assistant.MaxItems)
		if err == nil {
			proxy.assistantStore = store
		} else {
			proxy.assistantStoreError = err.Error()
			if logger != nil {
				_ = logger.Emit(Event{Type: "assistant_store_error", Error: err.Error()})
			}
		}
	}
	if cfg.Forecasting.Enabled && proxy.assistantStore != nil {
		proxy.forecastingIngestor = forecasting.NewIngestor(cfg.Forecasting, proxy.assistantStore, nil, forecasting.SourceEndpoints{})
	}
	if cfg.PersonalMemory.Enabled {
		store, err := people.NewStore(cfg.PersonalMemory.WorkspaceFile, cfg.PersonalMemory.MaxRecords)
		if err == nil {
			proxy.peopleStore = store
		} else {
			proxy.peopleStoreError = err.Error()
			if logger != nil {
				_ = logger.Emit(Event{Type: "people_store_error", Error: err.Error()})
			}
		}
	}
	if cfg.KnowledgeGraph.Enabled {
		store, err := knowledgegraph.NewStore(cfg.KnowledgeGraph.GraphFile, cfg.KnowledgeGraph.MaxNodes, cfg.KnowledgeGraph.MaxEdges)
		if err == nil {
			proxy.graphStore = store
		} else {
			proxy.graphStoreError = err.Error()
			if logger != nil {
				_ = logger.Emit(Event{Type: "knowledge_graph_store_error", Error: err.Error()})
			}
		}
	}
	proxy.uiHandler = manaxui.NewHandlerWithStores(cfg, authManager, proxy.assistantStore, proxy.assistantStoreError, proxy.forecastingIngestor, nil, "", proxy.peopleStore, proxy.peopleStoreError, proxy.graphStore, proxy.graphStoreError, &proxy)
	gateway, err := llmgateway.New(cfg, &proxy)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize LLM gateway: %w", err)
	}
	proxy.llmGateway = gateway
	return &proxy, nil
}

// EmitManaxUIEvent records one Manax-owned control-plane operation initiated through the PWA shell.
func (p *Proxy) EmitManaxUIEvent(request *http.Request, eventType string, status int, detail string) {
	if request == nil {
		p.emit(Event{Type: eventType, Status: status, Detail: detail, RouteGroup: "manax_control"})
		return
	}
	authResult := p.authManager.AuthenticateRequest(request)
	p.emit(Event{
		Type:       eventType,
		RequestID:  request.Header.Get("X-Manax-Audit-Request-Id"),
		Method:     request.Method,
		Path:       request.URL.Path,
		Query:      request.URL.RawQuery,
		RemoteAddr: request.RemoteAddr,
		ClientIP:   clientIP(request),
		Principal:  authResult.Principal,
		AuthMethod: authResult.Method,
		RouteGroup: routeGroup(request.URL.Path),
		Status:     status,
		Detail:     detail,
	})
}

// EmitLLMEvent adapts local LLM gateway diagnostics into the audit event stream.
func (p *Proxy) EmitLLMEvent(event llmgateway.Event) {
	p.emit(Event{
		Type:           event.Type,
		RequestID:      event.RequestID,
		Method:         event.Method,
		Path:           event.Path,
		RouteGroup:     "llm_gateway",
		Status:         event.Status,
		DurationMillis: event.DurationMillis,
		Detail:         llmEventDetail(event),
		BytesOut:       event.BytesOut,
		Error:          event.Error,
	})
}

// llmEventDetail formats non-secret LLM gateway routing metadata for the audit log.
func llmEventDetail(event llmgateway.Event) string {
	parts := []string{
		fmt.Sprintf("provider=%s", event.Provider),
		fmt.Sprintf("model=%s", event.Model),
		fmt.Sprintf("key_index=%d", event.KeyIndex),
	}
	if event.Attempt > 0 || event.MaxAttempts > 0 {
		parts = append(parts, fmt.Sprintf("attempt=%d/%d", event.Attempt, event.MaxAttempts))
	}
	if event.Retryable {
		parts = append(parts, "retryable=true")
	}
	if event.RetryAfterMillis > 0 {
		parts = append(parts, fmt.Sprintf("retry_after_ms=%d", event.RetryAfterMillis))
	}
	if event.Upstream != "" {
		parts = append(parts, fmt.Sprintf("upstream=%s", event.Upstream))
	}
	if event.BytesOut > 0 {
		parts = append(parts, fmt.Sprintf("bytes_out=%d", event.BytesOut))
	}
	return strings.Join(parts, " ")
}

// startForecasting starts autonomous live source ingestion and logs every completion report.
func (p *Proxy) startForecasting(ctx context.Context) {
	if p.forecastingIngestor == nil {
		return
	}
	p.forecastingIngestor.Start(ctx, func(report forecasting.RunReport, err error) {
		detail := fmt.Sprintf("observations=%d new=%d updated=%d forecasts=%d errors=%d", report.ObservationCount, report.NewObservationCount, report.UpdatedObservationCount, report.ForecastUpsertCount, report.ErrorCount)
		if err != nil {
			p.emit(Event{Type: "forecasting_run_error", Detail: detail, Error: err.Error()})
			return
		}
		p.emit(Event{Type: "forecasting_run", Detail: detail})
	})
}

// Serve starts the audit proxy and blocks until the HTTP server exits or context cancellation completes.
func (p *Proxy) Serve(ctx context.Context) error {
	listenAddr := net.JoinHostPort(p.cfg.WebUI.Host, strconv.Itoa(p.cfg.WebUI.Port))
	upstream := &url.URL{Scheme: "http", Host: net.JoinHostPort(p.cfg.Audit.UpstreamHost, strconv.Itoa(p.cfg.Audit.UpstreamPort))}
	reverseProxy := httputil.NewSingleHostReverseProxy(upstream)
	originalDirector := reverseProxy.Director
	reverseProxy.Director = func(req *http.Request) {
		originalDirector(req)
		req.Host = upstream.Host
		req.URL.Scheme = upstream.Scheme
		req.URL.Host = upstream.Host
	}
	reverseProxy.ErrorHandler = func(writer http.ResponseWriter, request *http.Request, err error) {
		requestID := request.Header.Get("X-Manax-Audit-Request-Id")
		p.emit(Event{Type: "proxy_error", RequestID: requestID, Method: request.Method, Path: request.URL.Path, ClientIP: clientIP(request), RouteGroup: routeGroup(request.URL.Path), Error: err.Error()})
		http.Error(writer, "upstream Hermes WebUI is unavailable", http.StatusBadGateway)
	}
	reverseProxy.ModifyResponse = p.modifyHTMLResponse

	server := &http.Server{
		Addr:              listenAddr,
		Handler:           p.handler(reverseProxy),
		ReadHeaderTimeout: 15 * time.Second,
	}

	errc := make(chan error, 1)
	go func() {
		p.emit(Event{Type: "audit_proxy_start", Detail: fmt.Sprintf("%s -> %s", listenAddr, upstream.String())})
		err := server.ListenAndServe()
		if err != nil && err != http.ErrServerClosed {
			errc <- err
			return
		}
		errc <- nil
	}()

	p.startForecasting(ctx)

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		shutdownErr := server.Shutdown(shutdownCtx)
		select {
		case serveErr := <-errc:
			if shutdownErr != nil {
				return shutdownErr
			}
			return serveErr
		case <-time.After(2 * time.Second):
			return shutdownErr
		}
	case err := <-errc:
		return err
	}
}

// handler wraps the reverse proxy with authentication, request-body capture, redaction, and completion logging.
func (p *Proxy) handler(reverseProxy *httputil.ReverseProxy) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		start := time.Now()
		requestID := p.nextRequestID()
		request.Header.Set("X-Manax-Audit-Request-Id", requestID)

		if p.llmGateway != nil && strings.HasPrefix(request.URL.Path, p.cfg.ModelProvider.LocalGatewayPathPrefix) {
			p.llmGateway.ServeHTTP(writer, request, requestID)
			return
		}

		uiCapture := &responseCapture{ResponseWriter: writer, status: http.StatusOK}
		if p.uiHandler.ServeHTTP(uiCapture, request) {
			p.emitUIAuthEvents(requestID, request, uiCapture.status)
			p.emit(Event{
				Type:           "manax_ui_response",
				RequestID:      requestID,
				Method:         request.Method,
				Path:           request.URL.Path,
				Query:          request.URL.RawQuery,
				RemoteAddr:     request.RemoteAddr,
				ClientIP:       clientIP(request),
				RouteGroup:     routeGroup(request.URL.Path),
				Status:         uiCapture.status,
				DurationMillis: time.Since(start).Milliseconds(),
				BytesOut:       uiCapture.bytes,
			})
			return
		}

		authResult := auth.Result{Authenticated: true, Principal: "anonymous", Method: "public"}
		if !p.isPublicUpstreamPath(request.URL.Path) {
			rateKey := proxyAuthAttemptKey(request)
			if decision := p.authManager.RateLimit(rateKey, start); decision.Limited {
				p.rejectRateLimited(writer, request, requestID, decision.RetryAfter)
				return
			}
			authResult = p.authManager.AuthenticateRequest(request)
			if !authResult.Authenticated {
				p.authManager.RecordFailure(rateKey, start)
				p.rejectUnauthenticated(writer, request, requestID)
				return
			}
			if !p.authManager.UnsafeCookieRequestAllowed(request, authResult) {
				p.rejectCrossSiteUnsafeMethod(writer, request, requestID, authResult)
				return
			}
			p.authManager.RecordSuccess(rateKey)
			if p.cfg.Auth.StripAPIKeyHeader {
				p.authManager.StripSensitiveHeaders(request.Header)
			}
		}

		bodySnippet, capturedBytes, truncated := p.captureRequestBody(request)
		analysis := p.analyzer.Analyze([]byte(bodySnippet))
		p.observeProfile(requestID, request.URL.Path, analysis)
		p.observePeople(requestID, request.URL.Path, bodySnippet)
		p.emit(Event{
			Type:       "http_request",
			RequestID:  requestID,
			Method:     request.Method,
			Path:       request.URL.Path,
			Query:      request.URL.RawQuery,
			RemoteAddr: request.RemoteAddr,
			ClientIP:   clientIP(request),
			Principal:  authResult.Principal,
			AuthMethod: authResult.Method,
			RouteGroup: routeGroup(request.URL.Path),
			BytesIn:    capturedBytes,
			Truncated:  truncated,
			Body:       bodySnippet,
			Analysis:   analysis,
		})

		capture := &responseCapture{ResponseWriter: writer, status: http.StatusOK}
		reverseProxy.ServeHTTP(capture, request)
		p.emit(Event{
			Type:           "http_response",
			RequestID:      requestID,
			Method:         request.Method,
			Path:           request.URL.Path,
			RemoteAddr:     request.RemoteAddr,
			ClientIP:       clientIP(request),
			Principal:      authResult.Principal,
			AuthMethod:     authResult.Method,
			RouteGroup:     routeGroup(request.URL.Path),
			Status:         capture.status,
			DurationMillis: time.Since(start).Milliseconds(),
			BytesOut:       capture.bytes,
		})
	})
}

// emitUIAuthEvents records browser sign-in and sign-out outcomes derived from Manax-owned route responses.
func (p *Proxy) emitUIAuthEvents(requestID string, request *http.Request, status int) {
	if request.URL.Path == p.cfg.Auth.LoginPath && request.Method == http.MethodPost {
		eventType := "auth_failed"
		if status >= 300 && status < 400 {
			eventType = "auth_success"
		}
		p.emit(Event{Type: eventType, RequestID: requestID, Method: request.Method, Path: request.URL.Path, RemoteAddr: request.RemoteAddr, ClientIP: clientIP(request), RouteGroup: routeGroup(request.URL.Path), Status: status})
	}
	if request.URL.Path == "/manax/sign-out" {
		p.emit(Event{Type: "auth_sign_out", RequestID: requestID, Method: request.Method, Path: request.URL.Path, RemoteAddr: request.RemoteAddr, ClientIP: clientIP(request), RouteGroup: routeGroup(request.URL.Path), Status: status})
	}
}

// isPublicUpstreamPath allows health probes and PWA static resources before browser sign-in.
func (p *Proxy) isPublicUpstreamPath(path string) bool {
	return path == "/health" || p.uiHandler.IsPublicAsset(path)
}

// rejectUnauthenticated returns JSON for API callers and a redirect for browser navigation.
func (p *Proxy) rejectUnauthenticated(writer http.ResponseWriter, request *http.Request, requestID string) {
	p.emit(Event{Type: "auth_rejected", RequestID: requestID, Method: request.Method, Path: request.URL.Path, RemoteAddr: request.RemoteAddr, ClientIP: clientIP(request), RouteGroup: routeGroup(request.URL.Path)})
	if strings.HasPrefix(request.URL.Path, "/api/") {
		writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		writer.WriteHeader(http.StatusUnauthorized)
		_, _ = writer.Write([]byte(`{"error":"authentication_required"}
`))
		return
	}
	http.Redirect(writer, request, p.cfg.Auth.LoginPath, http.StatusSeeOther)
}

// rejectRateLimited returns a bounded 429 response after too many failed authentication attempts.
func (p *Proxy) rejectRateLimited(writer http.ResponseWriter, request *http.Request, requestID string, retryAfter time.Duration) {
	seconds := int(retryAfter.Seconds() + 1)
	if seconds < 1 {
		seconds = 1
	}
	writer.Header().Set("Retry-After", strconv.Itoa(seconds))
	p.emit(Event{Type: "auth_rate_limited", RequestID: requestID, Method: request.Method, Path: request.URL.Path, RemoteAddr: request.RemoteAddr, ClientIP: clientIP(request), RouteGroup: routeGroup(request.URL.Path), Status: http.StatusTooManyRequests, Detail: fmt.Sprintf("retry_after_seconds=%d", seconds)})
	if strings.HasPrefix(request.URL.Path, "/api/") || strings.HasPrefix(request.URL.Path, "/manax/api/") {
		writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		writer.WriteHeader(http.StatusTooManyRequests)
		_, _ = writer.Write([]byte(`{"error":"rate_limited"}
`))
		return
	}
	http.Error(writer, "too many failed authentication attempts", http.StatusTooManyRequests)
}

// rejectCrossSiteUnsafeMethod blocks cookie-authenticated state-changing requests without same-origin evidence.
func (p *Proxy) rejectCrossSiteUnsafeMethod(writer http.ResponseWriter, request *http.Request, requestID string, result auth.Result) {
	p.emit(Event{Type: "csrf_rejected", RequestID: requestID, Method: request.Method, Path: request.URL.Path, RemoteAddr: request.RemoteAddr, ClientIP: clientIP(request), Principal: result.Principal, AuthMethod: result.Method, RouteGroup: routeGroup(request.URL.Path), Status: http.StatusForbidden})
	if strings.HasPrefix(request.URL.Path, "/api/") || strings.HasPrefix(request.URL.Path, "/manax/api/") {
		writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		writer.WriteHeader(http.StatusForbidden)
		_, _ = writer.Write([]byte(`{"error":"same_origin_required"}
`))
		return
	}
	http.Error(writer, "same-origin request required", http.StatusForbidden)
}

// modifyHTMLResponse injects PWA metadata and the service-worker registration helper into upstream HTML pages.
func (p *Proxy) modifyHTMLResponse(response *http.Response) error {
	if !p.cfg.PWA.Enabled || response == nil || response.Body == nil {
		return nil
	}
	contentType := strings.ToLower(response.Header.Get("Content-Type"))
	if !strings.Contains(contentType, "text/html") || response.Header.Get("Content-Encoding") != "" {
		return nil
	}
	if response.ContentLength > 2*1024*1024 {
		return nil
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	_ = response.Body.Close()
	injected := injectPWA(body)
	response.Body = io.NopCloser(bytes.NewReader(injected))
	response.ContentLength = int64(len(injected))
	response.Header.Set("Content-Length", strconv.Itoa(len(injected)))
	return nil
}

// injectPWA adds manifest and update-registration hooks while leaving already-instrumented HTML unchanged.
func injectPWA(body []byte) []byte {
	text := string(body)
	if strings.Contains(text, "/manifest.webmanifest") && strings.Contains(text, "/manax/app.js") {
		return body
	}
	headSnippet := `<link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827">`
	bodySnippet := `<script defer src="/manax/app.js"></script>`
	lower := strings.ToLower(text)
	if index := strings.Index(lower, "</head>"); index >= 0 {
		text = text[:index] + headSnippet + text[index:]
		lower = strings.ToLower(text)
	}
	if index := strings.Index(lower, "</body>"); index >= 0 {
		text = text[:index] + bodySnippet + text[index:]
	} else {
		text += bodySnippet
	}
	return []byte(text)
}

// nextRequestID returns a compact monotonic identifier for audit correlation.
func (p *Proxy) nextRequestID() string {
	return fmt.Sprintf("req-%d", p.requestCounter.Add(1))
}

// observeProfile stores a redacted aggregate observation and emits compact profile diagnostics when enabled.
func (p *Proxy) observeProfile(requestID string, path string, analysis *TextAnalysis) {
	if p.profileStore == nil || analysis == nil {
		return
	}
	update, err := p.profileStore.Observe(requestID, path, analysis)
	if err != nil {
		if p.logger != nil {
			p.emit(Event{Type: "profile_update_error", RequestID: requestID, Path: path, RouteGroup: routeGroup(path), Error: err.Error()})
		}
		return
	}
	if update != nil && p.cfg.InteractionMemory.LogProfileUpdates && p.logger != nil {
		p.emit(Event{Type: "profile_update", RequestID: requestID, Path: path, RouteGroup: routeGroup(path), ProfileUpdate: update})
	}
}

// observePeople stores review-pending people-memory candidates extracted from redacted conversation text.
func (p *Proxy) observePeople(requestID string, path string, text string) {
	if p.peopleStore == nil || !p.cfg.PersonalMemory.AutoExtractFromConversations || strings.TrimSpace(text) == "" {
		return
	}
	candidates, err := p.peopleStore.ObserveTextFiltered(requestID, path, text, p.cfg.PersonalMemory.MinExtractionConfidence)
	if err != nil {
		p.emit(Event{Type: "people_extraction_error", RequestID: requestID, Path: path, RouteGroup: routeGroup(path), Error: err.Error()})
		return
	}
	if len(candidates) == 0 {
		return
	}
	if p.graphStore != nil && p.cfg.KnowledgeGraph.AutoBuildFromPeople {
		workspace, snapshotErr := p.peopleStore.Snapshot()
		if snapshotErr == nil {
			_, rebuildErr := p.graphStore.RebuildFromPeople(workspace)
			if rebuildErr != nil {
				p.emit(Event{Type: "knowledge_graph_rebuild_error", RequestID: requestID, Path: path, RouteGroup: routeGroup(path), Error: rebuildErr.Error()})
			}
		}
	}
	p.emit(Event{Type: "people_extraction", RequestID: requestID, Path: path, RouteGroup: routeGroup(path), Detail: fmt.Sprintf("candidates=%d", len(candidates))})
}

// emit writes an audit event when a logger is available.
func (p *Proxy) emit(event Event) {
	if p.logger != nil {
		_ = p.logger.Emit(event)
	}
}

// clientIP returns the most useful client IP visible to the local reverse proxy.
func clientIP(request *http.Request) string {
	if request == nil {
		return ""
	}
	if forwarded := strings.TrimSpace(request.Header.Get("X-Forwarded-For")); forwarded != "" {
		if comma := strings.Index(forwarded, ","); comma >= 0 {
			forwarded = forwarded[:comma]
		}
		return strings.TrimSpace(forwarded)
	}
	if realIP := strings.TrimSpace(request.Header.Get("X-Real-IP")); realIP != "" {
		return realIP
	}
	host, _, err := net.SplitHostPort(request.RemoteAddr)
	if err == nil {
		return host
	}
	return request.RemoteAddr
}

// proxyAuthAttemptKey groups failed API and browser-auth attempts by client address and route class.
func proxyAuthAttemptKey(request *http.Request) string {
	if request == nil {
		return "unknown|unknown"
	}
	return clientIP(request) + "|" + routeGroup(request.URL.Path)
}

// routeGroup classifies paths for log filtering and UI summaries.
func routeGroup(path string) string {
	switch {
	case path == "/health":
		return "public_health"
	case strings.HasPrefix(path, "/manax/llm/"):
		return "llm_gateway"
	case strings.HasPrefix(path, "/manax/api/"):
		return "manax_api"
	case strings.HasPrefix(path, "/manax/") || path == "/manax":
		return "manax_control"
	case strings.HasPrefix(path, "/api/"):
		return "hermes_api"
	case path == "/manifest.webmanifest" || path == "/sw.js" || path == "/manax/app.js" || path == "/manax/icon.svg" || path == "/manax/offline":
		return "pwa_asset"
	default:
		return "hermes_ui"
	}
}

// captureRequestBody reads and restores a bounded, redacted copy of the request body when capture is enabled.
func (p *Proxy) captureRequestBody(request *http.Request) (string, int, bool) {
	if !p.cfg.Audit.CaptureRequestBodies || request.Body == nil || request.Body == http.NoBody || !shouldCaptureBodyForPath(request.URL.Path) {
		return "", 0, false
	}
	limit := int64(p.cfg.Audit.MaxBodyBytes)
	if limit <= 0 {
		limit = 32768
	}
	if request.ContentLength < 0 || request.ContentLength > limit {
		return "", int(max64(request.ContentLength, 0)), true
	}
	data, err := io.ReadAll(request.Body)
	if err != nil {
		request.Body = http.NoBody
		return "", 0, false
	}
	_ = request.Body.Close()
	request.Body = io.NopCloser(bytes.NewReader(data))
	request.ContentLength = int64(len(data))
	request.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(data)), nil
	}
	return p.redactor.Redact(string(data)), len(data), false
}

// max64 returns the larger of two int64 values.
func max64(left int64, right int64) int64 {
	if left > right {
		return left
	}
	return right
}

// shouldCaptureBodyForPath limits body capture to routes likely to contain user commands or agent-facing text.
func shouldCaptureBodyForPath(path string) bool {
	lower := strings.ToLower(path)
	return strings.Contains(lower, "/api/chat") || strings.Contains(lower, "/api/session") || strings.Contains(lower, "/api/tasks") || strings.Contains(lower, "/api/crons") || strings.Contains(lower, "/api/skills") || strings.Contains(lower, "/api/memory")
}

// responseCapture records status and byte count while preserving optional ResponseWriter interfaces.
type responseCapture struct {
	// ResponseWriter is the wrapped writer supplied by net/http.
	http.ResponseWriter
	// status is the final HTTP status code observed by WriteHeader.
	status int
	// bytes counts response body bytes written through Write.
	bytes int64
}

// WriteHeader records the response status and forwards it to the wrapped writer.
func (w *responseCapture) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

// Write records response byte volume and forwards the body to the wrapped writer.
func (w *responseCapture) Write(data []byte) (int, error) {
	written, err := w.ResponseWriter.Write(data)
	w.bytes += int64(written)
	return written, err
}

// Flush forwards streaming flushes for SSE and other long-lived WebUI responses.
func (w *responseCapture) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

// Hijack forwards websocket or raw TCP upgrades when the wrapped writer supports them.
func (w *responseCapture) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if hijacker, ok := w.ResponseWriter.(http.Hijacker); ok {
		return hijacker.Hijack()
	}
	return nil, nil, fmt.Errorf("wrapped ResponseWriter does not support hijacking")
}
