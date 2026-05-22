package cryptoops

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// buildUpbitLiveOrderRequest builds a signed Upbit Exchange API order request using JWT bearer authentication.
func buildUpbitLiveOrderRequest(request LiveExchangeOrderExecutionRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		return liveExchangeProviderRequest{}, errors.New("upbit direct live client does not expose a sandbox endpoint in this adapter")
	}
	if request.OrderType == "market" && request.Side == "buy" {
		return liveExchangeProviderRequest{}, errors.New("upbit market buy requires a quote-price amount; this adapter only submits base-quantity orders")
	}
	host := "sg-api.upbit.com"
	endpointPath := "/v1/orders"
	hashValues := url.Values{}
	bodyMap := map[string]string{"market": request.Symbol}
	if request.Side == "sell" {
		bodyMap["side"] = "ask"
	} else {
		bodyMap["side"] = "bid"
	}
	if request.OrderType == "limit" {
		bodyMap["ord_type"] = "limit"
		bodyMap["volume"] = request.Amount
		bodyMap["price"] = request.LimitPrice
	} else {
		bodyMap["ord_type"] = "market"
		bodyMap["volume"] = request.Amount
	}
	if request.ClientOrderID != "" {
		bodyMap["identifier"] = request.ClientOrderID
	}
	for key, value := range bodyMap {
		hashValues.Set(key, value)
	}
	body, _ := json.Marshal(bodyMap)
	jwt, err := upbitJWT(credentials.apiKey, credentials.secret, hashValues.Encode(), now)
	if err != nil {
		return liveExchangeProviderRequest{}, err
	}
	preview := LiveExchangeSignedRequestPreview{Provider: "upbit", Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: []string{"Authorization", "Content-Type"}, BodyDigestSHA256: digestStrings("upbit_body", string(body)), QueryDigestSHA256: digestStrings("upbit_query_hash_source", hashValues.Encode()), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: http.MethodPost, url: "https://" + host + endpointPath, headers: map[string]string{"Authorization": "Bearer " + jwt, "Content-Type": "application/json"}, body: body, preview: preview, externalClient: request.ClientOrderID}, nil
}

// buildBitgetLiveOrderRequest builds a signed Bitget V2 spot order request.
func buildBitgetLiveOrderRequest(request LiveExchangeOrderExecutionRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	if credentials.passphrase == "" {
		return liveExchangeProviderRequest{}, errors.New("bitget direct live client requires an API passphrase reference")
	}
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		return liveExchangeProviderRequest{}, errors.New("bitget spot sandbox is not configured in this direct client")
	}
	host := "api.bitget.com"
	endpointPath := "/api/v2/spot/trade/place-order"
	bodyMap := map[string]string{"symbol": request.Symbol, "side": strings.ToLower(request.Side), "orderType": strings.ToLower(request.OrderType), "size": request.Amount}
	if request.OrderType == "limit" {
		bodyMap["price"] = request.LimitPrice
		bodyMap["force"] = bitgetForce(request.TimeInForce)
	}
	if request.ClientOrderID != "" {
		bodyMap["clientOid"] = request.ClientOrderID
	}
	body, _ := json.Marshal(bodyMap)
	timestamp := strconv.FormatInt(now.UnixMilli(), 10)
	signature := hmacBase64SHA256(credentials.secret, timestamp+http.MethodPost+endpointPath+string(body))
	preview := LiveExchangeSignedRequestPreview{Provider: "bitget", Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: []string{"ACCESS-KEY", "ACCESS-SIGN", "ACCESS-PASSPHRASE", "ACCESS-TIMESTAMP", "locale", "Content-Type"}, BodyDigestSHA256: digestStrings("bitget_body", string(body)), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: http.MethodPost, url: "https://" + host + endpointPath, headers: map[string]string{"ACCESS-KEY": credentials.apiKey, "ACCESS-SIGN": signature, "ACCESS-PASSPHRASE": credentials.passphrase, "ACCESS-TIMESTAMP": timestamp, "locale": "en-US", "Content-Type": "application/json"}, body: body, preview: preview, externalClient: request.ClientOrderID}, nil
}

