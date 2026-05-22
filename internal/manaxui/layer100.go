package manaxui

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"manax/agent-stack/internal/cryptoops"
)

// serveFinancialPage renders the unified financial operations ledger and payment-provider registry.
func (h Handler) serveFinancialPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, financialTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// servePaymentServicesAPI returns the operator-review payment provider registry used by the finance page.
func (h Handler) servePaymentServicesAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"payment_services": cryptoops.PaymentServiceRegistry()})
}

// serveFinancialOperationsAPI records or lists no-secret payment, remittance, subscription, crypto, and staking ledger rows.
func (h Handler) serveFinancialOperationsAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		report, err := h.cryptoStore.BuildFinancialLedgerReport(financialLedgerRequestFromQuery(request))
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"financial_ledger": report})
	case http.MethodPost:
		var body cryptoops.FinancialOperationRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_financial_operation_json"})
			return
		}
		result, err := h.cryptoStore.RecordFinancialOperation(body)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		status := http.StatusOK
		if !result.Allowed {
			status = http.StatusUnprocessableEntity
		}
		h.emit(request, "financial_operation_record", status, "type="+result.Record.OperationType+" provider="+result.Record.Provider+" dry_run="+strconv.FormatBool(result.DryRun))
		writeJSON(writer, status, map[string]any{"financial_operation": result})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveFinancialExportAPI streams the filtered financial ledger as CSV or SpreadsheetML XML.
func (h Handler) serveFinancialExportAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	queryRequest := financialLedgerRequestFromQuery(request)
	queryRequest.Page = 1
	queryRequest.PageSize = 500
	report, err := h.cryptoStore.BuildFinancialLedgerReport(queryRequest)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	format := strings.ToLower(strings.TrimSpace(request.URL.Query().Get("format")))
	if format == "excel" || format == "xml" || format == "xls" {
		writer.Header().Set("Content-Type", "application/vnd.ms-excel; charset=utf-8")
		writer.Header().Set("Content-Disposition", `attachment; filename="manax-financial-ledger.xml"`)
		_, _ = writer.Write(cryptoops.ExportFinancialLedgerExcelXML(report))
		return
	}
	data, err := cryptoops.ExportFinancialLedgerCSV(report)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writer.Header().Set("Content-Type", "text/csv; charset=utf-8")
	writer.Header().Set("Content-Disposition", `attachment; filename="manax-financial-ledger.csv"`)
	_, _ = writer.Write(data)
}

// serveCryptoProviderFixtureContractsAPI validates exchange-specific recorded fill-normalization contracts.
func (h Handler) serveCryptoProviderFixtureContractsAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var fixtures []cryptoops.ProviderFillNormalizationFixture
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 8<<20)).Decode(&fixtures); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_provider_fixture_contract_json"})
		return
	}
	report := cryptoops.ValidateProviderFillNormalizationFixtures(fixtures, time.Now().UTC())
	status := http.StatusOK
	if !report.Passed {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "crypto_provider_fixture_contracts", status, "passed="+strconv.FormatBool(report.Passed)+" total="+strconv.Itoa(report.Summary["total"]))
	writeJSON(writer, status, map[string]any{"provider_fixture_contracts": report})
}

// serveCryptoSandboxProbeAPI runs or previews a deployment-owned provider sandbox probe command.
func (h Handler) serveCryptoSandboxProbeAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body cryptoops.ProviderSandboxProbeRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_provider_sandbox_probe_json"})
		return
	}
	result := cryptoops.RunProviderSandboxProbe(context.Background(), body, time.Now().UTC())
	status := http.StatusOK
	if cryptoFindingHasBlocker(result.Findings) {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "crypto_provider_sandbox_probe", status, "provider="+result.Provider+" dry_run="+strconv.FormatBool(result.DryRun))
	writeJSON(writer, status, map[string]any{"sandbox_probe": result})
}

// serveCryptoReadinessWizardAPI returns the ordered metadata-to-auto-trading readiness gate report.
func (h Handler) serveCryptoReadinessWizardAPI(writer http.ResponseWriter, request *http.Request) {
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
	report := cryptoops.BuildTradingReadinessWizardReport(workspace, request.URL.Query().Get("provider"), time.Now().UTC())
	writeJSON(writer, http.StatusOK, map[string]any{"readiness_wizard": report})
}

func financialLedgerRequestFromQuery(request *http.Request) cryptoops.FinancialLedgerRequest {
	query := request.URL.Query()
	page, _ := strconv.Atoi(query.Get("page"))
	pageSize, _ := strconv.Atoi(query.Get("page_size"))
	return cryptoops.FinancialLedgerRequest{Provider: query.Get("provider"), OperationType: query.Get("operation_type"), MerchantCategory: query.Get("merchant_category"), Currency: query.Get("currency"), Search: query.Get("q"), Page: page, PageSize: pageSize}
}

