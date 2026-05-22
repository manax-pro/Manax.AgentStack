package cryptoops

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// DefaultVaultMasterKeyEnv is the environment variable that contains the local crypto vault master key.
	DefaultVaultMasterKeyEnv = "MANAX_CRYPTO_VAULT_MASTER_KEY"
	// SecretStorePhrase is the explicit confirmation phrase required before the WebUI may persist encrypted secret material.
	SecretStorePhrase = "STORE"
	// SecretKindExchangeAPIKey identifies an exchange API key value stored inside the local encrypted vault.
	SecretKindExchangeAPIKey = "exchange_api_key"
	// SecretKindExchangeAPISecret identifies an exchange API secret value stored inside the local encrypted vault.
	SecretKindExchangeAPISecret = "exchange_api_secret"
	// SecretKindExchangePassphrase identifies an exchange API passphrase value stored inside the local encrypted vault.
	SecretKindExchangePassphrase = "exchange_passphrase"
	// SecretKindWalletPrivateKey identifies an encrypted private key imported for a deployment-owned signer boundary.
	SecretKindWalletPrivateKey = "wallet_private_key"
	// SecretKindWalletSeedPhrase identifies an encrypted seed phrase imported for a deployment-owned signer boundary.
	SecretKindWalletSeedPhrase = "wallet_seed_phrase"
	// SecretKindAdapterBearerToken identifies a bearer token used by a deployment-owned adapter webhook.
	SecretKindAdapterBearerToken = "adapter_bearer_token"
)

// VaultDocument stores encrypted crypto secret envelopes. It never stores or exposes plaintext after import.
type VaultDocument struct {
	// Version is the on-disk schema version for the encrypted vault document.
	Version int `json:"version"`
	// CreatedAt records when the vault file was initialized.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt records the last vault update time.
	UpdatedAt time.Time `json:"updated_at"`
	// Secrets contains encrypted secret envelopes and non-secret metadata.
	Secrets []VaultSecretEnvelope `json:"secrets"`
}

// VaultSecretEnvelope stores one encrypted secret and non-secret routing metadata.
type VaultSecretEnvelope struct {
	// ID is the local stable secret identifier used by vault: references.
	ID string `json:"id"`
	// CreatedAt records when this vault entry was created.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt records when this vault entry was last replaced or edited.
	UpdatedAt time.Time `json:"updated_at"`
	// Label is the operator-visible non-secret label.
	Label string `json:"label"`
	// Kind is exchange_api_key, exchange_api_secret, exchange_passphrase, wallet_private_key, wallet_seed_phrase, or adapter_bearer_token.
	Kind string `json:"kind"`
	// Provider identifies the exchange or adapter family when relevant.
	Provider string `json:"provider,omitempty"`
	// Chain identifies the wallet chain when relevant.
	Chain string `json:"chain,omitempty"`
	// Address identifies the public wallet address controlled by this secret when relevant.
	Address string `json:"address,omitempty"`
	// Status is active, disabled, needs_review, or rejected.
	Status string `json:"status"`
	// CiphertextBase64 stores the AES-GCM encrypted plaintext.
	CiphertextBase64 string `json:"ciphertext_base64"`
	// NonceBase64 stores the AES-GCM nonce used for this envelope.
	NonceBase64 string `json:"nonce_base64"`
	// KeyFingerprintSHA256 identifies the local master key without exposing it.
	KeyFingerprintSHA256 string `json:"key_fingerprint_sha256"`
	// ValueFingerprintSHA256 identifies duplicate plaintext values without exposing them.
	ValueFingerprintSHA256 string `json:"value_fingerprint_sha256"`
	// Notes stores bounded non-secret operator context.
	Notes string `json:"notes,omitempty"`
}

