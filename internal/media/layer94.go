package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	// MediaExtractorWorkerEnableEnv gates deployment-owned extractor execution from the backend worker.
	MediaExtractorWorkerEnableEnv = "MANAX_ENABLE_MEDIA_EXTRACTOR_WORKER"
	// MediaExtractorWorkerAcceptance is the exact opt-in value required before backend extractor commands are started.
	MediaExtractorWorkerAcceptance = "I_ACCEPT_MEDIA_EXTRACTOR_RISK"
	// DefaultExtractorWorkerStdoutBytes caps the JSON bytes accepted from one extractor process stdout stream.
	DefaultExtractorWorkerStdoutBytes = 2 * 1024 * 1024
	// DefaultExtractorWorkerStderrBytes caps diagnostic stderr retained in the no-secret job ledger.
	DefaultExtractorWorkerStderrBytes = 64 * 1024
)

const (
	// ExtractionJobStatusRunning records a job that has been claimed by the backend extractor worker.
	ExtractionJobStatusRunning = "running"
)

// ExtractorWorkerRequest describes one backend attempt to run a queued external media extractor job.
type ExtractorWorkerRequest struct {
	// JobID optionally selects a specific waiting job; when empty, the oldest runnable waiting job is selected.
	JobID string `json:"job_id,omitempty"`
	// MaxJobs caps how many jobs RunExtractorWorkerOnce-style loops may process in a single explicit request.
	MaxJobs int `json:"max_jobs,omitempty"`
	// DryRun reports command resolution without starting the external process.
	DryRun bool `json:"dry_run,omitempty"`
	// Actor identifies the operator, service, or scheduled backend worker that requested execution.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded operator rationale for the worker run.
	Note string `json:"note,omitempty"`
}

// ExtractorWorkerResult summarizes one extractor worker attempt without returning raw file bytes.
type ExtractorWorkerResult struct {
	// GeneratedAt is the UTC time when the worker attempt finished.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether execution gates allowed process startup.
	Allowed bool `json:"allowed"`
	// Submitted reports whether an external process was actually started.
	Submitted bool `json:"submitted"`
	// Job stores the updated extraction job when a job was selected.
	Job *ExtractionJob `json:"job,omitempty"`
	// CommandPreview stores sanitized command metadata without environment values or raw secrets.
	CommandPreview ExtractorCommandPreview `json:"command_preview,omitempty"`
	// Findings lists gate, execution, or schema-validation observations.
	Findings []string `json:"findings,omitempty"`
}

// ExtractorCommandPreview describes a configured extractor command without exposing secret environment values.
type ExtractorCommandPreview struct {
	// CommandEnv is the environment variable from which argv was loaded.
	CommandEnv string `json:"command_env,omitempty"`
	// Program is the executable path or name after placeholder expansion.
	Program string `json:"program,omitempty"`
	// ArgCount is the number of non-program argv entries after placeholder expansion.
	ArgCount int `json:"arg_count,omitempty"`
	// CommandDigestSHA256 fingerprints the argv vector without logging full arguments.
	CommandDigestSHA256 string `json:"command_digest_sha256,omitempty"`
	// UsesJSONArgv reports whether the command was configured as a JSON array.
	UsesJSONArgv bool `json:"uses_json_argv"`
}

