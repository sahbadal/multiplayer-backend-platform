package identity

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 1. Mock OAuthProvider for Google
type MockGoogleProvider struct {
	MockUser *OAuthUser
	MockErr  error
}

func (m *MockGoogleProvider) AuthURL(state string) string {
	return "https://mock.google.com/auth?state=" + state
}

func (m *MockGoogleProvider) ExchangeUser(ctx context.Context, code string) (*OAuthUser, error) {
	if m.MockErr != nil {
		return nil, m.MockErr
	}
	return m.MockUser, nil
}

func (m *MockGoogleProvider) ProviderName() string {
	return "google"
}

// 2. Test Google Login Redirect & Cookie
func TestOAuthGoogle_LoginRedirect(t *testing.T) {
	_, tokenSvc, repo := newTestService(t)
	mockProvider := &MockGoogleProvider{}
	oauthSvc := &OAuthService{repo: repo, tokenSvc: tokenSvc}
	handler := NewOAuthHandler(mockProvider, oauthSvc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/google/login", nil)
	w := httptest.NewRecorder()

	handler.Login(w, req)

	// Check HTTP Status
	if w.Code != http.StatusTemporaryRedirect {
		t.Errorf("expected redirect status 307, got %d", w.Code)
	}

	// Check Cookie set string (CSRF protection)
	cookie := w.Result().Header.Get("Set-Cookie")
	if !strings.Contains(cookie, "oauth_state") {
		t.Error("expected oauth_state cookie to be set")
	}
}

// 3. Test Google Callback Flow (New User Registration + Token Issue)
func TestOAuthGoogle_Callback_Success(t *testing.T) {
	_, tokenSvc, repo := newTestService(t)

	email := uniqueEmail()
	mockProvider := &MockGoogleProvider{
		MockUser: &OAuthUser{
			ProviderID: "google-uid-123",
			Email:      email,
			FirstName:  "OAuth",
			LastName:   "User",
			Provider:   "google",
		},
	}

	oauthSvc := &OAuthService{repo: repo, tokenSvc: tokenSvc}
	handler := NewOAuthHandler(mockProvider, oauthSvc)

	// Setup fake Request with valid CSRF state state matching cookie
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/google/callback?code=valid-code&state=xyz", nil)
	req.AddCookie(&http.Cookie{Name: "oauth_state", Value: "xyz"})
	w := httptest.NewRecorder()

	handler.Callback(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	// Verify Token Output Structure
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response json: %v", err)
	}

	data := resp["data"].(map[string]any)
	if data["access_token"] == "" || data["refresh_token"] == "" {
		t.Error("expected tokens inside response data wrapper")
	}

	// DB Integrity Check: Check if user was registered natively
	dbUser, err := repo.GetUserByEmail(context.Background(), email)
	if err != nil {
		t.Fatalf("user was not saved to database: %v", err)
	}
	if dbUser.FirstName != "OAuth" {
		t.Errorf("expected firstname OAuth, got %s", dbUser.FirstName)
	}
}

// 4. Test Meta Quest Login (With DevMode Mock Nonce)
func TestOAuthMetaQuest_DevMode_Success(t *testing.T) {
	_, tokenSvc, repo := newTestService(t)

	// Create Service with DevMode enabled natively to target mock nonce logic branch
	oauthSvc := &OAuthService{
		repo:       repo,
		tokenSvc:   tokenSvc,
		devMode:    true,
		httpClient: http.DefaultClient,
	}
	handler := NewMetaQuestHandler(oauthSvc)

	bodyJSON := `{"user_id": "meta-uid-999", "nonce": "mock_development_nonce"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/oauth/meta/quest", bytes.NewBufferString(bodyJSON))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.Login(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}
}