// SecretImportRequest describes an explicit encrypted secret import. It is the only API path that may accept plaintext.
type SecretImportRequest struct {
	// Label is the operator-visible non-secret label for the secret.
	Label string `json:"label"`
	// Kind classifies the encrypted value and its intended usage boundary.
	Kind string `json:"kind"`
	// Provider identifies the exchange or adapter family when relevant.
	Provider string `json:"provider,omitempty"`
	// Chain identifies the wallet chain when relevant.
	Chain string `json:"chain,omitempty"`
	// Address identifies the public wallet address controlled by wallet secret material.
	Address string `json:"address,omitempty"`
	// SecretValue is the plaintext that will be encrypted and then discarded by the API handler.
	SecretValue string `json:"secret_value"`
	// MasterKeyEnv names the environment variable that contains the vault encryption key.
	MasterKeyEnv string `json:"master_key_env,omitempty"`
	// AllowSecretImport must be true to prevent accidental clipboard submissions.
	AllowSecretImport bool `json:"allow_secret_import"`
	// Confirmed records that the operator accepted local custody risk for this import.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal STORE for encrypted secret imports.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
	// Status is active, disabled, needs_review, or rejected.
	Status string `json:"status,omitempty"`
	// Notes stores bounded non-secret operator context.
	Notes string `json:"notes,omitempty"`
}

// SecretImportResult returns non-secret import metadata and the vault reference that can be used in wallet or exchange records.
type SecretImportResult struct {
	// Imported reports whether the secret was encrypted and persisted.
	Imported bool `json:"imported"`
	// SecretReference is the non-secret vault: reference assigned to the encrypted value.
	SecretReference string `json:"secret_reference"`
	// Inventory exposes the imported secret without plaintext or ciphertext.
	Inventory SecretInventoryRecord `json:"inventory"`
}

// SecretInventoryRecord exposes only non-secret information about one env: or vault: secret reference.
type SecretInventoryRecord struct {
	// Reference is the env: or vault: reference used by wallet, exchange, or adapter records.
	Reference string `json:"reference"`
	// Source is env or vault.
	Source string `json:"source"`
	// Kind classifies the secret usage.
	Kind string `json:"kind,omitempty"`
	// Label is the operator-visible non-secret label when available.
	Label string `json:"label,omitempty"`
	// Provider identifies the exchange or adapter family when available.
	Provider string `json:"provider,omitempty"`
	// Chain identifies the wallet chain when available.
	Chain string `json:"chain,omitempty"`
	// Address identifies a public wallet address when available.
	Address string `json:"address,omitempty"`
	// Status is active, disabled, missing, needs_review, or rejected.
	Status string `json:"status"`
	// Present reports whether the referenced secret material exists locally.
	Present bool `json:"present"`
	// BoundTo describes wallet, exchange, or action records that reference this secret.
	BoundTo []string `json:"bound_to,omitempty"`
	// KeyFingerprintSHA256 identifies the master key used to encrypt the value when Source is vault.
	KeyFingerprintSHA256 string `json:"key_fingerprint_sha256,omitempty"`
	// ValueFingerprintSHA256 identifies duplicate secret values without exposing them when Source is vault.
	ValueFingerprintSHA256 string `json:"value_fingerprint_sha256,omitempty"`
	// Notes stores bounded non-secret operator context.
	Notes string `json:"notes,omitempty"`
}

// StrategyExecutionEvent records a paper-trading, manual-review, or adapter-reported strategy execution event.
type StrategyExecutionEvent struct {
	// ID is the stable local event identifier.
	ID string `json:"id"`
	// CreatedAt records when this execution event was added to the local ledger.
	CreatedAt time.Time `json:"created_at"`
	// ApplicationID identifies the strategy application that produced or received this event.
	ApplicationID string `json:"application_id"`
	// EventKind is planned_order, submitted_order, fill, cancel, pnl_update, rebalance, or note.
	EventKind string `json:"event_kind"`
	// Provider identifies the exchange or adapter family.
	Provider string `json:"provider,omitempty"`
	// Asset identifies the base asset involved in the event.
	Asset string `json:"asset,omitempty"`
	// QuoteAsset identifies the quote asset involved in the event.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// ActionKind identifies the action family, for example buy, sell, swap, stake, or transfer.
	ActionKind string `json:"action_kind,omitempty"`
	// Amount stores a bounded decimal amount string.
	Amount string `json:"amount,omitempty"`
	// Price stores a bounded decimal price string.
	Price string `json:"price,omitempty"`
	// Fee stores a bounded fee string.
	Fee string `json:"fee,omitempty"`
	// PNLDelta stores a bounded signed PnL delta string reported by paper or adapter logic.
	PNLDelta string `json:"pnl_delta,omitempty"`
	// Status is planned, submitted, filled, failed, rejected, canceled, or note.
	Status string `json:"status"`
	// Source identifies the UI, paper engine, manual import, or adapter that produced the event.
	Source string `json:"source,omitempty"`
	// Note stores bounded non-secret execution context.
	Note string `json:"note,omitempty"`
}