// buildCryptoComLiveOrderRequest builds a signed Crypto.com Exchange API order request.
func buildCryptoComLiveOrderRequest(request LiveExchangeOrderExecutionRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		return liveExchangeProviderRequest{}, errors.New("crypto.com exchange sandbox is not configured in this direct client")
	}
	host := "api.crypto.com"
	endpointPath := "/exchange/v1/private/create-order"
	method := "private/create-order"
	params := map[string]any{"instrument_name": request.Symbol, "side": strings.ToUpper(request.Side), "type": strings.ToUpper(request.OrderType), "quantity": request.Amount}
	if request.OrderType == "limit" {
		params["price"] = request.LimitPrice
	}
	if request.ClientOrderID != "" {
		params["client_oid"] = request.ClientOrderID
	}
	id := now.UnixMilli()
	nonce := now.UnixMilli()
	sig := cryptoComSignature(credentials.secret, method, id, credentials.apiKey, params, nonce)
	bodyMap := map[string]any{"id": id, "method": method, "api_key": credentials.apiKey, "params": params, "nonce": nonce, "sig": sig}
	body, _ := json.Marshal(bodyMap)
	preview := LiveExchangeSignedRequestPreview{Provider: "crypto_com", Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: []string{"Content-Type"}, BodyDigestSHA256: digestStrings("crypto_com_body", string(body)), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: http.MethodPost, url: "https://" + host + endpointPath, headers: map[string]string{"Content-Type": "application/json"}, body: body, preview: preview, externalClient: request.ClientOrderID}, nil
}

// buildBitfinexLiveOrderRequest builds a signed Bitfinex REST v2 order request.
func buildBitfinexLiveOrderRequest(request LiveExchangeOrderExecutionRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		return liveExchangeProviderRequest{}, errors.New("bitfinex sandbox is not configured in this direct client")
	}
	host := "api.bitfinex.com"
	endpointPath := "/v2/auth/w/order/submit"
	amount := request.Amount
	if request.Side == "sell" && !strings.HasPrefix(amount, "-") {
		amount = "-" + amount
	}
	bodyMap := map[string]any{"type": bitfinexOrderType(request.OrderType), "symbol": request.Symbol, "amount": amount, "price": request.LimitPrice}
	if request.OrderType == "market" {
		bodyMap["price"] = "0"
	}
	if request.ClientOrderID != "" {
		if cid, err := strconv.ParseInt(request.ClientOrderID, 10, 64); err == nil {
			bodyMap["cid"] = cid
		}
	}
	body, _ := json.Marshal(bodyMap)
	nonce := strconv.FormatInt(now.UnixNano(), 10)
	signature := bitfinexSignature(credentials.secret, endpointPath, nonce, string(body))
	preview := LiveExchangeSignedRequestPreview{Provider: "bitfinex", Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: []string{"bfx-apikey", "bfx-nonce", "bfx-signature", "Content-Type"}, BodyDigestSHA256: digestStrings("bitfinex_body", string(body)), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: http.MethodPost, url: "https://" + host + endpointPath, headers: map[string]string{"bfx-apikey": credentials.apiKey, "bfx-nonce": nonce, "bfx-signature": signature, "Content-Type": "application/json"}, body: body, preview: preview, externalClient: request.ClientOrderID}, nil
}

// buildHTXLiveOrderRequest builds a signed HTX/Huobi spot order request.
func buildHTXLiveOrderRequest(request LiveExchangeOrderExecutionRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		return liveExchangeProviderRequest{}, errors.New("htx spot sandbox is not configured in this direct client")
	}
	if request.ProviderAccountID == "" {
		return liveExchangeProviderRequest{}, errors.New("htx direct live client requires provider_account_id with the HTX spot account id")
	}
	host := "api.huobi.pro"
	endpointPath := "/v1/order/orders/place"
	query := htxSignedQuery(credentials.apiKey, credentials.secret, http.MethodPost, host, endpointPath, now.UTC())
	bodyMap := map[string]string{"account-id": request.ProviderAccountID, "symbol": strings.ToLower(request.Symbol), "type": htxOrderType(request.Side, request.OrderType), "amount": request.Amount}
	if request.OrderType == "limit" {
		bodyMap["price"] = request.LimitPrice
	}
	if request.ClientOrderID != "" {
		bodyMap["client-order-id"] = request.ClientOrderID
	}
	body, _ := json.Marshal(bodyMap)
	preview := LiveExchangeSignedRequestPreview{Provider: "htx", Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: []string{"Content-Type"}, BodyDigestSHA256: digestStrings("htx_body", string(body)), QueryDigestSHA256: digestStrings("htx_query", query), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: http.MethodPost, url: "https://" + host + endpointPath + "?" + query, headers: map[string]string{"Content-Type": "application/json"}, body: body, preview: preview, externalClient: request.ClientOrderID}, nil
}

