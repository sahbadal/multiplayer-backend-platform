package identity

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

var ErrMetaRejected = errors.New("meta nonce validation rejected")

const oculusNonceValidateURL = "https://graph.oculus.com/user_nonce_validate"

// verifyMetaNonce validates the user_id and nonce with the Oculus Graph API.
func (s *OAuthService) verifyMetaNonce(ctx context.Context, metaUserID, nonce string) (*OAuthUser, error) {
	// Dev mode — test without a real Quest device
	if s.devMode && nonce == "mock_development_nonce" {
		return &OAuthUser{
			ProviderID: metaUserID,
			FirstName:  "DevUser_" + metaUserID,
			LastName:   "",
			Email:      fmt.Sprintf("meta_%s@meta.quest", metaUserID),
			Provider:   "meta",
		}, nil
	}

	// Real verification — Oculus Graph API.
	accessToken := fmt.Sprintf("OC|%s|%s", s.metaAppID, s.metaAppSecret)

	formData := url.Values{}
	formData.Set("access_token", accessToken)
	formData.Set("nonce", nonce)
	formData.Set("user_id", metaUserID)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, oculusNonceValidateURL, bytes.NewBufferString(formData.Encode()))
	if err != nil {
		return nil, fmt.Errorf("build oculus request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("oculus api request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("oculus api status: %d", resp.StatusCode)
	}

	var result struct {
		IsValid bool   `json:"is_valid"`
		UserID  string `json:"user_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("oculus response decode: %w", err)
	}

	if !result.IsValid || result.UserID != metaUserID {
		return nil, ErrMetaRejected
	}

	return &OAuthUser{
		ProviderID: result.UserID,
		FirstName:  "OculusPlayer_" + result.UserID,
		LastName:   "",
		Email:      fmt.Sprintf("meta_%s@meta.quest", result.UserID),
		Provider:   "meta",
	}, nil
}

// LoginWithMeta verifies the Quest device's nonce and logs in or registers
func (s *OAuthService) LoginWithMeta(ctx context.Context, userID, nonce string) (accessToken, refreshToken string, err error) {
	oauthUser, err := s.verifyMetaNonce(ctx, userID, nonce)
	if err != nil {
		return "", "", err
	}
	return s.LoginOrRegister(ctx, oauthUser)
}