// StrategyExecutionReport summarizes execution events and PnL-like counters for one strategy application.
type StrategyExecutionReport struct {
	// ApplicationID identifies the summarized strategy application.
	ApplicationID string `json:"application_id"`
	// EventCount is the number of events included in this report.
	EventCount int `json:"event_count"`
	// ByStatus counts events by status.
	ByStatus map[string]int `json:"by_status"`
	// ByAction counts events by action kind.
	ByAction map[string]int `json:"by_action"`
	// ApproximatePNLDelta sums decimal pnl_delta values that can be parsed exactly.
	ApproximatePNLDelta string `json:"approximate_pnl_delta"`
	// Events lists bounded recent events for UI drilldown.
	Events []StrategyExecutionEvent `json:"events"`
}

// ImportVaultSecret encrypts one secret using a local master key and persists only ciphertext plus non-secret metadata.
func (s *Store) ImportVaultSecret(request SecretImportRequest) (SecretImportResult, error) {
	if s == nil {
		return SecretImportResult{}, errors.New("crypto store is disabled")
	}
	request = normalizeSecretImportRequest(request)
	if !request.AllowSecretImport || !request.Confirmed || request.ConfirmationPhrase != SecretStorePhrase {
		return SecretImportResult{}, errors.New("encrypted secret import requires allow_secret_import=true, confirmed=true, and confirmation_phrase=STORE")
	}
	if request.SecretValue == "" {
		return SecretImportResult{}, errors.New("secret_value is required for encrypted import")
	}
	if len(request.SecretValue) < 8 {
		return SecretImportResult{}, errors.New("secret_value is too short for vault import")
	}
	key, fingerprint, err := deriveVaultKey(request.MasterKeyEnv)
	if err != nil {
		return SecretImportResult{}, err
	}
	nonce := make([]byte, 12)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return SecretImportResult{}, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return SecretImportResult{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return SecretImportResult{}, err
	}
	now := time.Now().UTC()
	valueDigest := digestStrings("vault_value", request.SecretValue)
	secretID := stableID("secret", request.Kind, request.Provider, request.Chain, strings.ToLower(request.Address), request.Label, valueDigest)
	envelope := VaultSecretEnvelope{ID: secretID, CreatedAt: now, UpdatedAt: now, Label: request.Label, Kind: request.Kind, Provider: request.Provider, Chain: request.Chain, Address: request.Address, Status: request.Status, CiphertextBase64: base64.StdEncoding.EncodeToString(gcm.Seal(nil, nonce, []byte(request.SecretValue), vaultAAD(secretID, request.Kind))), NonceBase64: base64.StdEncoding.EncodeToString(nonce), KeyFingerprintSHA256: fingerprint, ValueFingerprintSHA256: valueDigest, Notes: request.Notes}
	s.mu.Lock()
	defer s.mu.Unlock()
	document, err := s.loadVaultLocked()
	if err != nil {
		return SecretImportResult{}, err
	}
	idx := findVaultSecretIndex(document.Secrets, envelope.ID)
	if idx >= 0 {
		envelope.CreatedAt = document.Secrets[idx].CreatedAt
		document.Secrets[idx] = envelope
	} else {
		document.Secrets = append([]VaultSecretEnvelope{envelope}, document.Secrets...)
	}
	document.UpdatedAt = now
	if err := s.saveVaultLocked(document); err != nil {
		return SecretImportResult{}, err
	}
	inventory := secretEnvelopeInventory(envelope, nil)
	return SecretImportResult{Imported: true, SecretReference: "vault:" + envelope.ID, Inventory: inventory}, nil
}