// RunExtractorWorkerOnce claims and runs one waiting external extractor job through a deployment-owned command.
func (s *Store) RunExtractorWorkerOnce(ctx context.Context, request ExtractorWorkerRequest) (ExtractorWorkerResult, error) {
	if s == nil {
		return ExtractorWorkerResult{}, errors.New("media store is disabled")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	result := ExtractorWorkerResult{GeneratedAt: time.Now().UTC(), Findings: []string{}}
	if os.Getenv(MediaExtractorWorkerEnableEnv) != MediaExtractorWorkerAcceptance {
		result.Findings = append(result.Findings, fmt.Sprintf("backend extractor worker requires %s=%s", MediaExtractorWorkerEnableEnv, MediaExtractorWorkerAcceptance))
		return result, nil
	}
	job, asset, err := s.claimNextExternalExtractionJob(request)
	if err != nil {
		return result, err
	}
	if job.ID == "" {
		result.Allowed = true
		result.Findings = append(result.Findings, "no waiting external extraction job is available")
		return result, nil
	}
	result.Job = &job
	argv, usesJSON, err := parseExtractorCommand(os.Getenv(job.CommandEnv))
	if err != nil {
		failed, failErr := s.finishExtractorWorkerJob(job.ID, false, ExtractionJobOutput{}, -1, "", err.Error(), nil)
		if failErr != nil {
			return result, failErr
		}
		result.Job = &failed
		result.Findings = append(result.Findings, err.Error())
		return result, nil
	}
	assetPath, err := safeAssetPath(s.root, asset.RelativePath)
	if err != nil {
		failed, failErr := s.finishExtractorWorkerJob(job.ID, false, ExtractionJobOutput{}, -1, "", err.Error(), nil)
		if failErr != nil {
			return result, failErr
		}
		result.Job = &failed
		result.Findings = append(result.Findings, err.Error())
		return result, nil
	}
	outputPath := filepath.Join(s.root, "worker-output", job.ID+".json")
	argv = expandExtractorCommandPlaceholders(argv, asset, job, assetPath, outputPath)
	preview := previewExtractorCommand(job.CommandEnv, argv, usesJSON)
	result.CommandPreview = preview
	if len(argv) == 0 || strings.TrimSpace(argv[0]) == "" {
		failed, failErr := s.finishExtractorWorkerJob(job.ID, false, ExtractionJobOutput{}, -1, "", "extractor command has no executable", nil)
		if failErr != nil {
			return result, failErr
		}
		result.Job = &failed
		result.Findings = append(result.Findings, "extractor command has no executable")
		return result, nil
	}
	if request.DryRun {
		result.Allowed = true
		result.Findings = append(result.Findings, "dry_run=true; command was resolved but not started")
		return result, nil
	}
	started := time.Now().UTC()
	job.WorkerStartedAt = started
	job.WorkerCommandDigestSHA256 = preview.CommandDigestSHA256
	_ = s.updateRunningExtractorJob(job)
	deadline := time.Duration(job.TimeoutSeconds) * time.Second
	if deadline <= 0 {
		deadline = time.Duration(DefaultExtractionTimeoutSeconds) * time.Second
	}
	cmdCtx, cancel := context.WithTimeout(ctx, deadline)
	defer cancel()
	stdout, stderr, exitCode, runErr := runExtractorCommand(cmdCtx, argv, asset, job, DefaultExtractorWorkerStdoutBytes, DefaultExtractorWorkerStderrBytes)
	elapsed := time.Since(started).Milliseconds()
	if cmdCtx.Err() == context.DeadlineExceeded {
		failed, failErr := s.finishExtractorWorkerJob(job.ID, false, ExtractionJobOutput{}, exitCode, stderr, fmt.Sprintf("extractor timed out after %d seconds", job.TimeoutSeconds), &elapsed)
		if failErr != nil {
			return result, failErr
		}
		result.Job = &failed
		result.Submitted = true
		result.Findings = append(result.Findings, "extractor timed out")
		return result, nil
	}
	if runErr != nil {
		failed, failErr := s.finishExtractorWorkerJob(job.ID, false, ExtractionJobOutput{}, exitCode, stderr, runErr.Error(), &elapsed)
		if failErr != nil {
			return result, failErr
		}
		result.Job = &failed
		result.Submitted = true
		result.Findings = append(result.Findings, runErr.Error())
		return result, nil
	}
	output, err := decodeExtractorWorkerOutput(stdout, job)
	if err != nil {
		failed, failErr := s.finishExtractorWorkerJob(job.ID, false, ExtractionJobOutput{}, exitCode, stderr, err.Error(), &elapsed)
		if failErr != nil {
			return result, failErr
		}
		result.Job = &failed
		result.Submitted = true
		result.Findings = append(result.Findings, err.Error())
		return result, nil
	}
	completed, err := s.finishExtractorWorkerJob(job.ID, true, output, exitCode, stderr, "", &elapsed)
	if err != nil {
		return result, err
	}
	result.Allowed = true
	result.Submitted = true
	result.Job = &completed
	result.Findings = append(result.Findings, "extractor output accepted")
	return result, nil
}

// claimNextExternalExtractionJob marks one waiting external job as running before process startup.
func (s *Store) claimNextExternalExtractionJob(request ExtractorWorkerRequest) (ExtractionJob, Asset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return ExtractionJob{}, Asset{}, err
	}
	requestedID := sanitizeID(request.JobID)
	selected := -1
	for index := len(workspace.ExtractionJobs) - 1; index >= 0; index-- {
		job := workspace.ExtractionJobs[index]
		if requestedID != "" && job.ID != requestedID {
			continue
		}
		if job.Status != ExtractionJobStatusWaitingExternal && job.Status != ExtractionJobStatusQueued {
			continue
		}
		if job.CommandEnv == "" || strings.TrimSpace(os.Getenv(job.CommandEnv)) == "" {
			continue
		}
		selected = index
		break
	}
	if selected < 0 {
		return ExtractionJob{}, Asset{}, nil
	}
	asset, ok := findAsset(workspace.Assets, workspace.ExtractionJobs[selected].AssetID)
	if !ok {
		return ExtractionJob{}, Asset{}, errors.New("selected job asset was not found")
	}
	now := time.Now().UTC()
	workspace.ExtractionJobs[selected].Status = ExtractionJobStatusRunning
	workspace.ExtractionJobs[selected].UpdatedAt = now
	workspace.ExtractionJobs[selected].Actor = bounded(firstNonEmpty(request.Actor, workspace.ExtractionJobs[selected].Actor), 80)
	workspace.ExtractionJobs[selected].Findings = append(workspace.ExtractionJobs[selected].Findings, bounded("backend extractor worker claimed the job", 300))
	workspace.UpdatedAt = now
	if err := s.saveLocked(workspace); err != nil {
		return ExtractionJob{}, Asset{}, err
	}
	return workspace.ExtractionJobs[selected], asset, nil
}