// buildBTCTradeUALiveOrderRequest builds a signed BTC-Trade UA order request.
func buildBTCTradeUALiveOrderRequest(request LiveExchangeOrderExecutionRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		return liveExchangeProviderRequest{}, errors.New("btc-trade.ua sandbox is not configured in this direct client")
	}
	if request.OrderType != "limit" {
		return liveExchangeProviderRequest{}, errors.New("btc-trade.ua direct client only supports limit orders")
	}
	host := "btc-trade.com.ua"
	market := strings.ToLower(strings.ReplaceAll(request.Symbol, "/", "_"))
	endpointPath := "/api/" + strings.ToLower(request.Side) + "/" + market
	values := url.Values{}
	values.Set("count", request.Amount)
	values.Set("price", request.LimitPrice)
	values.Set("out_order_id", clientOrderIDOrGenerated(request.ClientOrderID, now))
	values.Set("nonce", strconv.FormatInt(now.UnixNano(), 10))
	body := []byte(values.Encode())
	signature := sha256Hex(string(body) + credentials.secret)
	preview := LiveExchangeSignedRequestPreview{Provider: "btc_trade_ua", Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: []string{"public_key", "api_sign", "Content-Type"}, BodyDigestSHA256: digestStrings("btc_trade_ua_body", string(body)), ExternalClientOrderID: values.Get("out_order_id")}
	return liveExchangeProviderRequest{method: http.MethodPost, url: "https://" + host + endpointPath, headers: map[string]string{"public_key": credentials.apiKey, "api_sign": signature, "Content-Type": "application/x-www-form-urlencoded"}, body: body, preview: preview, externalClient: values.Get("out_order_id")}, nil
}

// buildQutradeLiveOrderRequest builds a signed Qutrade spot order request.
func buildQutradeLiveOrderRequest(request LiveExchangeOrderExecutionRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		return liveExchangeProviderRequest{}, errors.New("qutrade sandbox is not configured in this direct client")
	}
	if request.OrderType != "limit" {
		return liveExchangeProviderRequest{}, errors.New("qutrade direct client only supports limit orders")
	}
	host := "qutrade.io"
	endpointPath := "/api/v1/new_order/"
	values := url.Values{}
	values.Set("pair", strings.ToLower(strings.ReplaceAll(request.Symbol, "/", "_")))
	values.Set("side", strings.ToLower(request.Side))
	values.Set("amount", request.Amount)
	values.Set("price", request.LimitPrice)
	values.Set("tonce", strconv.FormatInt(now.UnixMilli(), 10))
	if request.ClientOrderID != "" {
		values.Set("client_id", request.ClientOrderID)
	}
	body := []byte(values.Encode())
	signature := hmacHexSHA256(credentials.secret, string(body))
	preview := LiveExchangeSignedRequestPreview{Provider: "qutrade", Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: []string{"API-Key", "API-Sign", "Content-Type"}, BodyDigestSHA256: digestStrings("qutrade_body", string(body)), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: http.MethodPost, url: "https://" + host + endpointPath, headers: map[string]string{"API-Key": credentials.apiKey, "API-Sign": signature, "Content-Type": "application/x-www-form-urlencoded"}, body: body, preview: preview, externalClient: request.ClientOrderID}, nil
}

// buildGarantexLiveOrderRequest builds a Garantex API order request using an already-issued bearer token reference.
func buildGarantexLiveOrderRequest(request LiveExchangeOrderExecutionRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	host := "garantex.org"
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		host = "stage.garantex.biz"
	}
	endpointPath := "/api/v2/orders"
	values := url.Values{}
	values.Set("market", strings.ToLower(strings.ReplaceAll(request.Symbol, "/", "")))
	values.Set("side", strings.ToLower(request.Side))
	values.Set("volume", request.Amount)
	values.Set("ord_type", garantexOrderType(request.OrderType))
	if request.OrderType == "limit" {
		values.Set("fix_price", request.LimitPrice)
	}
	body := []byte(values.Encode())
	preview := LiveExchangeSignedRequestPreview{Provider: "garantex", Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: []string{"Authorization", "Content-Type"}, BodyDigestSHA256: digestStrings("garantex_body", string(body)), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: http.MethodPost, url: "https://" + host + endpointPath, headers: map[string]string{"Authorization": "Bearer " + credentials.secret, "Content-Type": "application/x-www-form-urlencoded"}, body: body, preview: preview, externalClient: request.ClientOrderID}, nil
}

// buildCrexsoftLiveOrderRequest builds a signed Crexsoft trading API order request for limit buy or sell orders.
func buildCrexsoftLiveOrderRequest(request LiveExchangeOrderExecutionRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		return liveExchangeProviderRequest{}, errors.New("crexsoft sandbox is not configured in this direct client")
	}
	if request.OrderType != "limit" {
		return liveExchangeProviderRequest{}, errors.New("crexsoft direct client only supports limit orders")
	}
	host := "crexsoft.com"
	endpointPath := "/tapi/"
	values := url.Values{}
	values.Set("method", "Trade")
	values.Set("pair", strings.ToLower(strings.ReplaceAll(request.Symbol, "/", "_")))
	values.Set("type", strings.ToLower(request.Side))
	values.Set("rate", request.LimitPrice)
	values.Set("amount", request.Amount)
	if request.ClientOrderID != "" {
		values.Set("client_order_id", request.ClientOrderID)
	}
	values.Set("nonce", strconv.FormatInt(now.UnixNano(), 10))
	body := []byte(values.Encode())
	signature := hmacHexSHA512(credentials.secret, string(body))
	preview := LiveExchangeSignedRequestPreview{Provider: "crexsoft", Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: []string{"Key", "Sign", "Content-Type"}, BodyDigestSHA256: digestStrings("crexsoft_body", string(body)), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: http.MethodPost, url: "https://" + host + endpointPath, headers: map[string]string{"Key": credentials.apiKey, "Sign": signature, "Content-Type": "application/x-www-form-urlencoded"}, body: body, preview: preview, externalClient: request.ClientOrderID}, nil
}