// SecretInventory returns non-secret env: and vault: secret references used by crypto wallets, exchange accounts, and adapters.
func (s *Store) SecretInventory() ([]SecretInventoryRecord, error) {
	if s == nil {
		return nil, errors.New("crypto store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return nil, err
	}
	workspace.ensure()
	document, err := s.loadVaultLocked()
	if err != nil {
		return nil, err
	}
	bindings := collectSecretBindings(workspace)
	items := make([]SecretInventoryRecord, 0, len(document.Secrets)+len(bindings))
	for _, envelope := range document.Secrets {
		items = append(items, secretEnvelopeInventory(envelope, bindings["vault:"+envelope.ID]))
	}
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		seen[item.Reference] = struct{}{}
	}
	refs := make([]string, 0, len(bindings))
	for ref := range bindings {
		if _, ok := seen[ref]; ok {
			continue
		}
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	for _, ref := range refs {
		if strings.HasPrefix(ref, "env:") {
			name := strings.TrimPrefix(ref, "env:")
			_, present := os.LookupEnv(name)
			status := "missing"
			if present {
				status = "active"
			}
			items = append(items, SecretInventoryRecord{Reference: ref, Source: "env", Status: status, Present: present, BoundTo: bindings[ref]})
			continue
		}
		items = append(items, SecretInventoryRecord{Reference: ref, Source: "unknown", Status: "missing", Present: false, BoundTo: bindings[ref]})
	}
	sort.SliceStable(items, func(i int, j int) bool {
		if items[i].Source != items[j].Source {
			return items[i].Source < items[j].Source
		}
		return items[i].Reference < items[j].Reference
	})
	return items, nil
}

// DeleteVaultSecret removes one encrypted vault entry by secret ID or vault: reference.
func (s *Store) DeleteVaultSecret(id string) (bool, error) {
	if s == nil {
		return false, errors.New("crypto store is disabled")
	}
	id = strings.TrimSpace(strings.TrimPrefix(id, "vault:"))
	if id == "" {
		return false, errors.New("secret id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	document, err := s.loadVaultLocked()
	if err != nil {
		return false, err
	}
	filtered := document.Secrets[:0]
	deleted := false
	for _, secret := range document.Secrets {
		if secret.ID == id {
			deleted = true
			continue
		}
		filtered = append(filtered, secret)
	}
	if !deleted {
		return false, nil
	}
	document.Secrets = filtered
	document.UpdatedAt = time.Now().UTC()
	if err := s.saveVaultLocked(document); err != nil {
		return false, err
	}
	return true, nil
}

// RecordStrategyExecutionEvent appends one bounded strategy execution event and returns the updated report.
func (s *Store) RecordStrategyExecutionEvent(event StrategyExecutionEvent) (StrategyExecutionReport, error) {
	if s == nil {
		return StrategyExecutionReport{}, errors.New("crypto store is disabled")
	}
	if containsRawSecret(event.Note) {
		return StrategyExecutionReport{}, errors.New("strategy execution events must not contain raw secrets")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return StrategyExecutionReport{}, err
	}
	workspace.ensure()
	now := time.Now().UTC()
	event = normalizeStrategyExecutionEvent(event, now)
	if event.ApplicationID == "" {
		return StrategyExecutionReport{}, errors.New("application_id is required")
	}
	if !strategyApplicationExists(workspace.StrategyApplications, event.ApplicationID) {
		return StrategyExecutionReport{}, fmt.Errorf("strategy application %q not found", event.ApplicationID)
	}
	workspace.StrategyEvents = append([]StrategyExecutionEvent{event}, workspace.StrategyEvents...)
	if len(workspace.StrategyEvents) > 5000 {
		workspace.StrategyEvents = workspace.StrategyEvents[:5000]
	}
	workspace.UpdatedAt = now
	if err := s.saveLocked(workspace); err != nil {
		return StrategyExecutionReport{}, err
	}
	return buildStrategyExecutionReport(workspace.StrategyEvents, event.ApplicationID), nil
}

// StrategyExecutionReports summarizes strategy execution events for all or one application ID.
func (s *Store) StrategyExecutionReports(applicationID string) ([]StrategyExecutionReport, error) {
	if s == nil {
		return nil, errors.New("crypto store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return nil, err
	}
	workspace.ensure()
	applicationID = strings.TrimSpace(applicationID)
	if applicationID != "" {
		return []StrategyExecutionReport{buildStrategyExecutionReport(workspace.StrategyEvents, applicationID)}, nil
	}
	ids := map[string]struct{}{}
	for _, app := range workspace.StrategyApplications {
		ids[app.ID] = struct{}{}
	}
	for _, event := range workspace.StrategyEvents {
		ids[event.ApplicationID] = struct{}{}
	}
	out := make([]StrategyExecutionReport, 0, len(ids))
	for id := range ids {
		out = append(out, buildStrategyExecutionReport(workspace.StrategyEvents, id))
	}
	sort.SliceStable(out, func(i int, j int) bool { return out[i].ApplicationID < out[j].ApplicationID })
	return out, nil
}

// SecretVaultPolicy returns the non-secret local custody policy exposed by the API and WebUI.
func SecretVaultPolicy() map[string]any {
	return map[string]any{
		"master_key_env_default":       DefaultVaultMasterKeyEnv,
		"store_confirmation_phrase":    SecretStorePhrase,
		"accepted_references":          []string{"env:NAME", "vault:secret_id"},
		"secret_kinds":                 []string{SecretKindExchangeAPIKey, SecretKindExchangeAPISecret, SecretKindExchangePassphrase, SecretKindWalletPrivateKey, SecretKindWalletSeedPhrase, SecretKindAdapterBearerToken},
		"never_returned_to_browser":    []string{"plaintext secret values", "ciphertext envelopes", "master keys"},
		"local_file_security_boundary": "Vault entries are AES-256-GCM encrypted with a deployment-owned key from an environment variable. The WebUI may import a secret only after STORE confirmation; the API returns only vault: references and fingerprints.",
	}
}

func normalizeSecretImportRequest(request SecretImportRequest) SecretImportRequest {
	request.Label = bounded(request.Label, 120)
	request.Kind = normalizeSecretKind(request.Kind)
	request.Provider = normalizeProvider(request.Provider)
	request.Chain = normalizeToken(request.Chain)
	request.Address = bounded(strings.TrimSpace(request.Address), 180)
	request.MasterKeyEnv = strings.TrimSpace(request.MasterKeyEnv)
	if request.MasterKeyEnv == "" {
		request.MasterKeyEnv = DefaultVaultMasterKeyEnv
	}
	request.ConfirmationPhrase = strings.TrimSpace(request.ConfirmationPhrase)
	request.Status = normalizeStatus(request.Status)
	request.Notes = bounded(request.Notes, 500)
	return request
}

func normalizeSecretKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case SecretKindExchangeAPIKey, SecretKindExchangeAPISecret, SecretKindExchangePassphrase, SecretKindWalletPrivateKey, SecretKindWalletSeedPhrase, SecretKindAdapterBearerToken:
		return strings.ToLower(strings.TrimSpace(kind))
	default:
		return SecretKindExchangeAPISecret
	}
}

func deriveVaultKey(masterKeyEnv string) ([]byte, string, error) {
	masterKeyEnv = strings.TrimSpace(masterKeyEnv)
	if masterKeyEnv == "" {
		masterKeyEnv = DefaultVaultMasterKeyEnv
	}
	value := os.Getenv(masterKeyEnv)
	if len(value) < 32 {
		return nil, "", fmt.Errorf("%s must contain at least 32 bytes before encrypted crypto vault import", masterKeyEnv)
	}
	digest := sha256.Sum256([]byte(value))
	fingerprintDigest := sha256.Sum256([]byte("manax-vault-key\x00" + value))
	return digest[:], hex.EncodeToString(fingerprintDigest[:16]), nil
}

func vaultAAD(id string, kind string) []byte {
	return []byte("manax-crypto-vault\x00" + id + "\x00" + kind)
}

func (s *Store) vaultPathLocked() string {
	base := strings.TrimSuffix(s.path, filepath.Ext(s.path))
	if base == "" {
		base = s.path
	}
	return base + ".secrets.vault.json"
}

func (s *Store) loadVaultLocked() (VaultDocument, error) {
	path := s.vaultPathLocked()
	data, err := os.ReadFile(filepath.Clean(path))
	if os.IsNotExist(err) {
		document := VaultDocument{}
		document.ensure()
		return document, nil
	}
	if err != nil {
		return VaultDocument{}, err
	}
	var document VaultDocument
	if err := json.Unmarshal(data, &document); err != nil {
		return VaultDocument{}, err
	}
	document.ensure()
	return document, nil
}

func (s *Store) saveVaultLocked(document VaultDocument) error {
	document.ensure()
	document.UpdatedAt = time.Now().UTC()
	path := s.vaultPathLocked()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (d *VaultDocument) ensure() {
	now := time.Now().UTC()
	if d.Version == 0 {
		d.Version = 1
	}
	if d.CreatedAt.IsZero() {
		d.CreatedAt = now
	}
	if d.UpdatedAt.IsZero() {
		d.UpdatedAt = d.CreatedAt
	}
	if d.Secrets == nil {
		d.Secrets = []VaultSecretEnvelope{}
	}
}

func findVaultSecretIndex(secrets []VaultSecretEnvelope, id string) int {
	for index := range secrets {
		if secrets[index].ID == id {
			return index
		}
	}
	return -1
}

func secretEnvelopeInventory(envelope VaultSecretEnvelope, bindings []string) SecretInventoryRecord {
	return SecretInventoryRecord{Reference: "vault:" + envelope.ID, Source: "vault", Kind: envelope.Kind, Label: envelope.Label, Provider: envelope.Provider, Chain: envelope.Chain, Address: envelope.Address, Status: envelope.Status, Present: envelope.CiphertextBase64 != "" && envelope.NonceBase64 != "", BoundTo: append([]string{}, bindings...), KeyFingerprintSHA256: envelope.KeyFingerprintSHA256, ValueFingerprintSHA256: envelope.ValueFingerprintSHA256, Notes: envelope.Notes}
}

func collectSecretBindings(workspace Workspace) map[string][]string {
	bindings := map[string][]string{}
	add := func(ref string, target string) {
		ref = strings.TrimSpace(ref)
		if ref == "" {
			return
		}
		bindings[ref] = append(bindings[ref], target)
	}
	for _, wallet := range workspace.Wallets {
		add(wallet.SecretReference, "wallet:"+wallet.ID)
		add(wallet.SessionReference, "wallet_session:"+wallet.ID)
	}
	for _, account := range workspace.ExchangeAccounts {
		add(account.APIKeyReference, "exchange_api_key:"+account.ID)
		add(account.SecretReference, "exchange_api_secret:"+account.ID)
		add(account.PassphraseReference, "exchange_passphrase:"+account.ID)
	}
	for _, action := range workspace.Actions {
		add(action.AuthReference, "crypto_action:"+action.ID)
	}
	for _, app := range workspace.StrategyApplications {
		add(app.AuthReference, "strategy_application:"+app.ID)
	}
	for ref := range bindings {
		sort.Strings(bindings[ref])
	}
	return bindings
}

func normalizeStrategyExecutionEvent(event StrategyExecutionEvent, now time.Time) StrategyExecutionEvent {
	event.ID = strings.TrimSpace(event.ID)
	event.ApplicationID = strings.TrimSpace(event.ApplicationID)
	event.EventKind = normalizeExecutionEventKind(event.EventKind)
	event.Provider = normalizeProvider(event.Provider)
	event.Asset = normalizeAsset(event.Asset)
	event.QuoteAsset = normalizeAsset(event.QuoteAsset)
	event.ActionKind = strings.ToLower(strings.TrimSpace(event.ActionKind))
	if event.ActionKind != "" && !actionSupported(event.ActionKind) {
		event.ActionKind = "note"
	}
	event.Amount = bounded(strings.TrimSpace(event.Amount), 80)
	event.Price = bounded(strings.TrimSpace(event.Price), 80)
	event.Fee = bounded(strings.TrimSpace(event.Fee), 80)
	event.PNLDelta = bounded(strings.TrimSpace(event.PNLDelta), 80)
	event.Status = normalizeExecutionStatus(event.Status)
	event.Source = bounded(event.Source, 80)
	event.Note = bounded(event.Note, 500)
	if event.ID == "" {
		event.ID = stableID("strategy_event", event.ApplicationID, event.EventKind, event.Provider, event.Asset, event.Amount, event.PNLDelta, now.Format(time.RFC3339Nano))
	}
	if event.CreatedAt.IsZero() {
		event.CreatedAt = now
	}
	return event
}

func normalizeExecutionEventKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "planned_order", "submitted_order", "fill", "cancel", "pnl_update", "rebalance", "note":
		return strings.ToLower(strings.TrimSpace(kind))
	default:
		return "note"
	}
}

func normalizeExecutionStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "planned", "submitted", "filled", "failed", "rejected", "canceled", "note":
		return strings.ToLower(strings.TrimSpace(status))
	default:
		return "note"
	}
}

