// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !mas

package updater

import (
	"net"
	"net/http"
	"net/url"
	"os"
	"time"

	"thaw/internal/logger"

	"github.com/mattn/go-ieproxy"
)

// userAgent is sent on updater requests that do not already carry a User-Agent
// header — the GitHub API rejects requests without one.
const userAgent = "Thaw-UpdateChecker"

const (
	dialTimeout           = 10 * time.Second
	tlsHandshakeTimeout   = 10 * time.Second
	responseHeaderTimeout = 20 * time.Second
	idleConnTimeout       = 30 * time.Second
)

// proxyAttempt is one connection strategy tried in order until one yields an
// HTTP response (any status — a 4xx/5xx still means we reached the remote).
type proxyAttempt struct {
	name      string
	transport http.RoundTripper
}

// proxyFallbackTransport implements http.RoundTripper, trying the OS/system
// proxy (via go-ieproxy) and falling back to a direct connection so a stale or
// misconfigured corporate proxy cannot hard-fail update checks or downloads.
//
// Requirement (issue #568): a GUI app launched from Finder/Dock/Start menu does
// not inherit shell environment variables, so HTTP_PROXY/HTTPS_PROXY alone miss
// most corporate desktop users. go-ieproxy reads the actual OS proxy settings
// (WinHTTP/IE registry + PAC on Windows, CFNetworkCopySystemProxySettings on
// macOS) and falls back to environment variables on Linux, with explicit env
// vars taking precedence.
//
// Unlike an http.Client with a short overall Timeout, this transport only
// bounds dial, TLS handshake, and response-header wait so multi-tens-of-MB
// release downloads can stream cleanly while still respecting request context
// cancellation and deadlines.
type proxyFallbackTransport struct {
	systemProxyFn func(*http.Request) (*url.URL, error)
	envProxySetFn func() bool

	systemTransport http.RoundTripper
	directTransport http.RoundTripper
	envTransport    http.RoundTripper
}

func newBaseTransport(proxyFn func(*http.Request) (*url.URL, error)) *http.Transport {
	return &http.Transport{
		Proxy: proxyFn,
		DialContext: (&net.Dialer{
			Timeout:   dialTimeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       idleConnTimeout,
		TLSHandshakeTimeout:   tlsHandshakeTimeout,
		ResponseHeaderTimeout: responseHeaderTimeout,
		ExpectContinueTimeout: 1 * time.Second,
	}
}

func newProxyFallbackTransport(
	systemProxyFn func(*http.Request) (*url.URL, error),
	envProxySetFn func() bool,
) *proxyFallbackTransport {
	if systemProxyFn == nil {
		systemProxyFn = ieproxy.GetProxyFunc()
	}
	if envProxySetFn == nil {
		envProxySetFn = envProxySet
	}
	return &proxyFallbackTransport{
		systemProxyFn:   systemProxyFn,
		envProxySetFn:   envProxySetFn,
		systemTransport: newBaseTransport(systemProxyFn),
		directTransport: newBaseTransport(nil),
		envTransport:    newBaseTransport(http.ProxyFromEnvironment),
	}
}

// NewProxyHTTPClient returns an *http.Client backed by Thaw's go-ieproxy
// OS-proxy-with-direct-fallback transport, suitable for injecting into Wails
// v3's github.Config.HTTPClient (serving both metadata checks and streaming
// artifact downloads).
func NewProxyHTTPClient() *http.Client {
	return &http.Client{
		Transport: newProxyFallbackTransport(nil, nil),
	}
}

func (t *proxyFallbackTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resolved, _ := t.systemProxyFn(req)

	var attempts []proxyAttempt
	if resolved != nil {
		attempts = []proxyAttempt{
			{name: "system proxy", transport: t.systemTransport},
			{name: "direct", transport: t.directTransport},
		}
	} else {
		attempts = []proxyAttempt{
			{name: "direct", transport: t.directTransport},
		}
		// Belt-and-suspenders: if env vars are set but system detection
		// returned nothing, try the env-var proxy explicitly as a fallback.
		if t.envProxySetFn() {
			attempts = append(attempts, proxyAttempt{name: "env proxy", transport: t.envTransport})
		}
	}

	var lastErr error
	for i, a := range attempts {
		// Only retry across strategies for idempotent/bodyless requests (all
		// GitHub release & download requests are GET with nil body).
		if i > 0 && req.Body != nil && req.GetBody == nil {
			break
		}
		cloned := req.Clone(req.Context())
		if cloned.Header.Get("User-Agent") == "" {
			cloned.Header.Set("User-Agent", userAgent)
		}
		if i > 0 && req.GetBody != nil {
			body, err := req.GetBody()
			if err != nil {
				return nil, err
			}
			cloned.Body = body
		}
		resp, err := a.transport.RoundTrip(cloned)
		if err == nil {
			logger.L.Debug("updater http connected", "path", a.name, "host", cloned.URL.Host)
			return resp, nil
		}
		logger.L.Warn("updater http attempt failed", "path", a.name, "host", cloned.URL.Host, "err", err)
		lastErr = err
		if req.Context().Err() != nil {
			break
		}
	}
	return nil, lastErr
}

// envProxySet reports whether any of the standard proxy environment variables
// are set (upper or lower case, as Go's ProxyFromEnvironment honors both).
func envProxySet() bool {
	for _, k := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy"} {
		if os.Getenv(k) != "" {
			return true
		}
	}
	return false
}