// updateRunningExtractorJob stores runtime start metadata without changing accepted extraction output.
func (s *Store) updateRunningExtractorJob(job ExtractionJob) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return err
	}
	for index := range workspace.ExtractionJobs {
		if workspace.ExtractionJobs[index].ID != job.ID {
			continue
		}
		workspace.ExtractionJobs[index].WorkerStartedAt = job.WorkerStartedAt
		workspace.ExtractionJobs[index].WorkerCommandDigestSHA256 = job.WorkerCommandDigestSHA256
		workspace.ExtractionJobs[index].UpdatedAt = time.Now().UTC()
		workspace.UpdatedAt = workspace.ExtractionJobs[index].UpdatedAt
		return s.saveLocked(workspace)
	}
	return errors.New("running extraction job not found")
}

// finishExtractorWorkerJob commits accepted output or failure diagnostics after a worker process exits.
func (s *Store) finishExtractorWorkerJob(jobID string, success bool, output ExtractionJobOutput, exitCode int, stderr string, failure string, runtimeMs *int64) (ExtractionJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return ExtractionJob{}, err
	}
	jobID = sanitizeID(jobID)
	for index := range workspace.ExtractionJobs {
		if workspace.ExtractionJobs[index].ID != jobID {
			continue
		}
		job := &workspace.ExtractionJobs[index]
		now := time.Now().UTC()
		job.UpdatedAt = now
		job.WorkerFinishedAt = now
		job.WorkerExitCode = exitCode
		job.WorkerStderrExcerpt = bounded(stderr, DefaultExtractorWorkerStderrBytes)
		if runtimeMs != nil {
			job.WorkerRuntimeMs = *runtimeMs
		}
		if success {
			text := bounded(strings.ReplaceAll(output.Text, "\x00", ""), int(job.MaxOutputBytes))
			if strings.TrimSpace(text) == "" {
				job.Status = ExtractionJobStatusFailed
				job.Findings = append(job.Findings, "worker output did not contain non-empty text")
			} else {
				job.Status = ExtractionJobStatusCompleted
				job.TextOutput = strings.TrimSpace(text)
				job.Language = bounded(output.Language, 32)
				job.SpeakerPolicy = bounded(firstNonEmpty(output.SpeakerPolicy, job.SpeakerPolicy, "loudest_average_speech_stem"), 80)
				job.MeanLoudnessDBFS = bounded(output.MeanLoudnessDBFS, 40)
				job.ExternalReference = bounded(output.ExternalReference, 160)
				job.Findings = append(job.Findings, boundedFindings(output.Findings, 8)...)
			}
		} else {
			job.Status = ExtractionJobStatusFailed
			job.Findings = append(job.Findings, bounded(firstNonEmpty(failure, "extractor worker failed"), 300))
		}
		workspace.UpdatedAt = now
		if err := s.saveLocked(workspace); err != nil {
			return ExtractionJob{}, err
		}
		return *job, nil
	}
	return ExtractionJob{}, errors.New("extraction job not found")
}

// parseExtractorCommand parses a deployment-owned command string as JSON argv or conservative whitespace-separated argv.
func parseExtractorCommand(command string) ([]string, bool, error) {
	command = strings.TrimSpace(command)
	if command == "" {
		return nil, false, errors.New("extractor command is not configured")
	}
	if strings.HasPrefix(command, "[") {
		var argv []string
		if err := json.Unmarshal([]byte(command), &argv); err != nil {
			return nil, true, fmt.Errorf("extractor command JSON argv is invalid: %w", err)
		}
		return cleanArgv(argv), true, nil
	}
	return cleanArgv(strings.Fields(command)), false, nil
}

// cleanArgv removes empty argv entries while preserving the deployment-owned argument order.
func cleanArgv(argv []string) []string {
	clean := make([]string, 0, len(argv))
	for _, arg := range argv {
		arg = strings.TrimSpace(arg)
		if arg == "" {
			continue
		}
		clean = append(clean, arg)
	}
	return clean
}

