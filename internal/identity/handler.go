package identity

import (
	"bytes"
	"errors"
	"io"
	"net/http"

	"github.com/sahbadal/multiplayer-backend-platform/pkg/middleware"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/utils"
)

type AuthHandler struct {
	otp *OTPService
	wa  *WebAuthnService
	tk  *TokenService
	ac  *AccountService
}

func NewAuthHandler(otp *OTPService, wa *WebAuthnService, tk *TokenService, ac *AccountService) *AuthHandler {
	return &AuthHandler{
		otp: otp,
		wa:  wa,
		tk:  tk,
		ac:  ac,
	}
}

// POST /auth/register-init
func (h *AuthHandler) RegisterInit(w http.ResponseWriter, r *http.Request) {
	var payload RegisterInitRequest
	if err := utils.DecodeAndValidate(r, &payload); err != nil {
		utils.WriteValidationError(w, err)
		return
	}

	svcPayload := RegisterPayload{
		FirstName: payload.FirstName,
		LastName:  payload.LastName,
		DOB:       payload.DOB,
		Email:     payload.Email,
	}

	_, err := h.otp.RegisterInit(r.Context(), svcPayload)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, err, err.Error())
		return
	}

	utils.WriteJSON(w, http.StatusOK, nil, "OTP sent to "+payload.Email)
}

// POST /auth/register-verify
func (h *AuthHandler) RegisterVerify(w http.ResponseWriter, r *http.Request) {
	var payload RegisterVerifyRequest

	if err := utils.DecodeAndValidate(r, &payload); err != nil {
		utils.WriteValidationError(w, err)
		return
	}

	// Step 1: Validate OTP and get pending user — no DB write yet
	user, err := h.otp.RegisterVerify(r.Context(), payload.Email, payload.Code)
	if err != nil {
		if errors.Is(err, ErrMaxAttemptsReached) {
			utils.WriteError(w, http.StatusLocked, err, err.Error())
			return
		}
		utils.WriteError(w, http.StatusUnauthorized, err, "Verification failed: Incorrect or expired OTP")
		return
	}

	// Step 2: CreateUser + InsertRefreshToken in one atomic transaction
	var accessToken, refreshToken string
	err = h.otp.Repo().ExecTx(r.Context(), func(txRepo UserRepository) error {
		// Write 1: create user row
		if err := txRepo.CreateUser(r.Context(), user); err != nil {
			return err
		}
		// Write 2: mint tokens using the same tx
		var txErr error
		accessToken, refreshToken, txErr = h.tk.IssueTokenPairTx(r.Context(), txRepo, user)
		return txErr
	})
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err, "Registration failed")
		return
	}

	utils.WriteJSON(w, http.StatusOK, map[string]any{
		"user":          user,
		"access_token":  accessToken,
		"refresh_token": refreshToken,
	}, "Account created")
}

// POST /auth/login-challenge
func (h *AuthHandler) LoginChallenge(w http.ResponseWriter, r *http.Request) {
	var payload LoginChallengeRequest

	if err := utils.DecodeAndValidate(r, &payload); err != nil {
		utils.WriteValidationError(w, err)
		return
	}

	options, err := h.wa.BeginLogin(r.Context(), payload.Email)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, err, "User not found or unavailable")
		return
	}

	utils.WriteJSON(w, http.StatusOK, map[string]any{"challenge": options}, "Challenge generated")
}

// POST /auth/login-verify-passkey
func (h *AuthHandler) LoginVerify(w http.ResponseWriter, r *http.Request) {
	var payload LoginVerifyRequest
	if err := utils.DecodeAndValidate(r, &payload); err != nil {
		utils.WriteValidationError(w, err)
		return
	}

	fidoReq := r.Clone(r.Context())
	fidoReq.Body = io.NopCloser(bytes.NewReader(payload.Credential))

	user, err := h.wa.FinishLogin(r.Context(), payload.Email, fidoReq)
	if err != nil {
		utils.WriteError(w, http.StatusUnauthorized, err, "Authentication failed")
		return
	}

	accessToken, refreshToken, err := h.tk.IssueTokenPair(r.Context(), user)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err, "Token generation failed")
		return
	}

	utils.WriteJSON(w, http.StatusOK, map[string]any{
		"user":          user,
		"access_token":  accessToken,
		"refresh_token": refreshToken,
	}, "Logged in")
}

