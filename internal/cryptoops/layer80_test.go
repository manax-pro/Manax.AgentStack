package cryptoops

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestLayer80AdditionalDirectLiveProvidersAreImplemented(t *testing.T) {
	for _, provider := range []string{"upbit", "bitget", "crypto_com", "bitfinex", "htx", "huobi", "btc_trade_ua", "qutrade"} {
		if !liveProviderImplemented(provider) {
			t.Fatalf("provider %s should be implemented", provider)
		}
	}
}

func TestLayer80BuildsBitgetSignedSpotOrderRequest(t *testing.T) {
	request := layer80BaseRequest("bitget")
	request.EndpointMode = LiveExchangeEndpointProduction
	providerRequest, err := buildLiveProviderRequest("bitget", request, liveExchangeCredentialSet{apiKey: "key", secret: "secret", passphrase: "phrase"}, layer80Now())
	if err != nil {
		t.Fatalf("buildLiveProviderRequest: %v", err)
	}
	if providerRequest.preview.URLHost != "api.bitget.com" || providerRequest.preview.URLPath != "/api/v2/spot/trade/place-order" {
		t.Fatalf("unexpected Bitget endpoint: %+v", providerRequest.preview)
	}
	if providerRequest.headers["ACCESS-KEY"] != "key" || providerRequest.headers["ACCESS-SIGN"] == "" || providerRequest.headers["ACCESS-PASSPHRASE"] != "phrase" {
		t.Fatalf("missing Bitget auth headers: %+v", providerRequest.headers)
	}
	if !strings.Contains(string(providerRequest.body), "clientOid") {
		t.Fatalf("missing clientOid in Bitget body: %s", string(providerRequest.body))
	}
}

func TestLayer80BuildsCryptoComSignedOrderRequest(t *testing.T) {
	request := layer80BaseRequest("crypto_com")
	request.Symbol = "BTC_USDT"
	providerRequest, err := buildLiveProviderRequest("crypto_com", request, liveExchangeCredentialSet{apiKey: "key", secret: "secret"}, layer80Now())
	if err != nil {
		t.Fatalf("buildLiveProviderRequest: %v", err)
	}
	var body map[string]any
	if err := json.Unmarshal(providerRequest.body, &body); err != nil {
		t.Fatalf("body json: %v", err)
	}
	if body["api_key"] != "key" || body["sig"] == "" || body["method"] != "private/create-order" {
		t.Fatalf("unexpected Crypto.com signed body: %+v", body)
	}
}

func TestLayer80BuildsBitfinexSignedOrderRequest(t *testing.T) {
	request := layer80BaseRequest("bitfinex")
	request.Symbol = "tBTCUST"
	request.Side = "sell"
	providerRequest, err := buildLiveProviderRequest("bitfinex", request, liveExchangeCredentialSet{apiKey: "key", secret: "secret"}, layer80Now())
	if err != nil {
		t.Fatalf("buildLiveProviderRequest: %v", err)
	}
	if providerRequest.headers["bfx-apikey"] != "key" || providerRequest.headers["bfx-nonce"] == "" || providerRequest.headers["bfx-signature"] == "" {
		t.Fatalf("missing Bitfinex auth headers: %+v", providerRequest.headers)
	}
	if !strings.Contains(string(providerRequest.body), "-0.01") {
		t.Fatalf("sell amount should be negative for Bitfinex: %s", string(providerRequest.body))
	}
}

func TestLayer80BuildsHTXSignedOrderRequest(t *testing.T) {
	request := layer80BaseRequest("htx")
	request.ProviderAccountID = "123456"
	providerRequest, err := buildLiveProviderRequest("htx", request, liveExchangeCredentialSet{apiKey: "key", secret: "secret"}, layer80Now())
	if err != nil {
		t.Fatalf("buildLiveProviderRequest: %v", err)
	}
	if providerRequest.preview.QueryDigestSHA256 == "" || !strings.Contains(providerRequest.url, "Signature=") {
		t.Fatalf("missing HTX signed query: %s", providerRequest.url)
	}
	if !strings.Contains(string(providerRequest.body), "account-id") {
		t.Fatalf("missing HTX account id body: %s", string(providerRequest.body))
	}
}

