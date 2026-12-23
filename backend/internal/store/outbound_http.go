package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

var (
	// ErrScopeForbidden indicates a scoped user (site_owner/vendor) attempted to access or modify a resource outside their scope.
	ErrScopeForbidden = errors.New("forbidden: resource outside assigned scope")

	outboundClientOnce sync.Once
	outboundClient     *http.Client
)

func allowPrivateWebhooks() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("ALLOW_PRIVATE_WEBHOOKS")), "true")
}

func isBlockedIP(ip net.IP, allowPrivate bool) bool {
	if ip == nil {
		return true
	}
	// Always block link-local (including cloud metadata 169.254.169.254) and unspecified/multicast addresses
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	if !allowPrivate {
		if ip.IsLoopback() || ip.IsPrivate() {
			return true
		}
	}
	return false
}

// ValidateOutboundURL validates external webhook / wiki sync URLs against SSRF targets.
func ValidateOutboundURL(rawURL string) error {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return fmt.Errorf("empty outbound url")
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid outbound url: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("unsupported url scheme %q (only http/https allowed)", u.Scheme)
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("outbound url missing host")
	}
	allowPriv := allowPrivateWebhooks()
	if !allowPriv && strings.EqualFold(host, "localhost") {
		return fmt.Errorf("outbound url targeting localhost is blocked")
	}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedIP(ip, allowPriv) {
			return fmt.Errorf("outbound url targeting restricted ip %s is blocked", ip.String())
		}
		return nil
	}
	ips, err := net.LookupIP(host)
	if err == nil && len(ips) > 0 {
		for _, ip := range ips {
			if isBlockedIP(ip, allowPriv) {
				return fmt.Errorf("outbound url host %s resolves to restricted ip %s", host, ip.String())
			}
		}
	}
	return nil
}

// OutboundHTTPClient returns a shared, connection-pooling HTTP client with SSRF-safe dialing
// (re-verifies resolved IP at connect time to prevent DNS rebinding).
func OutboundHTTPClient() *http.Client {
	outboundClientOnce.Do(func() {
		dialer := &net.Dialer{
			Timeout:   4 * time.Second,
			KeepAlive: 30 * time.Second,
		}
		tr := &http.Transport{
			MaxIdleConns:        32,
			MaxIdleConnsPerHost: 8,
			IdleConnTimeout:     60 * time.Second,
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				host, port, err := net.SplitHostPort(addr)
				if err != nil {
					return nil, err
				}
				allowPriv := allowPrivateWebhooks()
				if ip := net.ParseIP(host); ip != nil {
					if isBlockedIP(ip, allowPriv) {
						return nil, fmt.Errorf("blocked outbound connection to restricted ip %s", ip.String())
					}
					return dialer.DialContext(ctx, network, addr)
				}
				ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
				if err != nil || len(ips) == 0 {
					return nil, fmt.Errorf("resolve %s failed: %w", host, err)
				}
				for _, ipAddr := range ips {
					if isBlockedIP(ipAddr.IP, allowPriv) {
						return nil, fmt.Errorf("blocked outbound connection to %s (%s)", host, ipAddr.IP.String())
					}
				}
				return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
			},
		}
		outboundClient = &http.Client{
			Timeout:   8 * time.Second,
			Transport: tr,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return fmt.Errorf("too many redirects")
				}
				return ValidateOutboundURL(req.URL.String())
			},
		}
	})
	return outboundClient
}

// DrainAndClose drains a bounded portion of resp.Body before closing so HTTP keep-alive connections can be reused.
func DrainAndClose(resp *http.Response) {
	if resp == nil || resp.Body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	_ = resp.Body.Close()
}