// POST /auth/webauthn/challenge
func (h *AuthHandler) WebAuthnChallenge(w http.ResponseWriter, r *http.Request) {
	// 1. Authenticate Request
	userID, err := middleware.GetUserID(r.Context())
	if err != nil {
		utils.WriteError(w, http.StatusUnauthorized, err, "Unauthorized")
		return
	}

	// 2. Generate Challenge
	options, err := h.wa.BeginRegistration(r.Context(), userID)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err, "Failed to begin registration")
		return
	}

	utils.WriteJSON(w, http.StatusOK, map[string]any{"challenge": options}, "Challenge generated")
}

// POST /auth/webauthn/register
func (h *AuthHandler) WebAuthnRegister(w http.ResponseWriter, r *http.Request) {
	// 1. Authenticate Request
	userID, err := middleware.GetUserID(r.Context())
	if err != nil {
		utils.WriteError(w, http.StatusUnauthorized, err, "Unauthorized")
		return
	}

	// 2. Complete Registration (The webauthn library parses r.Body natively)
	if err := h.wa.FinishRegistration(r.Context(), userID, r); err != nil {
		utils.WriteError(w, http.StatusBadRequest, err, "Failed to save passkey")
		return
	}

	utils.WriteJSON(w, http.StatusOK, nil, "Passkey registered successfully")
}

// POST /auth/refresh
func (h *AuthHandler) RefreshToken(w http.ResponseWriter, r *http.Request) {
	var payload RefreshRequest
	if err := utils.DecodeAndValidate(r, &payload); err != nil {
		utils.WriteValidationError(w, err)
		return
	}

	accessToken, refreshToken, err := h.tk.Refresh(r.Context(), payload.RefreshToken)
	if err != nil {
		utils.WriteError(w, http.StatusUnauthorized, err, "Could not refresh token")
		return
	}

	utils.WriteJSON(w, http.StatusOK, map[string]any{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
	}, "Token refreshed")
}

// POST /auth/logout
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	var payload LogoutRequest
	if err := utils.DecodeAndValidate(r, &payload); err != nil {
		utils.WriteValidationError(w, err)
		return
	}

	if err := h.tk.Logout(r.Context(), payload.RefreshToken); err != nil {
		if errors.Is(err, ErrNotFound) {
			utils.WriteError(w, http.StatusUnauthorized, err, "Token already revoked or invalid")
			return
		}
		utils.WriteError(w, http.StatusBadRequest, err, "Logout failed")
		return
	}

	utils.WriteJSON(w, http.StatusOK, nil, "Logged out successfully")
}

// POST /auth/logout-all
func (h *AuthHandler) LogoutAll(w http.ResponseWriter, r *http.Request) {
	userID, err := middleware.GetUserID(r.Context())
	if err != nil {
		utils.WriteError(w, http.StatusUnauthorized, err, "Unauthorized")
		return
	}

	if err := h.tk.LogoutAll(r.Context(), userID); err != nil {
		if errors.Is(err, ErrNotFound) {
			utils.WriteError(w, http.StatusUnauthorized, err, "No active sessions found")
			return
		}
		utils.WriteError(w, http.StatusInternalServerError, err, "Logout failed")
		return
	}

	utils.WriteJSON(w, http.StatusOK, nil, "Logged out from all devices")
}

// POST /auth/account (DELETE)
func (h *AuthHandler) DeleteAccount(w http.ResponseWriter, r *http.Request) {
	userID, err := middleware.GetUserID(r.Context())
	if err != nil {
		utils.WriteError(w, http.StatusUnauthorized, err, "Unauthorized")
		return
	}

	if err := h.ac.RequestDeletion(r.Context(), userID); err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err, "Failed to delete account")
		return
	}

	utils.WriteJSON(w, http.StatusOK, nil, "Account scheduled for deletion in 30 days")
}