func TestLayer80BuildsBTCTradeUAAndQutradeSignedFormRequests(t *testing.T) {
	for _, provider := range []string{"btc_trade_ua", "qutrade"} {
		request := layer80BaseRequest(provider)
		providerRequest, err := buildLiveProviderRequest(provider, request, liveExchangeCredentialSet{apiKey: "key", secret: "secret"}, layer80Now())
		if err != nil {
			t.Fatalf("%s buildLiveProviderRequest: %v", provider, err)
		}
		if providerRequest.preview.BodyDigestSHA256 == "" || len(providerRequest.body) == 0 {
			t.Fatalf("%s missing signed body preview", provider)
		}
		if provider == "btc_trade_ua" && providerRequest.headers["api_sign"] == "" {
			t.Fatalf("missing BTC-Trade UA signature")
		}
		if provider == "qutrade" && providerRequest.headers["API-Sign"] == "" {
			t.Fatalf("missing Qutrade signature")
		}
	}
}

func TestLayer80BuildsGarantexBearerOrderRequestForArchivedContractOnly(t *testing.T) {
	request := layer80BaseRequest("garantex")
	request.Symbol = "usdtrub"
	providerRequest, err := buildLiveProviderRequest("garantex", request, liveExchangeCredentialSet{apiKey: "unused", secret: "jwt-token"}, layer80Now())
	if err != nil {
		t.Fatalf("buildLiveProviderRequest: %v", err)
	}
	if providerRequest.headers["Authorization"] != "Bearer jwt-token" || providerRequest.preview.URLPath != "/api/v2/orders" {
		t.Fatalf("unexpected Garantex request: headers=%+v preview=%+v", providerRequest.headers, providerRequest.preview)
	}
}

func TestLayer80BuildsUpbitJWTOrderRequest(t *testing.T) {
	request := layer80BaseRequest("upbit")
	request.OrderType = "limit"
	request.Symbol = "SGD-BTC"
	providerRequest, err := buildLiveProviderRequest("upbit", request, liveExchangeCredentialSet{apiKey: "key", secret: "secret"}, layer80Now())
	if err != nil {
		t.Fatalf("buildLiveProviderRequest: %v", err)
	}
	jwt := strings.TrimPrefix(providerRequest.headers["Authorization"], "Bearer ")
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		t.Fatalf("expected JWT with three segments, got %q", jwt)
	}
	if _, err := base64.RawURLEncoding.DecodeString(parts[1]); err != nil {
		t.Fatalf("payload is not base64url: %v", err)
	}
}

func TestLayer80LiveEndpointMetadataCoversAdditionalProviders(t *testing.T) {
	for _, provider := range []string{"upbit", "bitget", "crypto_com", "bitfinex", "htx", "btc_trade_ua", "qutrade", "garantex"} {
		host, path := liveEndpointHostPath(provider, LiveExchangeEndpointProduction)
		if host == "deployment-adapter-required" || path == "/" || len(liveProviderHeaderNames(provider)) == 0 {
			t.Fatalf("provider %s has incomplete metadata: host=%s path=%s headers=%v", provider, host, path, liveProviderHeaderNames(provider))
		}
	}
}

func layer80BaseRequest(provider string) LiveExchangeOrderExecutionRequest {
	return LiveExchangeOrderExecutionRequest{Provider: provider, EndpointMode: LiveExchangeEndpointProduction, ActionKind: ActionBuy, Side: ActionBuy, Symbol: "BTCUSDT", BaseAsset: "BTC", QuoteAsset: "USDT", Amount: "0.01", OrderType: "limit", LimitPrice: "65000", TimeInForce: "GTC", ClientOrderID: "123456789"}
}

func layer80Now() time.Time {
	return time.Unix(1700000000, 123000000).UTC()
}

var _ = http.MethodPost