// expandExtractorCommandPlaceholders substitutes safe per-job values into the configured argv vector.
func expandExtractorCommandPlaceholders(argv []string, asset Asset, job ExtractionJob, assetPath string, outputPath string) []string {
	replacer := strings.NewReplacer("{input}", assetPath, "{asset_path}", assetPath, "{asset_id}", asset.ID, "{asset_name}", asset.OriginalName, "{job_id}", job.ID, "{output}", outputPath, "{extractor_kind}", job.ExtractorKind)
	expanded := make([]string, len(argv))
	for index, arg := range argv {
		expanded[index] = replacer.Replace(arg)
	}
	return expanded
}

// previewExtractorCommand builds a no-secret command summary for audit logs and WebUI diagnostics.
func previewExtractorCommand(commandEnv string, argv []string, usesJSON bool) ExtractorCommandPreview {
	preview := ExtractorCommandPreview{CommandEnv: commandEnv, UsesJSONArgv: usesJSON}
	if len(argv) > 0 {
		preview.Program = filepath.Base(argv[0])
		preview.ArgCount = len(argv) - 1
	}
	preview.CommandDigestSHA256 = digestArgv(argv)
	return preview
}

// digestArgv returns a stable fingerprint for the command vector without logging full paths or arguments.
func digestArgv(argv []string) string {
	hash := sha256.New()
	for _, arg := range argv {
		_, _ = io.WriteString(hash, arg)
		_, _ = io.WriteString(hash, "\x00")
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// runExtractorCommand starts the configured process with bounded stdout/stderr buffers and no shell interpolation.
func runExtractorCommand(ctx context.Context, argv []string, asset Asset, job ExtractionJob, stdoutLimit int, stderrLimit int) ([]byte, string, int, error) {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(),
		"MANAX_MEDIA_ASSET_ID="+asset.ID,
		"MANAX_MEDIA_ASSET_NAME="+asset.OriginalName,
		"MANAX_MEDIA_ASSET_KIND="+asset.Kind,
		"MANAX_MEDIA_EXTRACTOR_KIND="+job.ExtractorKind,
		"MANAX_MEDIA_JOB_ID="+job.ID,
		"MANAX_MEDIA_SPEAKER_POLICY="+job.SpeakerPolicy,
	)
	stdout := &limitedProcessBuffer{limit: stdoutLimit}
	stderr := &limitedProcessBuffer{limit: stderrLimit}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	exitCode := 0
	if cmd.ProcessState != nil {
		exitCode = cmd.ProcessState.ExitCode()
	}
	if stdout.overflow {
		return stdout.Bytes(), stderr.String(), exitCode, fmt.Errorf("extractor stdout exceeded %d bytes", stdoutLimit)
	}
	if stderr.overflow && err == nil {
		err = fmt.Errorf("extractor stderr exceeded %d bytes", stderrLimit)
	}
	return stdout.Bytes(), stderr.String(), exitCode, err
}

// decodeExtractorWorkerOutput validates the minimal structured JSON schema produced by extractor workers.
func decodeExtractorWorkerOutput(data []byte, job ExtractionJob) (ExtractionJobOutput, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return ExtractionJobOutput{}, errors.New("extractor produced empty stdout; expected JSON structured output")
	}
	var output ExtractionJobOutput
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&output); err != nil {
		return ExtractionJobOutput{}, fmt.Errorf("extractor stdout did not match structured output schema: %w", err)
	}
	if strings.TrimSpace(output.JobID) == "" {
		output.JobID = job.ID
	}
	if sanitizeID(output.JobID) != job.ID {
		return ExtractionJobOutput{}, errors.New("extractor output job_id does not match the claimed job")
	}
	if strings.TrimSpace(output.Text) == "" {
		return ExtractionJobOutput{}, errors.New("extractor output text is empty")
	}
	return output, nil
}

// limitedProcessBuffer retains only a bounded prefix of process output and records overflow separately.
type limitedProcessBuffer struct {
	// limit is the maximum number of bytes retained in data.
	limit int
	// data stores the retained output prefix.
	data []byte
	// overflow records that the process wrote more bytes than limit permits.
	overflow bool
}

// Write appends p until the configured limit is reached and then silently truncates further bytes.
func (b *limitedProcessBuffer) Write(p []byte) (int, error) {
	if b.limit <= 0 {
		b.overflow = true
		return len(p), nil
	}
	remaining := b.limit - len(b.data)
	if remaining > 0 {
		if len(p) <= remaining {
			b.data = append(b.data, p...)
		} else {
			b.data = append(b.data, p[:remaining]...)
			b.overflow = true
		}
	} else if len(p) > 0 {
		b.overflow = true
	}
	return len(p), nil
}

// Bytes returns the retained output prefix.
func (b *limitedProcessBuffer) Bytes() []byte { return append([]byte{}, b.data...) }

// String returns the retained output prefix as UTF-8 text with NUL bytes removed.
func (b *limitedProcessBuffer) String() string { return strings.ReplaceAll(string(b.data), "\x00", "") }
