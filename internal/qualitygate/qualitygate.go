package qualitygate

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"manax/agent-stack/internal/knowledgegraph"
	"manax/agent-stack/internal/people"
)

const (
	// ExportFormatJSONL identifies newline-delimited JSON quality artifacts suitable for CI log collectors.
	ExportFormatJSONL = "jsonl"
	// ExportFormatJSON identifies a single JSON quality artifact suitable for local UI inspection.
	ExportFormatJSON = "json"
)

const (
	// SignatureAlgorithmHMACSHA256 identifies the legacy local-secret detached artifact signature mode.
	SignatureAlgorithmHMACSHA256 = "HMAC-SHA256"
	// SignatureAlgorithmEd25519 identifies the public-key detached artifact signature mode.
	SignatureAlgorithmEd25519 = "Ed25519"
)

// ExportRequest controls which local quality reports are included in a CI artifact.
type ExportRequest struct {
	// Format is jsonl or json. Empty input defaults to jsonl for CI friendliness.
	Format string `json:"format,omitempty"`
	// IncludePeople includes people ontology data-quality diagnostics.
	IncludePeople bool `json:"include_people"`
	// IncludeGraph includes graph projection data-quality diagnostics.
	IncludeGraph bool `json:"include_graph"`
	// PeopleQuery filters the people report without modifying the underlying workspace.
	PeopleQuery people.EntityDossierQuery `json:"people_query,omitempty"`
	// ArtifactName is an optional operator-facing filename stem.
	ArtifactName string `json:"artifact_name,omitempty"`
	// SigningKey is optional local secret or private key material used to produce a detached signature; it is never serialized.
	SigningKey string `json:"-"`
	// SignatureAlgorithm selects HMAC-SHA256 or Ed25519 when SigningKey is present. Empty input keeps HMAC-SHA256 for backward compatibility.
	SignatureAlgorithm string `json:"-"`
}

// ExportArtifact contains a complete encoded quality artifact and digest metadata.
type ExportArtifact struct {
	// GeneratedAt is the UTC time when the artifact was produced.
	GeneratedAt time.Time `json:"generated_at"`
	// Format is jsonl or json after normalization.
	Format string `json:"format"`
	// FileName is the recommended local artifact name.
	FileName string `json:"file_name"`
	// MIMEType is the HTTP content type for Content.
	MIMEType string `json:"mime_type"`
	// SizeBytes is the encoded artifact size.
	SizeBytes int `json:"size_bytes"`
	// DigestSHA256 is the SHA-256 digest of Content.
	DigestSHA256 string `json:"digest_sha256"`
	// DetachedSignature stores optional signature metadata for supply-chain provenance without embedding private material.
	DetachedSignature *DetachedSignature `json:"detached_signature,omitempty"`
	// Summary stores aggregate counters for CI gates and Web UI cards.
	Summary ExportSummary `json:"summary"`
	// PeopleQuality stores the complete people-quality report when requested.
	PeopleQuality *people.EntityQualityReport `json:"people_quality,omitempty"`
	// GraphQuality stores the complete graph-quality report when requested.
	GraphQuality *knowledgegraph.GraphQualityReport `json:"graph_quality,omitempty"`
	// Content stores the encoded artifact payload.
	Content string `json:"content"`
	// Explanation describes the scope and safety boundary of the artifact.
	Explanation string `json:"explanation"`
}

// DetachedSignature stores detached signature metadata for a generated quality artifact.
type DetachedSignature struct {
	// Algorithm identifies the signing algorithm used for SignatureHex or SignatureBase64.
	Algorithm string `json:"algorithm"`
	// DigestSHA256 is repeated from the artifact so detached .sig files can be verified without parsing the full API envelope.
	DigestSHA256 string `json:"digest_sha256"`
	// SignatureHex is the HMAC digest over the artifact content bytes when Algorithm is HMAC-SHA256.
	SignatureHex string `json:"signature_hex,omitempty"`
	// SignatureBase64 is the Ed25519 signature over the artifact content bytes when Algorithm is Ed25519.
	SignatureBase64 string `json:"signature_base64,omitempty"`
	// PublicKeyBase64 is the Ed25519 public key required to verify public-key artifact signatures.
	PublicKeyBase64 string `json:"public_key_base64,omitempty"`
	// KeyID is a non-secret identifier derived from the Ed25519 public key or local HMAC key digest.
	KeyID string `json:"key_id,omitempty"`
	// KeyHint is a backward-compatible non-secret operator hint derived from HMAC signing-key material.
	KeyHint string `json:"key_hint,omitempty"`
	// SignedAt is the UTC time when the signature was generated.
	SignedAt time.Time `json:"signed_at"`
	// Explanation describes the verification boundary of this local detached signature.
	Explanation string `json:"explanation"`
}

