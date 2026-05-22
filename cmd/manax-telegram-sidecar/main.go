package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultListenAddress = "127.0.0.1:8797"
	defaultTimeout       = 60 * time.Second
	maxRequestBytes      = 1 << 20
)

var floodWaitPattern = regexp.MustCompile(`(?i)FLOOD_WAIT_?(\d+)`)

type sidecarRequest struct {
	Operation      string `json:"operation"`
	TargetHandle   string `json:"target_handle,omitempty"`
	ConversationID string `json:"conversation_id,omitempty"`
	Query          string `json:"query,omitempty"`
	Body           string `json:"body,omitempty"`
	MaxItems       int    `json:"max_items,omitempty"`
	UserID         string `json:"user_id,omitempty"`
	SessionPolicy  string `json:"session_policy,omitempty"`
	DryRun         bool   `json:"dry_run"`
	SessionPath    string `json:"session_path,omitempty"`
}

type sidecarResponse struct {
	Status           string          `json:"status"`
	Verified         bool            `json:"verified"`
	DryRun           bool            `json:"dry_run"`
	Operation        string          `json:"operation"`
	TargetHandle     string          `json:"target_handle,omitempty"`
	FloodWaitSeconds int             `json:"flood_wait_seconds,omitempty"`
	BodyPreview      string          `json:"body_preview,omitempty"`
	DriverExitCode   int             `json:"driver_exit_code,omitempty"`
	DriverDigest     string          `json:"driver_digest_sha256,omitempty"`
	Messages         json.RawMessage `json:"messages,omitempty"`
	Subscriptions    json.RawMessage `json:"subscriptions,omitempty"`
	Error            string          `json:"error,omitempty"`
}

type server struct {
	driverCommand string
	sessionRoot   string
	timeout       time.Duration
	queue         chan struct{}
	mu            sync.Mutex
	lastFloodWait time.Time
}

func main() {
	created, err := newServerFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", created.handleHealth)
	mux.HandleFunc("/execute", created.handleExecute)
	address := strings.TrimSpace(os.Getenv("MANAX_TELEGRAM_SIDECAR_ADDR"))
	if address == "" {
		address = defaultListenAddress
	}
	log.Printf("manax telegram sidecar listening on %s", address)
	if err := http.ListenAndServe(address, mux); err != nil {
		log.Fatal(err)
	}
}

func newServerFromEnv() (*server, error) {
	driver := strings.TrimSpace(os.Getenv("MANAX_TELEGRAM_DRIVER_COMMAND"))
	if driver == "" {
		return nil, errors.New("MANAX_TELEGRAM_DRIVER_COMMAND is required")
	}
	root := strings.TrimSpace(os.Getenv("MANAX_TELEGRAM_SESSION_ROOT"))
	if root == "" {
		return nil, errors.New("MANAX_TELEGRAM_SESSION_ROOT is required")
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("create session root: %w", err)
	}
	maxQueue := parseEnvInt("MANAX_TELEGRAM_SIDECAR_MAX_QUEUE", 1)
	if maxQueue < 1 {
		maxQueue = 1
	}
	if maxQueue > 8 {
		maxQueue = 8
	}
	return &server{driverCommand: driver, sessionRoot: root, timeout: time.Duration(parseEnvInt("MANAX_TELEGRAM_DRIVER_TIMEOUT_SECONDS", int(defaultTimeout.Seconds()))) * time.Second, queue: make(chan struct{}, maxQueue)}, nil
}

func (s *server) handleHealth(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"status": "ok", "driver_configured": s.driverCommand != "", "session_root_configured": s.sessionRoot != "", "timeout_seconds": int(s.timeout.Seconds()), "queue_capacity": cap(s.queue)})
}