func cryptoFindingHasBlocker(findings []cryptoops.PolicyFinding) bool {
	for _, finding := range findings {
		if finding.Severity == "blocker" {
			return true
		}
	}
	return false
}

// financialTemplate exposes payment-provider registry, financial ledger pagination, and export controls.
const financialTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script><title>{{.Title}} finance</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/finance/governance">Finance governance</a><a href="/manax/tickets">Tickets</a><a href="/manax/media">Media</a><a href="/manax/coverage">Coverage</a><a href="/manax/logs">Logs</a><a href="/manax/sign-out">Sign out</a></nav><main><h1>Financial operations ledger</h1><p class="muted">No-secret ledger for payment, remittance, recurring billing, crypto trade, staking, and exchange-operation audit rows. This page records and exports governed operation metadata; it does not submit card payments, remittances, gambling/adult/casino payments, exchange orders, or blockchain transactions.</p><section class="grid" id="finance-summary"></section><section id="finance-error" class="error"></section><section class="card wide"><h2>Payment service registry</h2><p class="muted">Registry seeded from the operator payment-provider table. Every provider remains <code>manual_review</code> until current terms, KYC, country support, restricted merchant category policy, payouts, and refund/chargeback handling are checked for the concrete deployment.</p><button id="services-refresh" type="button">Refresh services</button><div id="services-list" class="grid"></div></section><section class="card wide"><h2>Record / preview financial operation</h2><form id="finance-form" class="toolbar"><label>Type<select id="fin-type"><option value="purchase">purchase</option><option value="remittance">remittance</option><option value="recurring_payment">recurring_payment</option><option value="crypto_trade">crypto_trade</option><option value="crypto_staking">crypto_staking</option><option value="crypto_swap">crypto_swap</option></select></label><label>Provider<input id="fin-provider" placeholder="stripe, paypal, wise, binance"></label><label>Category<input id="fin-category" placeholder="tickets, ecommerce, adult, gambling, SaaS"></label><label>Counterparty<input id="fin-counterparty" placeholder="merchant or recipient label"></label><label>Amount<input id="fin-amount" placeholder="100.00"></label><label>Currency<input id="fin-currency" placeholder="EUR, USD, USDT, BTC"></label><label>Asset<input id="fin-asset" placeholder="optional asset"></label><label>Quote<input id="fin-quote" placeholder="optional quote"></label><label>Recurrence<select id="fin-recurrence"><option value="once">once</option><option value="monthly">monthly</option><option value="weekly">weekly</option><option value="daily">daily</option><option value="yearly">yearly</option><option value="provider_managed">provider_managed</option></select></label><label>Due at<input id="fin-due" type="datetime-local"></label><label>User command<textarea id="fin-command" rows="2" placeholder="instruction that caused this operation"></textarea></label><label>External reference<input id="fin-external" placeholder="optional, digested only"></label><label>Outcome<textarea id="fin-outcome" rows="2" placeholder="optional completed-operation summary"></textarea></label><label>Scopes<input id="fin-scopes" value="payment.record" placeholder="payment.record,payment.remittance"></label><label><input id="fin-terms" type="checkbox"> terms accepted</label><label><input id="fin-confirmed" type="checkbox"> confirmed</label><label>Phrase<input id="fin-phrase" placeholder="APPLY"></label><label><input id="fin-dry" type="checkbox" checked> dry-run preview</label><button type="submit">Preview / record</button></form><pre id="finance-result">Idle.</pre></section><section class="card wide"><h2>Ledger table</h2><div class="toolbar"><input id="fin-filter-provider" placeholder="provider"><input id="fin-filter-type" placeholder="operation type"><input id="fin-filter-category" placeholder="category"><input id="fin-filter-currency" placeholder="currency"><input id="fin-filter-q" placeholder="search"><input id="fin-page" type="number" min="1" value="1"><input id="fin-page-size" type="number" min="1" max="500" value="25"><button id="ledger-refresh" type="button">Refresh ledger</button><button id="ledger-export-csv" type="button">Export CSV</button><button id="ledger-export-excel" type="button">Export Excel XML</button></div><div style="overflow:auto"><table id="ledger-table"><thead><tr><th>Time</th><th>Status</th><th>Type</th><th>Provider</th><th>Category</th><th>Counterparty</th><th>Amount</th><th>Currency</th><th>User command</th><th>Findings</th></tr></thead><tbody></tbody></table></div><details><summary>Raw ledger JSON</summary><pre id="ledger-raw">Loading...</pre></details></section></main><script>
function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}function card(t,b){return '<article class="tile"><strong>'+esc(t)+'</strong><span>'+b+'</span></article>'}function val(id){return document.getElementById(id).value.trim()}function checked(id){return document.getElementById(id).checked}function csv(v){return val(v).split(',').map(x=>x.trim()).filter(Boolean)}async function jsonFetch(url,opt){const r=await fetch(url,opt);const j=await r.json().catch(()=>({}));if(!r.ok)throw new Error(JSON.stringify(j));return j}function params(){const p=new URLSearchParams();[['provider','fin-filter-provider'],['operation_type','fin-filter-type'],['merchant_category','fin-filter-category'],['currency','fin-filter-currency'],['q','fin-filter-q'],['page','fin-page'],['page_size','fin-page-size']].forEach(([k,id])=>{if(val(id))p.set(k,val(id))});return p}async function loadServices(){const j=await jsonFetch('/manax/api/finance/payment-services');document.getElementById('services-list').innerHTML=(j.payment_services||[]).map(x=>card(x.display_name+' / '+x.policy_status,'<code>'+esc(x.provider)+'</code><br>'+esc(x.regional_availability)+'<br>'+esc(x.individual_eligibility)+'<br><b>API:</b> '+esc(x.api_model)+'<br><b>Payments:</b> '+esc((x.payment_capabilities||[]).join(', '))+'<br><b>Payouts:</b> '+esc((x.payout_capabilities||[]).join(', '))+'<br>'+esc(x.subscription_notes))).join('')}function renderLedger(j){const r=j.financial_ledger||{};const rows=r.rows||[];const s=r.summary||{};document.getElementById('finance-summary').innerHTML=card('Rows',esc(r.total_rows||0))+card('Page',esc(r.page||1)+' / '+esc(r.total_pages||0))+card('By operation',Object.entries(s.by_operation||{}).map(([k,v])=>esc(k)+': '+esc(v)).join('<br>')||'-')+card('Amount by currency',Object.entries(s.amount_by_currency||{}).map(([k,v])=>esc(k)+': '+esc(v)).join('<br>')||'-');document.querySelector('#ledger-table tbody').innerHTML=rows.map(x=>'<tr><td>'+esc(x.created_at||'')+'</td><td>'+esc(x.status||'')+'</td><td>'+esc(x.operation_type||'')+'</td><td>'+esc(x.provider||'')+'</td><td>'+esc(x.merchant_category||'')+'</td><td>'+esc(x.counterparty||'')+'</td><td>'+esc(x.amount||'')+'</td><td>'+esc(x.currency||'')+'</td><td>'+esc(x.user_command_preview||'')+'</td><td>'+esc((x.findings||[]).map(f=>f.severity+':'+f.code).join(', '))+'</td></tr>').join('')||'<tr><td colspan="10">No rows.</td></tr>';document.getElementById('ledger-raw').textContent=JSON.stringify(j,null,2)}async function loadLedger(){try{document.getElementById('finance-error').textContent='';renderLedger(await jsonFetch('/manax/api/finance/operations?'+params().toString()))}catch(e){document.getElementById('finance-error').textContent=String(e)}}document.getElementById('finance-form').onsubmit=async e=>{e.preventDefault();try{const due=val('fin-due');const body={operation_type:val('fin-type'),provider:val('fin-provider'),merchant_category:val('fin-category'),counterparty:val('fin-counterparty'),amount:val('fin-amount'),currency:val('fin-currency'),asset:val('fin-asset'),quote_asset:val('fin-quote'),recurrence:val('fin-recurrence'),due_at:due?new Date(due).toISOString():undefined,user_command:val('fin-command'),external_reference:val('fin-external'),outcome_summary:val('fin-outcome'),granted_scopes:csv('fin-scopes'),terms_accepted:checked('fin-terms'),confirmed:checked('fin-confirmed'),confirmation_phrase:val('fin-phrase'),dry_run:checked('fin-dry'),actor:'finance_pwa'};const j=await jsonFetch('/manax/api/finance/operations',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});document.getElementById('finance-result').textContent=JSON.stringify(j,null,2);await loadLedger()}catch(err){document.getElementById('finance-result').textContent=String(err)}};document.getElementById('services-refresh').onclick=loadServices;document.getElementById('ledger-refresh').onclick=loadLedger;document.getElementById('ledger-export-csv').onclick=()=>{location.href='/manax/api/finance/export?format=csv&'+params().toString()};document.getElementById('ledger-export-excel').onclick=()=>{location.href='/manax/api/finance/export?format=excel&'+params().toString()};['fin-filter-provider','fin-filter-type','fin-filter-category','fin-filter-currency','fin-filter-q','fin-page','fin-page-size'].forEach(id=>document.getElementById(id).oninput=()=>{});loadServices().catch(e=>document.getElementById('finance-error').textContent=String(e));loadLedger();
</script></body></html>`