// hmacHexSHA512 returns the lowercase hexadecimal HMAC-SHA512 digest used by Crexsoft-compatible trading API signatures.
func hmacHexSHA512(secret string, payload string) string {
	mac := hmac.New(sha512.New, []byte(secret))
	_, _ = mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// upbitJWT creates the HS512 JSON Web Token required by Upbit authenticated order endpoints.
func upbitJWT(accessKey string, secret string, query string, now time.Time) (string, error) {
	header := map[string]string{"alg": "HS512", "typ": "JWT"}
	hash := sha512.Sum512([]byte(query))
	payload := map[string]string{"access_key": accessKey, "nonce": strconv.FormatInt(now.UnixNano(), 10), "query_hash": hex.EncodeToString(hash[:]), "query_hash_alg": "SHA512"}
	headerJSON, _ := json.Marshal(header)
	payloadJSON, _ := json.Marshal(payload)
	unsigned := base64.RawURLEncoding.EncodeToString(headerJSON) + "." + base64.RawURLEncoding.EncodeToString(payloadJSON)
	mac := hmac.New(sha512.New, []byte(secret))
	_, _ = mac.Write([]byte(unsigned))
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

// cryptoComSignature builds the HMAC-SHA256 signature payload used by Crypto.com Exchange private REST calls.
func cryptoComSignature(secret string, method string, id int64, apiKey string, params map[string]any, nonce int64) string {
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	builder := strings.Builder{}
	for _, key := range keys {
		builder.WriteString(key)
		builder.WriteString(fmt.Sprint(params[key]))
	}
	payload := method + strconv.FormatInt(id, 10) + apiKey + builder.String() + strconv.FormatInt(nonce, 10)
	return hmacHexSHA256(secret, payload)
}

// bitfinexSignature builds the HMAC-SHA384 signature used by Bitfinex REST v2 authenticated endpoints.
func bitfinexSignature(secret string, path string, nonce string, body string) string {
	mac := hmac.New(sha512.New384, []byte(secret))
	_, _ = mac.Write([]byte("/api" + path + nonce + body))
	return hex.EncodeToString(mac.Sum(nil))
}

// htxSignedQuery builds the canonical signed query string required by HTX/Huobi private spot REST calls.
func htxSignedQuery(accessKey string, secret string, method string, host string, path string, now time.Time) string {
	values := url.Values{}
	values.Set("AccessKeyId", accessKey)
	values.Set("SignatureMethod", "HmacSHA256")
	values.Set("SignatureVersion", "2")
	values.Set("Timestamp", now.Format("2006-01-02T15:04:05"))
	canonical := values.Encode()
	payload := strings.ToUpper(method) + "\n" + strings.ToLower(host) + "\n" + path + "\n" + canonical
	signature := hmacBase64SHA256(secret, payload)
	values.Set("Signature", signature)
	return values.Encode()
}

// sha256Hex returns a lowercase hexadecimal SHA-256 digest for providers that sign body-plus-secret strings.
func sha256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// bitgetForce maps the normalized time-in-force value to Bitget spot force values.
func bitgetForce(value string) string {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "IOC":
		return "ioc"
	case "FOK":
		return "fok"
	case "POST_ONLY", "POSTONLY":
		return "post_only"
	default:
		return "gtc"
	}
}

// bitfinexOrderType maps the normalized order type to the Bitfinex exchange-order type string.
func bitfinexOrderType(orderType string) string {
	if strings.EqualFold(orderType, "market") {
		return "EXCHANGE MARKET"
	}
	return "EXCHANGE LIMIT"
}

// htxOrderType maps normalized side and order type values to the HTX/Huobi order type grammar.
func htxOrderType(side string, orderType string) string {
	return strings.ToLower(side) + "-" + strings.ToLower(orderType)
}

// garantexOrderType maps normalized order type values to Garantex order type parameters.
func garantexOrderType(orderType string) string {
	if strings.EqualFold(orderType, "market") {
		return "market"
	}
	return "limit"
}
