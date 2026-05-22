package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"manax/agent-stack/internal/cryptoops"
)

// serveFinanceGovernancePage renders strict payment, wallet-simulation, and reconciliation controls.
func (h Handler) serveFinanceGovernancePage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, financeGovernanceTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// servePaymentProviderExecutionPlanAPI returns a strict no-secret payment-provider adapter readiness plan.
func (h Handler) servePaymentProviderExecutionPlanAPI(writer http.ResponseWriter, request *http.Request) {
	switch request.Method {
	case http.MethodGet:
		plan := cryptoops.BuildPaymentProviderExecutionPlan(paymentPlanRequestFromQuery(request), time.Now().UTC())
		writeJSON(writer, http.StatusOK, map[string]any{"payment_provider_execution_plan": plan})
	case http.MethodPost:
		var body cryptoops.PaymentProviderExecutionPlanRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_payment_provider_execution_plan_json"})
			return
		}
		plan := cryptoops.BuildPaymentProviderExecutionPlan(body, time.Now().UTC())
		status := http.StatusOK
		if !plan.ReadyForAdapterHandoff {
			status = http.StatusUnprocessableEntity
		}
		h.emit(request, "payment_provider_execution_plan", status, "provider="+plan.Provider+" ready="+strconv.FormatBool(plan.ReadyForAdapterHandoff))
		writeJSON(writer, status, map[string]any{"payment_provider_execution_plan": plan})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveFinancialOperationDrilldownAPI returns command-to-reconciliation evidence for one financial ledger row.
func (h Handler) serveFinancialOperationDrilldownAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	workspace, err := h.cryptoStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	report := cryptoops.BuildFinancialOperationDrilldown(workspace, request.URL.Query().Get("id"), time.Now().UTC())
	status := http.StatusOK
	if cryptoFindingHasBlocker(report.Findings) {
		status = http.StatusNotFound
	}
	writeJSON(writer, status, map[string]any{"financial_operation_drilldown": report})
}

// serveCryptoPortfolioCashFlowsAPI records or lists no-secret external portfolio cash-flow rows.
func (h Handler) serveCryptoPortfolioCashFlowsAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		workspace, err := h.cryptoStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"portfolio_cash_flows": filterPortfolioCashFlows(workspace.PortfolioCashFlows, portfolioReconciliationRequestFromQuery(request))})
	case http.MethodPost:
		var body cryptoops.PortfolioCashFlowRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_portfolio_cashflow_json"})
			return
		}
		result, err := h.cryptoStore.RecordPortfolioCashFlow(body)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		status := http.StatusOK
		if !result.Allowed {
			status = http.StatusUnprocessableEntity
		}
		h.emit(request, "crypto_portfolio_cashflow", status, "flow="+result.Record.FlowType+" asset="+result.Record.Asset+" dry_run="+strconv.FormatBool(result.DryRun))
		writeJSON(writer, status, map[string]any{"portfolio_cash_flow": result})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveCryptoPortfolioLedgerReconciliationAPI returns an external-cash-flow-aware portfolio reconciliation report.
func (h Handler) serveCryptoPortfolioLedgerReconciliationAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report, err := h.cryptoStore.BuildPortfolioLedgerReconciliationReport(portfolioReconciliationRequestFromQuery(request))
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"portfolio_ledger_reconciliation": report})
}

// serveCryptoWalletSimulationAPI returns a no-secret wallet transaction simulation and external-signer readiness report.
func (h Handler) serveCryptoWalletSimulationAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body cryptoops.WalletTransactionSimulationRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_wallet_simulation_json"})
		return
	}
	workspace, err := h.cryptoStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	result := cryptoops.BuildWalletTransactionSimulation(workspace, body, time.Now().UTC())
	status := http.StatusOK
	if cryptoFindingHasBlocker(result.Findings) {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "crypto_wallet_simulation", status, "simulation="+result.SimulationID+" allowed="+strconv.FormatBool(result.Allowed))
	writeJSON(writer, status, map[string]any{"wallet_simulation": result})
}

func paymentPlanRequestFromQuery(request *http.Request) cryptoops.PaymentProviderExecutionPlanRequest {
	query := request.URL.Query()
	return cryptoops.PaymentProviderExecutionPlanRequest{Provider: query.Get("provider"), OperationType: query.Get("operation_type"), MerchantCategory: query.Get("merchant_category"), Country: query.Get("country"), Amount: query.Get("amount"), Currency: query.Get("currency"), Recurrence: query.Get("recurrence"), Counterparty: query.Get("counterparty")}
}

func portfolioReconciliationRequestFromQuery(request *http.Request) cryptoops.PortfolioLedgerReconciliationRequest {
	query := request.URL.Query()
	return cryptoops.PortfolioLedgerReconciliationRequest{Provider: query.Get("provider"), ExchangeAccountID: query.Get("exchange_account_id"), WalletID: query.Get("wallet_id"), Asset: query.Get("asset"), QuoteAsset: query.Get("quote_asset"), DriftTolerance: query.Get("drift_tolerance"), IncludeRows: query.Get("include_rows") == "true"}
}

