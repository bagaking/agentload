package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestStateChangingPostsRejectCrossOriginRequests(t *testing.T) {
	tests := []struct {
		name     string
		origin   string
		referer  string
		wantCode int
	}{
		{name: "absent origin allowed", wantCode: http.StatusAccepted},
		{name: "same origin allowed", origin: "http://127.0.0.1:8123", wantCode: http.StatusAccepted},
		{name: "localhost equivalent allowed", origin: "http://localhost:8123", wantCode: http.StatusAccepted},
		{name: "same origin referer allowed", referer: "http://127.0.0.1:8123/dashboard", wantCode: http.StatusAccepted},
		{name: "cross host blocked", origin: "http://evil.example:8123", wantCode: http.StatusForbidden},
		{name: "cross port blocked", origin: "http://127.0.0.1:9999", wantCode: http.StatusForbidden},
		{name: "cross host referer blocked", referer: "http://evil.example/page", wantCode: http.StatusForbidden},
		{name: "null origin blocked", origin: "null", wantCode: http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := &trayApp{
				cfg:       Config{RefreshInterval: 30 * time.Second},
				refreshCh: make(chan struct{}, 1),
			}
			handler := app.handler()
			req := newLoopbackRequest(http.MethodPost, "/api/refresh", nil)
			req.Host = "127.0.0.1:8123"
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			if tt.referer != "" {
				req.Header.Set("Referer", tt.referer)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tt.wantCode {
				t.Fatalf("expected status %d, got %d with body %q", tt.wantCode, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestHandleQuitAPIRejectsCrossOrigin(t *testing.T) {
	app := &trayApp{}
	handler := app.handler()
	req := newLoopbackRequest(http.MethodPost, "/api/quit", nil)
	req.Host = "127.0.0.1:8123"
	req.Header.Set("Origin", "http://evil.example")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected status 403, got %d", rec.Code)
	}
}

func TestHandleOpenHostAppAPIRejectsCrossOrigin(t *testing.T) {
	app := &trayApp{}
	handler := app.handler()

	req := newLoopbackRequest(http.MethodPost, "/api/open-host-app/42", nil)
	req.Host = "127.0.0.1:8123"
	req.Header.Set("Origin", "http://evil.example:8123")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected status 403, got %d", rec.Code)
	}

	sameReq := newLoopbackRequest(http.MethodPost, "/api/open-host-app/42", nil)
	sameReq.Host = "127.0.0.1:8123"
	sameReq.Header.Set("Origin", "http://127.0.0.1:8123")
	sameRec := httptest.NewRecorder()
	handler.ServeHTTP(sameRec, sameReq)
	if sameRec.Code != http.StatusNotFound {
		t.Fatalf("expected same-origin request to pass origin check with 404, got %d", sameRec.Code)
	}
}

func TestListenWithFallbackRequiresLoopbackAddress(t *testing.T) {
	for _, tc := range []struct {
		addr     string
		valid    bool
		contains string
	}{
		{addr: "127.0.0.1:0", valid: true},
		{addr: "[::1]:0", valid: true},
		{addr: "0.0.0.0:0", contains: "loopback"},
		{addr: ":0", contains: "loopback"},
		{addr: "[::]:0", contains: "loopback"},
		{addr: "localhost:0", valid: true},
	} {
		t.Run(tc.addr, func(t *testing.T) {
			_, err := normalizeLoopbackListenAddr(tc.addr)
			if tc.valid {
				if err != nil {
					t.Fatalf("validateLoopbackListenAddr(%q): %v", tc.addr, err)
				}
				return
			}
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), tc.contains) {
				t.Fatalf("validateLoopbackListenAddr(%q) = %v, want loopback error", tc.addr, err)
			}
		})
	}
}

func TestListenWithFallbackNormalizesLocalhost(t *testing.T) {
	listener, url, err := listenWithFallback("localhost:0")
	if err != nil {
		t.Fatalf("listenWithFallback(localhost): %v", err)
	}
	defer listener.Close()
	if !strings.HasPrefix(url, "http://127.0.0.1:") {
		t.Fatalf("localhost URL %q is not normalized to IPv4 loopback", url)
	}
}

func TestListenWithFallbackUsesLoopbackEphemeralPortWhenBusy(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()

	listener, url, err := listenWithFallback(occupied.Addr().String())
	if err != nil {
		t.Fatalf("listenWithFallback: %v", err)
	}
	defer listener.Close()
	if listener.Addr().String() == occupied.Addr().String() {
		t.Fatalf("fallback reused occupied address %q", occupied.Addr())
	}
	if !strings.HasPrefix(url, "http://127.0.0.1:") {
		t.Fatalf("fallback URL %q is not loopback", url)
	}
}

func TestListenerURLFormatsIPv6Loopback(t *testing.T) {
	listener, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skipf("IPv6 loopback unavailable: %v", err)
	}
	defer listener.Close()
	got := listenerURL(listener)
	if !strings.HasPrefix(got, "http://[::1]:") {
		t.Fatalf("listener URL %q is not bracketed IPv6 loopback", got)
	}
	if parsed, err := url.Parse(got); err != nil || parsed.Hostname() != "::1" || parsed.Port() == "" {
		t.Fatalf("listener URL %q is not a valid IPv6 URL: %v", got, err)
	}
}

// TestHostHeaderMustBeLoopback locks the DNS rebinding guard.
//
// The same-origin check cannot cover this: under rebinding the browser puts the
// attacker's name in BOTH Origin and Host, so they agree and the check passes.
// The literal address is the thing the attacker cannot forge, because the
// browser fills Host from the URL it navigated to.
func TestHostHeaderMustBeLoopback(t *testing.T) {
	tests := []struct {
		name     string
		host     string
		wantCode int
	}{
		{name: "loopback literal allowed", host: "127.0.0.1:8123", wantCode: http.StatusOK},
		{name: "ipv6 loopback allowed", host: "[::1]:8123", wantCode: http.StatusOK},
		{name: "localhost allowed", host: "localhost:8123", wantCode: http.StatusOK},
		{name: "absent host allowed for native clients", host: "", wantCode: http.StatusOK},
		{name: "rebound name blocked", host: "evil.example:8123", wantCode: http.StatusForbidden},
		{name: "public ip blocked", host: "203.0.113.5:8123", wantCode: http.StatusForbidden},
		{name: "loopback-looking name blocked", host: "127.0.0.1.evil.example:8123", wantCode: http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := &trayApp{}
			req := newLoopbackRequest(http.MethodGet, "/api/live-token-rate", nil)
			req.Host = tt.host
			rec := httptest.NewRecorder()
			app.handler().ServeHTTP(rec, req)
			if rec.Code != tt.wantCode {
				t.Fatalf("host %q: expected status %d, got %d with body %q", tt.host, tt.wantCode, rec.Code, rec.Body.String())
			}
		})
	}
}

// TestRebindingGuardCoversReadsNotJustWrites pins the scope decision: the
// snapshot carries project paths and session identity, so a rebound read is the
// payload rather than a lesser case of a rebound write.
func TestRebindingGuardCoversReadsNotJustWrites(t *testing.T) {
	app := &trayApp{}
	for _, path := range []string{"/", "/dashboard", "/api/snapshot", "/api/live-token-rate", "/api/diagnostic-export"} {
		req := newLoopbackRequest(http.MethodGet, path, nil)
		req.Host = "evil.example:8123"
		// Rebinding makes Origin agree with Host, which is exactly why the
		// same-origin check cannot catch it.
		req.Header.Set("Origin", "http://evil.example:8123")
		rec := httptest.NewRecorder()
		app.handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s: expected a rebound read to be rejected, got %d", path, rec.Code)
		}
	}
}
