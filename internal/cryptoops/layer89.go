package cryptoops

// latestLiveOrderStates returns the newest observed lifecycle state for each execution id.
//
// The reconciliation ledger is persisted newest-first. Earlier implementations overwrote the
// first observation while iterating, which could demote a canceled or filled order back to an older
// open state and then falsely trip auto-trading open-order, stale-order, or reconciliation gates.
func latestLiveOrderStates(records []LiveExchangeOrderReconciliationRecord) map[string]string {
	states := make(map[string]string, len(records))
	for _, record := range records {
		if record.ExecutionID == "" || record.StatusSnapshot.State == "" {
			continue
		}
		if _, seen := states[record.ExecutionID]; seen {
			continue
		}
		states[record.ExecutionID] = record.StatusSnapshot.State
	}
	return states
}