func filterPortfolioCashFlows(rows []cryptoops.PortfolioCashFlowRecord, filter cryptoops.PortfolioLedgerReconciliationRequest) []cryptoops.PortfolioCashFlowRecord {
	out := make([]cryptoops.PortfolioCashFlowRecord, 0, len(rows))
	for _, row := range rows {
		if filter.Provider != "" && row.Provider != filter.Provider {
			continue
		}
		if filter.ExchangeAccountID != "" && row.ExchangeAccountID != filter.ExchangeAccountID {
			continue
		}
		if filter.WalletID != "" && row.WalletID != filter.WalletID {
			continue
		}
		if filter.Asset != "" && row.Asset != strings.ToUpper(strings.TrimSpace(filter.Asset)) {
			continue
		}
		out = append(out, row)
	}
	return out
}

// financeGovernanceTemplate exposes provider-plan, operation-drilldown, cash-flow, reconciliation, and wallet-simulation controls.
const financeGovernanceTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script><title>{{.Title}} finance governance</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/finance/governance">Finance governance</a><a href="/manax/crypto/readiness">Trading readiness</a><a href="/manax/media">Media</a><a href="/manax/coverage">Coverage</a><a href="/manax/logs">Logs</a><a href="/manax/sign-out">Sign out</a></nav><main><h1>Finance, wallet, and portfolio governance</h1><p class="muted">Strict no-secret controls for payment-provider adapter planning, command-to-reconciliation drill-down, external portfolio cash flows, wallet transaction simulation, and portfolio ledger reconciliation. This page does not submit live payments, remittances, exchange orders, gambling/adult/casino payments, or blockchain transactions.</p><section class="grid" id="gov-summary"></section><section class="card wide"><h2>Payment provider execution plan</h2><div class="toolbar"><input id="pay-provider" placeholder="stripe, paypal, wise"><select id="pay-op"><option value="purchase">purchase</option><option value="remittance">remittance</option><option value="recurring_payment">recurring_payment</option></select><input id="pay-category" placeholder="tickets, ecommerce, adult, gambling"><input id="pay-country" placeholder="country"><input id="pay-amount" placeholder="amount"><input id="pay-currency" placeholder="currency"><input id="pay-recurrence" placeholder="once/monthly/provider_managed"><button id="pay-plan" type="button">Build plan</button></div><pre id="pay-plan-out">Idle.</pre></section><section class="card wide"><h2>Financial operation drill-down</h2><div class="toolbar"><input id="drill-id" placeholder="financial operation id"><button id="drill-load" type="button">Load drill-down</button></div><pre id="drill-out">Idle.</pre></section><section class="card wide"><h2>Portfolio cash-flow record</h2><form id="cashflow-form" class="toolbar"><select id="flow-type"><option value="deposit">deposit</option><option value="withdrawal">withdrawal</option><option value="transfer_in">transfer_in</option><option value="transfer_out">transfer_out</option><option value="staking_reward">staking_reward</option><option value="airdrop">airdrop</option><option value="rebate">rebate</option><option value="fee_adjustment">fee_adjustment</option></select><input id="flow-provider" placeholder="provider"><input id="flow-account" placeholder="exchange account"><input id="flow-wallet" placeholder="wallet id"><input id="flow-chain" placeholder="chain"><input id="flow-asset" placeholder="asset"><input id="flow-amount" placeholder="amount"><input id="flow-quote" placeholder="quote asset"><input id="flow-quote-amount" placeholder="quote amount"><input id="flow-counterparty" placeholder="counterparty"><input id="flow-finop" placeholder="financial operation id"><input id="flow-action" placeholder="action id"><input id="flow-scopes" value="portfolio.cashflow.record"><label><input id="flow-terms" type="checkbox"> terms</label><label><input id="flow-confirmed" type="checkbox"> confirmed</label><input id="flow-phrase" placeholder="APPLY"><label><input id="flow-dry" type="checkbox" checked> dry-run</label><button type="submit">Preview / record</button></form><pre id="cashflow-out">Idle.</pre></section><section class="card wide"><h2>Portfolio ledger reconciliation</h2><div class="toolbar"><input id="rec-provider" placeholder="provider"><input id="rec-account" placeholder="exchange account"><input id="rec-wallet" placeholder="wallet id"><input id="rec-asset" placeholder="asset"><input id="rec-quote" placeholder="quote asset"><input id="rec-tolerance" placeholder="drift tolerance"><label><input id="rec-rows" type="checkbox"> include rows</label><button id="rec-load" type="button">Reconcile</button></div><pre id="rec-out">Idle.</pre></section><section class="card wide"><h2>Wallet transaction simulation</h2><form id="wallet-form" class="toolbar"><input id="wallet-id" placeholder="wallet id"><input id="wallet-chain" placeholder="ethereum"><input id="wallet-from" placeholder="from address"><input id="wallet-to" placeholder="to address"><input id="wallet-contract" placeholder="contract"><input id="wallet-method" placeholder="transfer, approve, swap"><input id="wallet-asset" placeholder="asset"><input id="wallet-amount" placeholder="amount"><input id="wallet-native" placeholder="native value"><input id="wallet-spender" placeholder="spender"><input id="wallet-data" placeholder="calldata digest"><input id="wallet-fee" placeholder="max fee"><input id="wallet-slippage" type="number" placeholder="slippage bps"><input id="wallet-scopes" value="wallet.simulate"><label><input id="wallet-terms" type="checkbox"> terms</label><label><input id="wallet-confirmed" type="checkbox"> confirmed</label><input id="wallet-phrase" placeholder="APPLY"><label><input id="wallet-dry" type="checkbox" checked> dry-run</label><button type="submit">Simulate</button></form><pre id="wallet-out">Idle.</pre></section></main><script>
function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}function val(id){return document.getElementById(id).value.trim()}function checked(id){return document.getElementById(id).checked}function csv(id){return val(id).split(',').map(x=>x.trim()).filter(Boolean)}async function jsonFetch(url,opt){const r=await fetch(url,opt);const j=await r.json().catch(()=>({}));if(!r.ok)throw new Error(JSON.stringify(j,null,2));return j}function show(id,x){document.getElementById(id).textContent=typeof x==='string'?x:JSON.stringify(x,null,2)}document.getElementById('pay-plan').onclick=async()=>{try{const p=new URLSearchParams();[['provider','pay-provider'],['operation_type','pay-op'],['merchant_category','pay-category'],['country','pay-country'],['amount','pay-amount'],['currency','pay-currency'],['recurrence','pay-recurrence']].forEach(([k,id])=>{if(val(id))p.set(k,val(id))});show('pay-plan-out',await jsonFetch('/manax/api/finance/provider-execution-plan?'+p.toString()))}catch(e){show('pay-plan-out',String(e))}};document.getElementById('drill-load').onclick=async()=>{try{show('drill-out',await jsonFetch('/manax/api/finance/operation-drilldown?id='+encodeURIComponent(val('drill-id'))))}catch(e){show('drill-out',String(e))}};document.getElementById('cashflow-form').onsubmit=async e=>{e.preventDefault();try{const body={flow_type:val('flow-type'),provider:val('flow-provider'),exchange_account_id:val('flow-account'),wallet_id:val('flow-wallet'),chain:val('flow-chain'),asset:val('flow-asset'),amount:val('flow-amount'),quote_asset:val('flow-quote'),quote_amount:val('flow-quote-amount'),counterparty:val('flow-counterparty'),related_financial_operation_id:val('flow-finop'),related_action_id:val('flow-action'),granted_scopes:csv('flow-scopes'),terms_accepted:checked('flow-terms'),confirmed:checked('flow-confirmed'),confirmation_phrase:val('flow-phrase'),dry_run:checked('flow-dry'),actor:'finance_governance_pwa'};show('cashflow-out',await jsonFetch('/manax/api/crypto/portfolio-cashflows',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}))}catch(err){show('cashflow-out',String(err))}};document.getElementById('rec-load').onclick=async()=>{try{const p=new URLSearchParams();[['provider','rec-provider'],['exchange_account_id','rec-account'],['wallet_id','rec-wallet'],['asset','rec-asset'],['quote_asset','rec-quote'],['drift_tolerance','rec-tolerance']].forEach(([k,id])=>{if(val(id))p.set(k,val(id))});p.set('include_rows',checked('rec-rows')?'true':'false');show('rec-out',await jsonFetch('/manax/api/crypto/portfolio-ledger-reconciliation?'+p.toString()))}catch(e){show('rec-out',String(e))}};document.getElementById('wallet-form').onsubmit=async e=>{e.preventDefault();try{const body={wallet_id:val('wallet-id'),chain:val('wallet-chain'),from_address:val('wallet-from'),to_address:val('wallet-to'),contract_address:val('wallet-contract'),method:val('wallet-method'),asset:val('wallet-asset'),amount:val('wallet-amount'),native_value:val('wallet-native'),spender_address:val('wallet-spender'),data_digest_sha256:val('wallet-data'),max_fee:val('wallet-fee'),slippage_bps:Number(val('wallet-slippage')||0),granted_scopes:csv('wallet-scopes'),terms_accepted:checked('wallet-terms'),confirmed:checked('wallet-confirmed'),confirmation_phrase:val('wallet-phrase'),dry_run:checked('wallet-dry'),actor:'finance_governance_pwa'};show('wallet-out',await jsonFetch('/manax/api/crypto/wallet-simulation',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}))}catch(err){show('wallet-out',String(err))}};document.getElementById('gov-summary').innerHTML='<article class="tile"><strong>Layer</strong><span>layer101 reconciliation/wallet/payment governance</span></article><article class="tile"><strong>Boundary</strong><span>no live execution, no raw keys, no generic gambling/adult/casino payment execution</span></article>';
</script></body></html>`