// ExportSummary stores compact CI-oriented status counters.
type ExportSummary struct {
	// PeopleIssues is the number of people-quality findings.
	PeopleIssues int `json:"people_issues"`
	// PeopleErrors is the number of people-quality error findings.
	PeopleErrors int `json:"people_errors"`
	// PeopleAutomationBlockers is the number of people-quality blockers for unsafe automation.
	PeopleAutomationBlockers int `json:"people_automation_blockers"`
	// GraphIssues is the number of graph-quality findings.
	GraphIssues int `json:"graph_issues"`
	// GraphErrors is the number of graph-quality error findings.
	GraphErrors int `json:"graph_errors"`
	// Blocking reports whether the quality artifact contains error-level findings.
	Blocking bool `json:"blocking"`
}

// Ed25519KeyPair stores base64-encoded key material suitable for local quality-artifact signing.
type Ed25519KeyPair struct {
	// PrivateKeyBase64 is the base64-encoded 64-byte Ed25519 private key. Store it as a local secret.
	PrivateKeyBase64 string `json:"private_key_base64"`
	// PublicKeyBase64 is the base64-encoded 32-byte Ed25519 public key that can verify detached signatures.
	PublicKeyBase64 string `json:"public_key_base64"`
	// KeyID is a short non-secret identifier derived from the public key.
	KeyID string `json:"key_id"`
	// Algorithm identifies the intended signing algorithm for the pair.
	Algorithm string `json:"algorithm"`
	// GeneratedAt is the UTC time when the pair was generated.
	GeneratedAt time.Time `json:"generated_at"`
}

// BuildArtifact builds a deterministic local quality artifact from optional people and graph workspaces.
func BuildArtifact(request ExportRequest, peopleWorkspace *people.Workspace, graphWorkspace *knowledgegraph.Workspace) (ExportArtifact, error) {
	request = normalizeExportRequest(request)
	artifact := ExportArtifact{GeneratedAt: time.Now().UTC(), Format: request.Format, MIMEType: mimeType(request.Format), FileName: artifactFileName(request), Explanation: "Quality artifacts are deterministic local diagnostics for CI and operator review. They do not verify external facts and do not authorize provider writes."}
	if request.IncludePeople && peopleWorkspace != nil {
		report := people.BuildEntityQualityReport(*peopleWorkspace, request.PeopleQuery)
		artifact.PeopleQuality = &report
		artifact.Summary.PeopleIssues = report.IssueCount
		artifact.Summary.PeopleErrors = report.ErrorCount
		artifact.Summary.PeopleAutomationBlockers = report.AutomationBlockers
	}
	if request.IncludeGraph && graphWorkspace != nil {
		report := knowledgegraph.BuildGraphQualityReport(*graphWorkspace)
		artifact.GraphQuality = &report
		artifact.Summary.GraphIssues = report.IssueCount
		artifact.Summary.GraphErrors = report.ErrorCount
	}
	artifact.Summary.Blocking = artifact.Summary.PeopleErrors > 0 || artifact.Summary.PeopleAutomationBlockers > 0 || artifact.Summary.GraphErrors > 0
	content, err := encodeArtifactContent(artifact)
	if err != nil {
		return ExportArtifact{}, err
	}
	artifact.Content = string(content)
	artifact.SizeBytes = len(content)
	digest := sha256.Sum256(content)
	artifact.DigestSHA256 = hex.EncodeToString(digest[:])
	if strings.TrimSpace(request.SigningKey) != "" {
		signature, err := SignContentWithAlgorithm(content, request.SigningKey, artifact.DigestSHA256, request.SignatureAlgorithm)
		if err != nil {
			return ExportArtifact{}, err
		}
		artifact.DetachedSignature = &signature
	}
	return artifact, nil
}

