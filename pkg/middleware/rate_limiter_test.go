package middleware

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// memStore is a minimal in-memory cache.SessionStore for rate limiter tests.
type memStore struct {
	counts map[string]int64
}

func newMemStore() *memStore { return &memStore{counts: map[string]int64{}} }

func (m *memStore) Set(ctx context.Context, key, value string, ttl time.Duration) error { return nil }
func (m *memStore) Get(ctx context.Context, key string) (string, error)                 { return "", nil }
func (m *memStore) Delete(ctx context.Context, keys ...string) error                    { return nil }
func (m *memStore) Expire(ctx context.Context, key string, ttl time.Duration) error     { return nil }
func (m *memStore) Increment(ctx context.Context, key string) (int64, error) {
	m.counts[key]++
	return m.counts[key], nil
}

type reqOpt func(r *http.Request)

func fromAddr(addr string) reqOpt { return func(r *http.Request) { r.RemoteAddr = addr } }
func withXFF(v string) reqOpt     { return func(r *http.Request) { r.Header.Set("X-Forwarded-For", v) } }

func doRequest(t *testing.T, h http.Handler, body string, opts ...reqOpt) int {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login-challenge", strings.NewReader(body))
	r.RemoteAddr = "203.0.113.7:50000"
	for _, o := range opts {
		o(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code
}

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
}

// ---- ClientIP ----

func TestClientIP_StripsPort(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "203.0.113.7:54321"
	if got := ClientIP(r, false); got != "203.0.113.7" {
		t.Fatalf("expected 203.0.113.7, got %q", got)
	}
}

func TestClientIP_IgnoresXFFWhenNotTrusted(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "203.0.113.7:54321"
	r.Header.Set("X-Forwarded-For", "1.2.3.4")
	if got := ClientIP(r, false); got != "203.0.113.7" {
		t.Fatalf("spoofed XFF must be ignored, got %q", got)
	}
}

func TestClientIP_TrustedProxy_UsesRightmostXFF(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "10.0.0.2:443" // our proxy
	r.Header.Set("X-Forwarded-For", "1.2.3.4, 198.51.100.9")
	if got := ClientIP(r, true); got != "198.51.100.9" {
		t.Fatalf("expected rightmost XFF entry, got %q", got)
	}
}

func TestClientIP_IPv6(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "[::1]:62058"
	if got := ClientIP(r, false); got != "::1" {
		t.Fatalf("expected ::1, got %q", got)
	}
}

// ---- RateLimiter ----

func TestRateLimiter_SameIPDifferentPorts_IsLimited(t *testing.T) {
	h := RateLimiter(newMemStore(), 3, time.Minute, false, nil)(okHandler())

	for i := 0; i < 3; i++ {
		port := 50000 + i
		if code := doRequest(t, h, "{}", fromAddr("203.0.113.7:"+strconv.Itoa(port))); code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i+1, code)
		}
	}
	if code := doRequest(t, h, "{}", fromAddr("203.0.113.7:59999")); code != http.StatusTooManyRequests {
		t.Fatalf("4th request from same IP (new port) must be limited, got %d", code)
	}
}

func TestRateLimiter_SpoofedXFF_DoesNotBypass(t *testing.T) {
	h := RateLimiter(newMemStore(), 2, time.Minute, false, nil)(okHandler())

	doRequest(t, h, "{}", withXFF("1.1.1.1"))
	doRequest(t, h, "{}", withXFF("2.2.2.2"))
	if code := doRequest(t, h, "{}", withXFF("3.3.3.3")); code != http.StatusTooManyRequests {
		t.Fatalf("rotating X-Forwarded-For must not bypass the IP limit, got %d", code)
	}
}

func TestRateLimiter_EmailLimit_FromBody(t *testing.T) {
	h := RateLimiter(newMemStore(), 2, time.Minute, false, EmailFromJSONBody)(okHandler())
	body := `{"email":"Victim@Example.com"}`

	// different IPs, same email → email limit (2) applies
	doRequest(t, h, body, fromAddr("198.51.100.1:1"))
	doRequest(t, h, body, fromAddr("198.51.100.2:1"))
	code := doRequest(t, h, `{"email":"  victim@example.com "}`, fromAddr("198.51.100.3:1"))
	if code != http.StatusTooManyRequests {
		t.Fatalf("email limit must apply across IPs and casing, got %d", code)
	}
}

func TestRateLimiter_HeaderEmail_IsIgnored(t *testing.T) {
	h := RateLimiter(newMemStore(), 1, time.Minute, false, EmailFromJSONBody)(okHandler())
	body := `{"email":"victim@example.com"}`

	doRequest(t, h, body, fromAddr("198.51.100.1:1"))
	// old bypass: change the client-controlled header — must not matter anymore
	code := doRequest(t, h, body, fromAddr("198.51.100.2:1"), func(r *http.Request) {
		r.Header.Set("X-RateLimit-Email", "random-123@x.com")
	})
	if code != http.StatusTooManyRequests {
		t.Fatalf("X-RateLimit-Email header must not affect limiting, got %d", code)
	}
}

func TestEmailFromJSONBody_RestoresBody(t *testing.T) {
	body := `{"email":"a@b.com","firstName":"Test"}`
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))

	if got := EmailFromJSONBody(r); got != "a@b.com" {
		t.Fatalf("expected a@b.com, got %q", got)
	}

	rest, _ := io.ReadAll(r.Body)
	if string(rest) != body {
		t.Fatalf("body must be restored for the handler, got %q", rest)
	}
}

func TestEmailFromJSONBody_InvalidJSON_ReturnsEmpty(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("not json"))
	if got := EmailFromJSONBody(r); got != "" {
		t.Fatalf("expected empty, got %q", got)
	}
}
