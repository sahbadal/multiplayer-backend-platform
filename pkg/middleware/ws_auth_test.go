package middleware

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

type fakeVerifier struct{}

func (fakeVerifier) VerifyToken(token string) (string, error) {
	if token == "good-token" {
		return "user-1", nil
	}
	return "", errors.New("bad token")
}

func runWSAuth(t *testing.T, r *http.Request) (int, string, string) {
	t.Helper()
	var gotUser, gotToken string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser, _ = GetUserID(r.Context())
		gotToken = GetAccessToken(r.Context())
		w.WriteHeader(http.StatusOK)
	})

	rec := httptest.NewRecorder()
	RequireWSAuth(fakeVerifier{})(next).ServeHTTP(rec, r)
	return rec.Code, gotUser, gotToken
}

func TestRequireWSAuth_HeaderToken(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/ws", nil)
	r.Header.Set("Authorization", "Bearer good-token")

	code, user, token := runWSAuth(t, r)
	if code != http.StatusOK || user != "user-1" || token != "good-token" {
		t.Fatalf("got code=%d user=%q token=%q", code, user, token)
	}
}

func TestRequireWSAuth_SubprotocolToken(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/ws", nil)
	r.Header.Set("Sec-WebSocket-Protocol", "mbp.v1, bearer.good-token")

	code, user, token := runWSAuth(t, r)
	if code != http.StatusOK || user != "user-1" || token != "good-token" {
		t.Fatalf("got code=%d user=%q token=%q", code, user, token)
	}
}

func TestRequireWSAuth_MissingToken(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/ws", nil)
	r.Header.Set("Sec-WebSocket-Protocol", "mbp.v1")

	if code, _, _ := runWSAuth(t, r); code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", code)
	}
}

func TestRequireWSAuth_InvalidToken(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/ws", nil)
	r.Header.Set("Sec-WebSocket-Protocol", "mbp.v1, bearer.wrong")

	if code, _, _ := runWSAuth(t, r); code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", code)
	}
}

func TestOriginHosts(t *testing.T) {
	got := OriginHosts([]string{"http://localhost:5173", "https://play.example.com", "localhost:3000", " "})
	want := []string{"localhost:5173", "play.example.com", "localhost:3000"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