func (s *server) handleExecute(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body sidecarRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, maxRequestBytes)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, sidecarResponse{Status: "rejected", Error: "invalid JSON request"})
		return
	}
	body.Operation = normalizeOperation(body.Operation)
	if !validOperation(body.Operation) {
		writeJSON(writer, http.StatusUnprocessableEntity, sidecarResponse{Status: "rejected", Error: "unsupported operation"})
		return
	}
	body.UserID = safeToken(firstNonEmpty(body.UserID, "default"))
	body.SessionPolicy = strings.ToLower(strings.TrimSpace(firstNonEmpty(body.SessionPolicy, "per_user")))
	if body.SessionPolicy != "per_user" {
		writeJSON(writer, http.StatusUnprocessableEntity, sidecarResponse{Status: "rejected", Error: "session_policy must be per_user"})
		return
	}
	body.SessionPath = filepath.Join(s.sessionRoot, body.UserID)
	if err := os.MkdirAll(body.SessionPath, 0o700); err != nil {
		writeJSON(writer, http.StatusInternalServerError, sidecarResponse{Status: "failed", Error: "failed to create session path"})
		return
	}
	if body.DryRun {
		writeJSON(writer, http.StatusOK, sidecarResponse{Status: "preview", Verified: true, DryRun: true, Operation: body.Operation, TargetHandle: body.TargetHandle, BodyPreview: bounded(body.Body, 800), DriverDigest: digestJSON(body)})
		return
	}
	select {
	case s.queue <- struct{}{}:
		defer func() { <-s.queue }()
	default:
		writeJSON(writer, http.StatusTooManyRequests, sidecarResponse{Status: "queued_rejected", Error: "sidecar queue is full"})
		return
	}
	output, exitCode, err := s.runDriver(request.Context(), body)
	response := parseDriverResponse(output)
	response.DriverExitCode = exitCode
	response.DriverDigest = digestBytes(output)
	response.Operation = body.Operation
	response.TargetHandle = body.TargetHandle
	if err != nil {
		response.Status = firstNonEmpty(response.Status, "failed")
		response.Error = bounded(err.Error(), 240)
	}
	if response.Status == "" {
		response.Status = "accepted"
	}
	if response.FloodWaitSeconds == 0 {
		response.FloodWaitSeconds = parseFloodWait(string(output))
	}
	if response.FloodWaitSeconds > 0 {
		s.mu.Lock()
		s.lastFloodWait = time.Now().Add(time.Duration(response.FloodWaitSeconds) * time.Second)
		s.mu.Unlock()
	}
	status := http.StatusOK
	if err != nil || exitCode != 0 {
		status = http.StatusBadGateway
	}
	if response.FloodWaitSeconds > 0 {
		status = http.StatusTooManyRequests
	}
	writeJSON(writer, status, response)
}

func (s *server) runDriver(parent context.Context, request sidecarRequest) ([]byte, int, error) {
	ctx, cancel := context.WithTimeout(parent, s.timeout)
	defer cancel()
	payload, _ := json.Marshal(request)
	cmd := exec.CommandContext(ctx, s.driverCommand)
	cmd.Stdin = bytes.NewReader(payload)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	output := stdout.Bytes()
	if len(output) == 0 && stderr.Len() > 0 {
		output = stderr.Bytes()
	}
	exitCode := 0
	if err != nil {
		exitCode = 1
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		}
	}
	if ctx.Err() != nil {
		return output, exitCode, ctx.Err()
	}
	return output, exitCode, err
}

func parseDriverResponse(output []byte) sidecarResponse {
	var response sidecarResponse
	if err := json.Unmarshal(output, &response); err == nil {
		return response
	}
	return sidecarResponse{Status: "raw", BodyPreview: bounded(string(output), 1200)}
}

func validOperation(operation string) bool {
	switch operation {
	case "telegram_send", "telegram_search_public", "telegram_join_public", "telegram_read_public":
		return true
	default:
		return false
	}
}

func normalizeOperation(operation string) string {
	return strings.ToLower(strings.TrimSpace(operation))
}

func parseFloodWait(value string) int {
	match := floodWaitPattern.FindStringSubmatch(value)
	if len(match) != 2 {
		return 0
	}
	seconds, _ := strconv.Atoi(match[1])
	return seconds
}

func parseEnvInt(name string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(os.Getenv(name)))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func safeToken(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var builder strings.Builder
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			builder.WriteRune(r)
		}
	}
	if builder.Len() == 0 {
		return "default"
	}
	return builder.String()
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}

func bounded(value string, limit int) string {
	value = strings.TrimSpace(value)
	if limit <= 0 || len(value) <= limit {
		return value
	}
	return value[:limit]
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}

func digestJSON(value any) string {
	data, _ := json.Marshal(value)
	return digestBytes(data)
}

func digestBytes(value []byte) string {
	h := sha256.Sum256(value)
	return hex.EncodeToString(h[:])
}

func readAll(reader io.Reader) []byte {
	data, _ := io.ReadAll(io.LimitReader(reader, maxRequestBytes))
	return data
}
