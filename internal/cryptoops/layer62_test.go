package cryptoops

import (
	"path/filepath"
	"testing"
	"time"
)

func TestLayer62OrderIntentLifecycleRequiresApplyAndRejectsRawSecrets(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	record := seedPreparedOrderIntent(t, store, time.Now().UTC())
	if _, err := store.UpdateExchangeOrderIntentStatus(ExchangeOrderIntentStatusUpdate{ID: record.ID, Status: ExchangeOrderIntentStatusDisabled, Confirmed: true}); err == nil {
		t.Fatalf("expected APPLY confirmation gate to reject lifecycle update")
	}
	if _, err := store.UpdateExchangeOrderIntentStatus(ExchangeOrderIntentStatusUpdate{ID: record.ID, Status: ExchangeOrderIntentStatusDisabled, Reason: "private key pasted", Confirmed: true, ConfirmationPhrase: ConfirmationPhrase}); err == nil {
		t.Fatalf("expected raw secret lifecycle reason rejection")
	}
	updated, err := store.UpdateExchangeOrderIntentStatus(ExchangeOrderIntentStatusUpdate{ID: record.ID, Status: ExchangeOrderIntentStatusDisabled, Reason: "price moved", Actor: "test", Confirmed: true, ConfirmationPhrase: ConfirmationPhrase})
	if err != nil {
		t.Fatalf("unexpected lifecycle update error: %v", err)
	}
	if updated.Status != ExchangeOrderIntentStatusDisabled || updated.StatusReason != "price moved" || updated.StatusActor != "test" || updated.StatusChangedAt.IsZero() {
		t.Fatalf("unexpected updated record: %+v", updated)
	}
}

func TestLayer62OrderIntentGovernanceFindsStaleAndDuplicatePayloads(t *testing.T) {
	workspace := Workspace{Version: CurrentWorkspaceVersion, CreatedAt: timeNowForTest(), UpdatedAt: timeNowForTest()}
	old := time.Date(2026, 5, 20, 0, 0, 0, 0, time.UTC)
	report := ExchangeOrderIntentReport{Provider: "binance", Symbol: "BTCUSDT", PayloadDigestSHA256: "same"}
	workspace.ExchangeOrderIntents = []ExchangeOrderIntentRecord{
		{ID: "intent_a", CreatedAt: old, UpdatedAt: old, Status: ExchangeOrderIntentStatusPrepared, Report: report},
		{ID: "intent_b", CreatedAt: old.Add(time.Hour), UpdatedAt: old.Add(time.Hour), Status: ExchangeOrderIntentStatusPrepared, Report: report},
	}
	governance := BuildExchangeOrderIntentGovernanceReport(workspace, old.Add(48*time.Hour))
	if governance.Total != 2 || governance.StalePrepared != 2 {
		t.Fatalf("unexpected governance totals: %+v", governance)
	}
	if len(governance.DuplicatePayloadDigests["same"]) != 2 {
		t.Fatalf("expected duplicate payload digest, got %+v", governance.DuplicatePayloadDigests)
	}
	if governance.ByStatus[ExchangeOrderIntentStatusPrepared] != 2 || governance.ByProvider["binance"] != 2 || governance.BySymbol["BTCUSDT"] != 2 {
		t.Fatalf("unexpected governance counters: %+v", governance)
	}
}

func TestLayer62DeleteOrderIntentRemovesOnlyRequestedRecord(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	record := seedPreparedOrderIntent(t, store, time.Now().UTC())
	deleted, err := store.DeleteExchangeOrderIntent(record.ID)
	if err != nil || !deleted {
		t.Fatalf("expected delete=true, err=%v deleted=%v", err, deleted)
	}
	workspace, err := store.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(workspace.ExchangeOrderIntents) != 0 {
		t.Fatalf("expected empty order-intent ledger, got %+v", workspace.ExchangeOrderIntents)
	}
}

func seedPreparedOrderIntent(t *testing.T, store *Store, now time.Time) ExchangeOrderIntentRecord {
	t.Helper()
	account, err := store.UpsertExchangeAccount(ExchangeAccount{Provider: "binance", Label: "Primary", APIKeyReference: "env:BINANCE_KEY", SecretReference: "env:BINANCE_SECRET", Permissions: []string{"exchange.trade"}, TermsAccepted: true, Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertAllowlistEntry(AllowlistEntry{Kind: AllowlistKindProvider, Provider: "binance", Label: "Binance", OperationKinds: []string{ActionBuy}, Status: "active"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertRiskLimit(RiskLimit{Label: "BTC cap", Provider: "binance", ActionKind: ActionBuy, Asset: "BTC", MaxAmount: "0.2", MaxSlippageBps: 100, Status: "active"}); err != nil {
		t.Fatal(err)
	}
	report, record, err := store.PlanExchangeOrderIntent(ExchangeOrderIntentRequest{ExchangeAccountID: account.ID, ActionKind: ActionBuy, Symbol: "BTCUSDT", BaseAsset: "BTC", QuoteAsset: "USDT", Amount: "0.05", OrderType: "limit", LimitPrice: "65000", MaxSlippageBps: 50, GrantedScopes: []string{"exchange.trade", "risk.manage"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, Actor: "test"})
	if err != nil {
		t.Fatalf("failed to seed order intent: %v report=%+v", err, report)
	}
	if record == nil {
		t.Fatalf("seeded order intent was not persisted")
	}
	if !now.IsZero() {
		workspace, err := store.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		for index := range workspace.ExchangeOrderIntents {
			workspace.ExchangeOrderIntents[index].CreatedAt = now
			workspace.ExchangeOrderIntents[index].UpdatedAt = now
		}
		store.mu.Lock()
		if err := store.saveLocked(workspace); err != nil {
			store.mu.Unlock()
			t.Fatal(err)
		}
		store.mu.Unlock()
	}
	return *record
}
