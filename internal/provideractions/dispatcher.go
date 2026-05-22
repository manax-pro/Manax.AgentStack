// Package provideractions implements bounded external provider-adapter dispatch helpers used after local Manax confirmation gates pass.
package provideractions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// DispatchResult records the result of one provider-adapter dispatch attempt without exposing secrets.
type DispatchResult struct {
	// Attempted reports whether an HTTP request was attempted after endpoint validation.
	Attempted bool `json:"attempted"`
	// Status is skipped, sent, rejected, or failed.
	Status string `json:"status"`
	// StatusCode is the HTTP response status code when a request was sent and a response was received.
	StatusCode int `json:"status_code,omitempty"`
	// EndpointHost is the non-secret host portion of the endpoint.
	EndpointHost string `json:"endpoint_host,omitempty"`
	// Error stores a bounded non-secret error message.
	Error string `json:"error,omitempty"`
	// Explanation states the dispatch boundary.
	Explanation string `json:"explanation"`
}

// DispatchWebhook posts a provider-neutral payload to an explicitly supplied HTTPS or loopback HTTP endpoint.
func DispatchWebhook(ctx context.Context, endpoint string, authReference string, payload any) DispatchResult {
	result := DispatchResult{Status: "skipped", Explanation: "Webhook dispatch runs only after Manax local policy gates pass. The endpoint is still deployment-owned and must enforce provider-specific OAuth, scopes, and terms outside the People workspace."}
	endpointURL, err := validateWebhookEndpoint(endpoint)
	if err != nil {
		result.Status = "rejected"
		result.Error = boundedDispatchError(err.Error())
		return result
	}
	result.EndpointHost = endpointURL.Hostname()
	body, err := json.Marshal(payload)
	if err != nil {
		result.Status = "failed"
		result.Error = boundedDispatchError(err.Error())
		return result
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpointURL.String(), bytes.NewReader(body))
	if err != nil {
		result.Status = "failed"
		result.Error = boundedDispatchError(err.Error())
		return result
	}
	request.Header.Set("Content-Type", "application/json")
	if token := tokenFromAuthReference(authReference); token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	result.Attempted = true
	response, err := client.Do(request)
	if err != nil {
		result.Status = "failed"
		result.Error = boundedDispatchError(err.Error())
		return result
	}
	defer response.Body.Close()
	result.StatusCode = response.StatusCode
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		result.Status = "failed"
		result.Error = "webhook returned non-2xx status"
		return result
	}
	result.Status = "sent"
	return result
}

// validateWebhookEndpoint accepts HTTPS URLs and loopback HTTP URLs while rejecting empty or ambiguous endpoints.
func validateWebhookEndpoint(endpoint string) (*url.URL, error) {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return nil, errors.New("webhook endpoint is required")
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	if parsed.Scheme == "https" && parsed.Hostname() != "" {
		return parsed, nil
	}
	if parsed.Scheme == "http" && isLoopbackHost(parsed.Hostname()) {
		return parsed, nil
	}
	return nil, errors.New("webhook endpoint must use https, except http loopback endpoints for local testing")
}

// isLoopbackHost reports whether host is localhost or an explicit loopback IP address.
func isLoopbackHost(host string) bool {
	host = strings.TrimSpace(strings.ToLower(host))
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// tokenFromAuthReference resolves env:NAME references without storing or returning the secret value.
func tokenFromAuthReference(authReference string) string {
	authReference = strings.TrimSpace(authReference)
	if strings.HasPrefix(authReference, "env:") {
		return os.Getenv(strings.TrimSpace(strings.TrimPrefix(authReference, "env:")))
	}
	return ""
}

// boundedDispatchError caps errors written into audit-visible dispatch responses.
func boundedDispatchError(value string) string {
	value = strings.TrimSpace(value)
	if len(value) <= 400 {
		return value
	}
	return value[:400]
}
