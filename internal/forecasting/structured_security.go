package forecasting

import (
	"context"
	"net"
	"net/url"
	"strings"
	"time"

	"manax/agent-stack/internal/config"
)

// StructuredFeedValidation describes whether an operator-configured structured feed URL is safe enough to fetch.
type StructuredFeedValidation struct {
	// OK is true when no blocking validation errors were found.
	OK bool `json:"ok"`
	// Host is the normalized endpoint hostname extracted from the URL.
	Host string `json:"host"`
	// ResolvedIPs contains public DNS answers observed during SSRF validation, excluding private targets.
	ResolvedIPs []string `json:"resolved_ips,omitempty"`
	// Errors contains blocking validation messages.
	Errors []string `json:"errors,omitempty"`
	// Warnings contains non-blocking notes that should be visible in WebUI before saving a preset.
	Warnings []string `json:"warnings,omitempty"`
}

// dnsLookupFunc abstracts host resolution so SSRF tests can run without using real DNS.
type dnsLookupFunc func(context.Context, string) ([]net.IPAddr, error)

// ValidateStructuredFeed checks URL scheme, host allowlists, and private-address risks before a structured feed is fetched.
func ValidateStructuredFeed(feed config.ForecastingStructuredFeed, cfg config.ForecastingConfig) StructuredFeedValidation {
	return validateStructuredFeed(feed, cfg, net.DefaultResolver.LookupIPAddr)
}

// validateStructuredFeed implements structured-feed SSRF validation with injectable DNS resolution.
func validateStructuredFeed(feed config.ForecastingStructuredFeed, cfg config.ForecastingConfig, lookup dnsLookupFunc) StructuredFeedValidation {
	result := StructuredFeedValidation{OK: true}
	parsed, err := url.Parse(strings.TrimSpace(feed.URL))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		result.OK = false
		result.Errors = append(result.Errors, "feed URL must be an absolute URL with a host")
		return result
	}
	host := strings.ToLower(parsed.Hostname())
	result.Host = host
	if parsed.Scheme != "https" {
		if !cfg.AllowPrivateStructuredFeedHosts {
			result.OK = false
			result.Errors = append(result.Errors, "feed URL must use https unless private structured feed hosts are explicitly enabled")
		} else {
			result.Warnings = append(result.Warnings, "non-https feed URL allowed only because private structured feed hosts are enabled")
		}
	}
	if len(cfg.StructuredFeedAllowedHosts) > 0 && !hostAllowed(host, cfg.StructuredFeedAllowedHosts) {
		result.OK = false
		result.Errors = append(result.Errors, "feed host is not present in structuredFeedAllowedHosts")
	}
	if privateHost(host) && !cfg.AllowPrivateStructuredFeedHosts {
		result.OK = false
		result.Errors = append(result.Errors, "feed host is a localhost or private-network target and is blocked by SSRF hardening")
	}
	if !cfg.AllowPrivateStructuredFeedHosts && net.ParseIP(host) == nil && !privateHost(host) {
		resolved, warnings, errors := resolveStructuredFeedHost(host, lookup)
		result.ResolvedIPs = resolved
		result.Warnings = append(result.Warnings, warnings...)
		result.Errors = append(result.Errors, errors...)
	}
	result.OK = len(result.Errors) == 0
	return result
}

// resolveStructuredFeedHost resolves a hostname and rejects any private or loopback DNS answer.
func resolveStructuredFeedHost(host string, lookup dnsLookupFunc) ([]string, []string, []string) {
	if lookup == nil {
		return nil, []string{"DNS SSRF validation skipped because no resolver is available"}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 750*time.Millisecond)
	defer cancel()
	answers, err := lookup(ctx, host)
	if err != nil {
		return nil, []string{"DNS SSRF validation could not resolve host: " + err.Error()}, nil
	}
	if len(answers) == 0 {
		return nil, []string{"DNS SSRF validation returned no address records"}, nil
	}
	resolved := make([]string, 0, len(answers))
	var errors []string
	seen := map[string]struct{}{}
	for _, answer := range answers {
		ip := answer.IP
		if ip == nil {
			continue
		}
		if privateIP(ip) {
			errors = append(errors, "feed host resolves to a localhost, link-local, private, or unspecified address")
			continue
		}
		value := ip.String()
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		resolved = append(resolved, value)
	}
	return resolved, nil, errors
}

// hostAllowed checks exact host matches and dot-prefixed suffix allowlist entries.
func hostAllowed(host string, allowlist []string) bool {
	for _, allowed := range allowlist {
		allowed = strings.ToLower(strings.TrimSpace(allowed))
		if allowed == "" {
			continue
		}
		if host == allowed {
			return true
		}
		if strings.HasPrefix(allowed, ".") && strings.HasSuffix(host, allowed) {
			return true
		}
	}
	return false
}

// privateHost reports obvious localhost, link-local, loopback, and RFC1918 IP literals before DNS resolution.
func privateHost(host string) bool {
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return privateIP(ip)
}

// privateIP reports whether an IP address must be rejected by structured-feed SSRF hardening.
func privateIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
}