// normalizeExportRequest supplies safe defaults for quality export requests.
func normalizeExportRequest(request ExportRequest) ExportRequest {
	if request.Format != ExportFormatJSON {
		request.Format = ExportFormatJSONL
	}
	if !request.IncludePeople && !request.IncludeGraph {
		request.IncludePeople = true
		request.IncludeGraph = true
	}
	if request.ArtifactName == "" {
		request.ArtifactName = "manax-quality-report"
	}
	request.SignatureAlgorithm = NormalizeSignatureAlgorithm(request.SignatureAlgorithm)
	return request
}

// encodeArtifactContent serializes the artifact payload without digest fields to keep the digest stable.
func encodeArtifactContent(artifact ExportArtifact) ([]byte, error) {
	withoutContent := artifact
	withoutContent.Content = ""
	withoutContent.DigestSHA256 = ""
	withoutContent.DetachedSignature = nil
	withoutContent.SizeBytes = 0
	switch artifact.Format {
	case ExportFormatJSON:
		data, err := json.MarshalIndent(withoutContent, "", "  ")
		if err != nil {
			return nil, err
		}
		return append(data, '\n'), nil
	default:
		return encodeArtifactJSONL(withoutContent)
	}
}

// encodeArtifactJSONL emits summary and row-level quality records for CI artifact collectors.
func encodeArtifactJSONL(artifact ExportArtifact) ([]byte, error) {
	var buffer bytes.Buffer
	write := func(row any) error {
		data, err := json.Marshal(row)
		if err != nil {
			return err
		}
		buffer.Write(data)
		buffer.WriteByte('\n')
		return nil
	}
	if err := write(map[string]any{"type": "quality_artifact", "generated_at": artifact.GeneratedAt, "summary": artifact.Summary, "explanation": artifact.Explanation}); err != nil {
		return nil, err
	}
	if artifact.PeopleQuality != nil {
		if err := write(map[string]any{"type": "people_quality_summary", "issue_count": artifact.PeopleQuality.IssueCount, "error_count": artifact.PeopleQuality.ErrorCount, "warning_count": artifact.PeopleQuality.WarningCount, "automation_blockers": artifact.PeopleQuality.AutomationBlockers, "by_code": artifact.PeopleQuality.ByCode}); err != nil {
			return nil, err
		}
		for _, issue := range artifact.PeopleQuality.Issues {
			if err := write(map[string]any{"type": "people_quality_issue", "issue": issue}); err != nil {
				return nil, err
			}
		}
	}
	if artifact.GraphQuality != nil {
		if err := write(map[string]any{"type": "graph_quality_summary", "issue_count": artifact.GraphQuality.IssueCount, "error_count": artifact.GraphQuality.ErrorCount, "warning_count": artifact.GraphQuality.WarningCount, "by_code": artifact.GraphQuality.ByCode}); err != nil {
			return nil, err
		}
		for _, issue := range artifact.GraphQuality.Issues {
			if err := write(map[string]any{"type": "graph_quality_issue", "issue": issue}); err != nil {
				return nil, err
			}
		}
	}
	return buffer.Bytes(), nil
}

// artifactFileName creates a deterministic extension-bearing artifact name.
func artifactFileName(request ExportRequest) string {
	ext := "jsonl"
	if request.Format == ExportFormatJSON {
		ext = "json"
	}
	return fmt.Sprintf("%s.%s", request.ArtifactName, ext)
}

// mimeType maps artifact formats to HTTP content types.
func mimeType(format string) string {
	if format == ExportFormatJSON {
		return "application/json; charset=utf-8"
	}
	return "application/x-ndjson; charset=utf-8"
}

