package identity

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"

	"github.com/sahbadal/multiplayer-backend-platform/pkg/utils"
)

type OAuthHandler struct {
	provider OAuthProvider
	svc      *OAuthService
}

func NewOAuthHandler(provider OAuthProvider, svc *OAuthService) *OAuthHandler {
	return &OAuthHandler{provider: provider, svc: svc}
}

// GET /api/v1/auth/oauth/google/login
func (h *OAuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	state, err := generateState()
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err, "Could not initiate login")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "oauth_state",
		Value:    state,
		Path:     "/",
		MaxAge:   300, // 5 minutes
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	http.Redirect(w, r, h.provider.AuthURL(state), http.StatusTemporaryRedirect)
}

// GET /api/v1/auth/oauth/google/callback
func (h *OAuthHandler) Callback(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("oauth_state")
	if err != nil || cookie.Value != r.URL.Query().Get("state") {
		utils.WriteError(w, http.StatusBadRequest, nil, "Invalid state — possible CSRF attack")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:   "oauth_state",
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	})

	code := r.URL.Query().Get("code")
	if code == "" {
		utils.WriteError(w, http.StatusBadRequest, nil, "Missing code from Google")
		return
	}

	oauthUser, err := h.provider.ExchangeUser(r.Context(), code)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err, "Google authentication failed")
		return
	}

	accessToken, refreshToken, err := h.svc.LoginOrRegister(r.Context(), oauthUser)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err, "Login failed")
		return
	}

	utils.WriteJSON(w, http.StatusOK, map[string]any{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
	}, "Logged in with "+h.provider.ProviderName())
}

// POST /api/v1/auth/oauth/meta/quest
func (h *MetaQuestHandler) Login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		UserID string `json:"user_id"`
		Nonce  string `json:"nonce"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		utils.WriteError(w, http.StatusBadRequest, err, "Invalid request body")
		return
	}
	if body.UserID == "" || body.Nonce == "" {
		utils.WriteError(w, http.StatusBadRequest, nil, "user_id and nonce required")
		return
	}

	accessToken, refreshToken, err := h.svc.LoginWithMeta(r.Context(), body.UserID, body.Nonce)
	if err != nil {
		utils.WriteError(w, http.StatusUnauthorized, err, "Meta Quest verification failed")
		return
	}

	utils.WriteJSON(w, http.StatusOK, map[string]any{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
	}, "Logged in with Meta Quest")
}

type MetaQuestHandler struct {
	svc *OAuthService
}

func NewMetaQuestHandler(svc *OAuthService) *MetaQuestHandler {
	return &MetaQuestHandler{svc: svc}
}

// generateState creates a random CSRF state string
func generateState() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(b), nil
}