func strategyApplicationExists(applications []StrategyApplicationRecord, id string) bool {
	id = strings.TrimSpace(id)
	for _, application := range applications {
		if application.ID == id {
			return true
		}
	}
	return false
}

func buildStrategyExecutionReport(events []StrategyExecutionEvent, applicationID string) StrategyExecutionReport {
	report := StrategyExecutionReport{ApplicationID: strings.TrimSpace(applicationID), ByStatus: map[string]int{}, ByAction: map[string]int{}, Events: []StrategyExecutionEvent{}}
	pnl := int64(0)
	for _, event := range events {
		if event.ApplicationID != report.ApplicationID {
			continue
		}
		report.EventCount++
		report.ByStatus[event.Status]++
		if event.ActionKind != "" {
			report.ByAction[event.ActionKind]++
		}
		if len(report.Events) < 100 {
			report.Events = append(report.Events, event)
		}
		if cents, ok := parseSignedDecimalScaled(event.PNLDelta, 10000); ok {
			pnl += cents
		}
	}
	report.ApproximatePNLDelta = formatScaledDecimal(pnl, 10000)
	return report
}

func parseSignedDecimalScaled(value string, scale int64) (int64, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	sign := int64(1)
	if strings.HasPrefix(value, "-") {
		sign = -1
		value = strings.TrimPrefix(value, "-")
	} else if strings.HasPrefix(value, "+") {
		value = strings.TrimPrefix(value, "+")
	}
	parts := strings.Split(value, ".")
	if len(parts) > 2 || parts[0] == "" {
		return 0, false
	}
	whole := int64(0)
	for _, ch := range parts[0] {
		if ch < '0' || ch > '9' {
			return 0, false
		}
		whole = whole*10 + int64(ch-'0')
	}
	frac := int64(0)
	if len(parts) == 2 {
		factor := scale / 10
		for _, ch := range parts[1] {
			if ch < '0' || ch > '9' || factor == 0 {
				break
			}
			frac += int64(ch-'0') * factor
			factor /= 10
		}
	}
	return sign * (whole*scale + frac), true
}

func formatScaledDecimal(value int64, scale int64) string {
	sign := ""
	if value < 0 {
		sign = "-"
		value = -value
	}
	whole := value / scale
	frac := value % scale
	return fmt.Sprintf("%s%d.%04d", sign, whole, frac)
}