// NormalizeSignatureAlgorithm maps operator input to a supported detached-signature algorithm.
func NormalizeSignatureAlgorithm(algorithm string) string {
	switch strings.ToLower(strings.TrimSpace(algorithm)) {
	case "", "hmac", "hmac-sha256", "hmac_sha256", "sha256":
		return SignatureAlgorithmHMACSHA256
	case "ed25519", "ed-25519", "public-key", "public_key":
		return SignatureAlgorithmEd25519
	default:
		return strings.TrimSpace(algorithm)
	}
}

// GenerateEd25519KeyPair creates a local signing key pair for public-key quality-artifact provenance.
func GenerateEd25519KeyPair() (Ed25519KeyPair, error) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return Ed25519KeyPair{}, err
	}
	return Ed25519KeyPair{PrivateKeyBase64: base64.StdEncoding.EncodeToString(privateKey), PublicKeyBase64: base64.StdEncoding.EncodeToString(publicKey), KeyID: ed25519KeyID(publicKey), Algorithm: SignatureAlgorithmEd25519, GeneratedAt: time.Now().UTC()}, nil
}

// SignContent returns detached HMAC-SHA256 metadata for an already encoded quality artifact.
func SignContent(content []byte, signingKey string, digest string) DetachedSignature {
	signature, _ := SignContentWithAlgorithm(content, signingKey, digest, SignatureAlgorithmHMACSHA256)
	return signature
}

// SignContentWithAlgorithm returns detached signature metadata for an already encoded quality artifact.
func SignContentWithAlgorithm(content []byte, signingKey string, digest string, algorithm string) (DetachedSignature, error) {
	algorithm = NormalizeSignatureAlgorithm(algorithm)
	switch algorithm {
	case SignatureAlgorithmHMACSHA256:
		return signContentHMAC(content, signingKey, digest), nil
	case SignatureAlgorithmEd25519:
		return signContentEd25519(content, signingKey, digest)
	default:
		return DetachedSignature{}, fmt.Errorf("unsupported quality artifact signature algorithm %q", algorithm)
	}
}

// signContentHMAC signs artifact bytes with a local shared secret for backward-compatible CI gates.
func signContentHMAC(content []byte, signingKey string, digest string) DetachedSignature {
	key := []byte(strings.TrimSpace(signingKey))
	mac := hmac.New(sha256.New, key)
	mac.Write(content)
	keyDigest := sha256.Sum256(key)
	keyID := hex.EncodeToString(keyDigest[:])[:12]
	return DetachedSignature{Algorithm: SignatureAlgorithmHMACSHA256, DigestSHA256: digest, SignatureHex: hex.EncodeToString(mac.Sum(nil)), KeyHint: keyID, KeyID: keyID, SignedAt: time.Now().UTC(), Explanation: "This detached signature proves that the local process holding the configured shared secret generated the artifact bytes. It is not a public identity signature and does not verify external facts."}
}

// signContentEd25519 signs artifact bytes with an Ed25519 private key and embeds the matching public key.
func signContentEd25519(content []byte, signingKey string, digest string) (DetachedSignature, error) {
	privateKey, publicKey, err := parseEd25519PrivateKey(signingKey)
	if err != nil {
		return DetachedSignature{}, err
	}
	signature := ed25519.Sign(privateKey, content)
	return DetachedSignature{Algorithm: SignatureAlgorithmEd25519, DigestSHA256: digest, SignatureBase64: base64.StdEncoding.EncodeToString(signature), PublicKeyBase64: base64.StdEncoding.EncodeToString(publicKey), KeyID: ed25519KeyID(publicKey), SignedAt: time.Now().UTC(), Explanation: "This detached signature proves that the artifact bytes were signed by the Ed25519 private key corresponding to the embedded public key. It does not verify external facts or authorize provider actions."}, nil
}

