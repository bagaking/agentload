package main

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
)

// A rebinding origin can match the Host header. Check Host independently on
// every route, including reads of session data. A loopback IP or localhost
// cannot be rebound to an attacker-controlled server.
func loopbackHostHeader(host string) bool {
	host = strings.TrimSpace(host)
	if host == "" {
		// HTTP/1.0 and some native clients send no Host. They are not browsers,
		// so they are not the rebinding vector.
		return true
	}
	name, _ := splitHostPortDefault(host)
	name = strings.Trim(name, "[]")
	if strings.EqualFold(name, "localhost") {
		return true
	}
	ip := net.ParseIP(name)
	return ip != nil && ip.IsLoopback()
}

func rejectReboundHost(w http.ResponseWriter, r *http.Request) bool {
	if loopbackHostHeader(r.Host) {
		return false
	}
	http.Error(w, "request host must be a loopback address", http.StatusForbidden)
	return true
}

// sameOriginRequest guards state-changing POSTs against cross-origin calls from
// other local webpages. Requests without Origin/Referer (curl, native shell)
// stay allowed; the WKWebView popover sends this server's own http origin.
func sameOriginRequest(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		origin = strings.TrimSpace(r.Header.Get("Referer"))
	}
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" {
		return false
	}
	return originHostsEquivalent(parsed.Host, r.Host)
}

func originHostsEquivalent(originHost, requestHost string) bool {
	oh, op := splitHostPortDefault(originHost)
	rh, rp := splitHostPortDefault(requestHost)
	return op == rp && normalizeLoopbackHost(oh) == normalizeLoopbackHost(rh)
}

func splitHostPortDefault(hostport string) (string, string) {
	if host, port, err := net.SplitHostPort(hostport); err == nil {
		return host, port
	}
	return hostport, "80"
}

func normalizeLoopbackHost(host string) string {
	host = strings.ToLower(strings.Trim(host, "[]"))
	switch host {
	case "localhost", "::1", "0.0.0.0", "::":
		return "127.0.0.1"
	}
	return host
}

func localAction(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !sameOriginRequest(r) {
			http.Error(w, "cross-origin request rejected", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func hasDotPathSegment(rawPath string) bool {
	for _, segment := range strings.Split(rawPath, "/") {
		if segment == "." || segment == ".." {
			return true
		}
		decoded, err := url.PathUnescape(segment)
		if err == nil && (decoded == "." || decoded == "..") {
			return true
		}
	}
	return false
}

func listenWithFallback(addr string) (net.Listener, string, error) {
	normalizedAddr, err := normalizeLoopbackListenAddr(addr)
	if err != nil {
		return nil, "", err
	}
	ln, err := net.Listen("tcp", normalizedAddr)
	if err == nil {
		return ln, listenerURL(ln), nil
	}
	if !errors.Is(err, syscall.EADDRINUSE) {
		return nil, "", err
	}
	host, _, splitErr := net.SplitHostPort(normalizedAddr)
	if splitErr != nil {
		return nil, "", err
	}
	ln, fallbackErr := net.Listen("tcp", net.JoinHostPort(host, "0"))
	if fallbackErr != nil {
		return nil, "", fallbackErr
	}
	return ln, listenerURL(ln), nil
}

func normalizeLoopbackListenAddr(addr string) (string, error) {
	host, port, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return "", fmt.Errorf("listen address must be host:port: %w", err)
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		host = "127.0.0.1"
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return "", fmt.Errorf("listen address must use a loopback IP, got %q", host)
	}
	return net.JoinHostPort(host, port), nil
}

func listenerURL(ln net.Listener) string {
	addr := ln.Addr().String()
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr
	}
	if host == "" || host == "::" || host == "[::]" {
		host = "127.0.0.1"
	}
	host = strings.Trim(host, "[]")
	if host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}
