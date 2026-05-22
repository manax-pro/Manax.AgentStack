package forecasting

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

// clientForSource returns a request client with fetch-time DNS pinning for arbitrary structured-feed hosts.
func (i *Ingestor) clientForSource(source string) *http.Client {
	if i == nil || i.client == nil {
		return http.DefaultClient
	}
	if source != "structured_feed" || i.activeConfig().AllowPrivateStructuredFeedHosts {
		return i.client
	}
	return pinnedHTTPClient(i.client.Timeout, net.DefaultResolver.LookupIPAddr)
}

// pinnedHTTPClient creates an HTTP client whose transport resolves, validates, and dials approved IPs directly.
func pinnedHTTPClient(timeout time.Duration, lookup dnsLookupFunc) *http.Client {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = pinnedDialContext(lookup)
	transport.DialTLSContext = nil
	transport.ForceAttemptHTTP2 = true
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	return &http.Client{Timeout: timeout, Transport: transport}
}

// pinnedDialContext resolves the target host at dial time and dials only public DNS answers.
func pinnedDialContext(lookup dnsLookupFunc) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network string, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		if privateHost(strings.ToLower(host)) {
			return nil, fmt.Errorf("fetch-time SSRF guard blocked private host %s", host)
		}
		if lookup == nil {
			lookup = net.DefaultResolver.LookupIPAddr
		}
		lookupCtx, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
		defer cancel()
		answers, err := lookup(lookupCtx, host)
		if err != nil {
			return nil, fmt.Errorf("fetch-time SSRF guard could not resolve %s: %w", host, err)
		}
		if len(answers) == 0 {
			return nil, fmt.Errorf("fetch-time SSRF guard found no DNS answers for %s", host)
		}
		dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
		var lastErr error
		for _, answer := range answers {
			ip := answer.IP
			if ip == nil || privateIP(ip) {
				return nil, fmt.Errorf("fetch-time SSRF guard blocked private DNS answer for %s", host)
			}
			conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
			lastErr = err
		}
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, fmt.Errorf("fetch-time SSRF guard found no dialable public DNS answers for %s", host)
	}
}