// VerifyDetachedSignature checks a detached signature without exposing private signing material.
func VerifyDetachedSignature(content []byte, signingKey string, signature DetachedSignature) bool {
	switch NormalizeSignatureAlgorithm(signature.Algorithm) {
	case SignatureAlgorithmHMACSHA256:
		if strings.TrimSpace(signingKey) == "" || signature.SignatureHex == "" {
			return false
		}
		expected := SignContent(content, signingKey, signature.DigestSHA256)
		return hmac.Equal([]byte(expected.SignatureHex), []byte(signature.SignatureHex))
	case SignatureAlgorithmEd25519:
		publicKey := signature.PublicKeyBase64
		if strings.TrimSpace(signingKey) != "" {
			publicKey = signingKey
		}
		return VerifyDetachedSignatureWithPublicKey(content, publicKey, signature)
	default:
		return false
	}
}

// VerifyDetachedSignatureWithPublicKey verifies an Ed25519 detached signature with explicit public key material.
func VerifyDetachedSignatureWithPublicKey(content []byte, publicKeyMaterial string, signature DetachedSignature) bool {
	if NormalizeSignatureAlgorithm(signature.Algorithm) != SignatureAlgorithmEd25519 || strings.TrimSpace(signature.SignatureBase64) == "" {
		return false
	}
	publicKey, err := parseEd25519PublicKey(publicKeyMaterial)
	if err != nil {
		return false
	}
	signatureBytes, err := decodeKeyMaterial(signature.SignatureBase64)
	if err != nil {
		return false
	}
	return ed25519.Verify(publicKey, content, signatureBytes)
}

// parseEd25519PrivateKey accepts base64 or hex raw Ed25519 private-key material with optional encoding prefixes.
func parseEd25519PrivateKey(material string) (ed25519.PrivateKey, ed25519.PublicKey, error) {
	decoded, err := decodeKeyMaterial(material)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid Ed25519 private key material: %w", err)
	}
	switch len(decoded) {
	case ed25519.PrivateKeySize:
		privateKey := ed25519.PrivateKey(decoded)
		publicKey, ok := privateKey.Public().(ed25519.PublicKey)
		if !ok || len(publicKey) != ed25519.PublicKeySize {
			return nil, nil, errors.New("private key did not expose an Ed25519 public key")
		}
		return privateKey, publicKey, nil
	case ed25519.SeedSize:
		privateKey := ed25519.NewKeyFromSeed(decoded)
		publicKey := privateKey.Public().(ed25519.PublicKey)
		return privateKey, publicKey, nil
	default:
		return nil, nil, fmt.Errorf("expected %d-byte private key or %d-byte seed, got %d bytes", ed25519.PrivateKeySize, ed25519.SeedSize, len(decoded))
	}
}

// parseEd25519PublicKey accepts base64 or hex raw Ed25519 public-key material with optional encoding prefixes.
func parseEd25519PublicKey(material string) (ed25519.PublicKey, error) {
	decoded, err := decodeKeyMaterial(material)
	if err != nil {
		return nil, err
	}
	if len(decoded) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("expected %d-byte public key, got %d bytes", ed25519.PublicKeySize, len(decoded))
	}
	return ed25519.PublicKey(decoded), nil
}

// decodeKeyMaterial decodes hex, standard base64, or raw base64 key material with optional prefixes.
func decodeKeyMaterial(material string) ([]byte, error) {
	value := strings.TrimSpace(material)
	if value == "" {
		return nil, errors.New("empty key material")
	}
	lower := strings.ToLower(value)
	for _, prefix := range []string{"base64:", "b64:", "hex:"} {
		if strings.HasPrefix(lower, prefix) {
			value = strings.TrimSpace(value[len(prefix):])
			lower = strings.ToLower(value)
			if prefix == "hex:" {
				return hex.DecodeString(value)
			}
			break
		}
	}
	if decoded, err := base64.StdEncoding.DecodeString(value); err == nil {
		return decoded, nil
	}
	if decoded, err := base64.RawStdEncoding.DecodeString(value); err == nil {
		return decoded, nil
	}
	if decoded, err := hex.DecodeString(value); err == nil {
		return decoded, nil
	}
	return nil, errors.New("material is neither base64 nor hex")
}

// ed25519KeyID returns a short non-secret key identifier for UI and CI signature metadata.
func ed25519KeyID(publicKey ed25519.PublicKey) string {
	digest := sha256.Sum256(publicKey)
	return hex.EncodeToString(digest[:])[:16]
}
