package identity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	config "github.com/sahbadal/multiplayer-backend-platform/config"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
)

// WebAuthnService manages the WebAuthn registration and authentication flows.
type WebAuthnService struct {
	repo                 UserRepository
	session              cache.SessionStore
	webAuthn             *webauthn.WebAuthn
	webAuthnLoginTimeout time.Duration
	webAuthnRegTimeout   time.Duration
}

// NewWebAuthnService initializes the WebAuthnService with the necessary dependencies
func NewWebAuthnService(cfg *config.Config, repo UserRepository, store cache.SessionStore) (*WebAuthnService, error) {
	wconfig := &webauthn.Config{
		RPDisplayName: "Game Portal",
		RPID:          "localhost",
		RPOrigins:     cfg.AllowedOrigins,
	}

	w, err := webauthn.New(wconfig)
	if err != nil {
		return nil, fmt.Errorf("webauthn init error: %w", err)
	}

	return &WebAuthnService{
		repo:                 repo,
		session:              store,
		webAuthn:             w,
		webAuthnLoginTimeout: cfg.WebAuthnLoginTimeout,
		webAuthnRegTimeout:   cfg.WebAuthnRegTimeout,
	}, nil
}

// BeginLogin fetches the user's registered passkeys, creates a WebAuthn assertion
// challenge, and stores the session in Valkey for the subsequent FinishLogin call.
func (s *WebAuthnService) BeginLogin(ctx context.Context, email string) (*protocol.CredentialAssertion, error) {
	user, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, ErrUserNotFound
	}

	// Account deletion pending — logging in reactivates it
	if user.DeletedAt != nil {
		if err := s.repo.CancelAccountDeletion(ctx, user.ID); err != nil {
			return nil, fmt.Errorf("reactivate account: %w", err)
		}
		user.DeletedAt = nil
	}

	dbCreds, _ := s.repo.GetCredentialsByUserID(ctx, user.ID)

	// Map DB credentials to the webauthn library format
	var parsedCreds []webauthn.Credential
	for _, c := range dbCreds {
		parsedCreds = append(parsedCreds, webauthn.Credential{
			ID:        c.CredentialID,
			PublicKey: c.PublicKey,
			Authenticator: webauthn.Authenticator{
				SignCount: uint32(c.SignCount),
			},
			Flags: webauthn.CredentialFlags{
				BackupEligible: c.BackupEligible,
				BackupState:    c.BackupState,
			},
		})
	}

	wUser := &webAuthnUser{
		id:          []byte(user.ID),
		name:        user.Email,
		dName:       fmt.Sprintf("%s %s", user.FirstName, user.LastName),
		credentials: parsedCreds,
	}

	options, session, err := s.webAuthn.BeginLogin(wUser)
	if err != nil {
		return nil, err
	}

	// Persist the challenge session for 2 minutes — enough time to complete the gesture
	sessionJSON, _ := json.Marshal(session)
	if err := s.session.Set(ctx, keyWebAuthnLogin(email), string(sessionJSON), s.webAuthnLoginTimeout); err != nil {
		return nil, fmt.Errorf("session error: %w", err)
	}

	return options, nil
}

// FinishLogin verifies the signed WebAuthn assertion, updates the authenticator
// sign count to prevent replay attacks, and issues a fresh token pair.
func (s *WebAuthnService) FinishLogin(ctx context.Context, email string, r *http.Request) (*User, error) {
	user, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, ErrUserNotFound
	}

	// Retrieve the challenge session stored during BeginLogin
	key := keyWebAuthnLogin(email)
	sessionJSON, err := s.session.Get(ctx, key)
	if err != nil {
		return nil, errors.New("login session expired")
	}

	var session webauthn.SessionData
	json.Unmarshal([]byte(sessionJSON), &session)

	dbCreds, _ := s.repo.GetCredentialsByUserID(ctx, user.ID)

	var parsedCreds []webauthn.Credential
	for _, c := range dbCreds {
		parsedCreds = append(parsedCreds, webauthn.Credential{
			ID:        c.CredentialID,
			PublicKey: c.PublicKey,
			Authenticator: webauthn.Authenticator{
				SignCount: uint32(c.SignCount),
			},
			Flags: webauthn.CredentialFlags{
				BackupEligible: c.BackupEligible,
				BackupState:    c.BackupState,
			},
		})
	}

	wUser := &webAuthnUser{
		id:          []byte(user.ID),
		name:        user.Email,
		dName:       fmt.Sprintf("%s %s", user.FirstName, user.LastName),
		credentials: parsedCreds,
	}

	credential, err := s.webAuthn.FinishLogin(wUser, session, r)
	if err != nil {
		return nil, fmt.Errorf("verification failed: %w", err)
	}

	// Update the sign count — prevents the same assertion from being replayed
	if err := s.repo.UpdateSignCount(ctx, credential.ID, int64(credential.Authenticator.SignCount)); err != nil {
		return nil, fmt.Errorf("sign count update failed: %w", err)
	}

	return user, nil
}

// BeginRegistration generates a WebAuthn credential creation challenge for an
// already-authenticated user and stores the session in Valkey.
func (s *WebAuthnService) BeginRegistration(ctx context.Context, userID string) (*protocol.CredentialCreation, error) {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, ErrUserNotFound
	}

	wUser := &webAuthnUser{
		id:    []byte(user.ID),
		name:  user.Email,
		dName: fmt.Sprintf("%s %s", user.FirstName, user.LastName),
	}

	options, session, err := s.webAuthn.BeginRegistration(wUser)
	if err != nil {
		return nil, err
	}

	// Keep the session alive for 5 minutes to allow for slow authenticators
	sessionJSON, _ := json.Marshal(session)
	if err := s.session.Set(ctx, keyWebAuthnReg(user.ID), string(sessionJSON), s.webAuthnRegTimeout); err != nil {
		return nil, fmt.Errorf("session error: %w", err)
	}

	return options, nil
}

// FinishRegistration verifies the attestation response from the browser,
// persists the new credential to Postgres, and cleans up the Valkey session.
func (s *WebAuthnService) FinishRegistration(ctx context.Context, userID string, r *http.Request) error {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return ErrUserNotFound
	}

	sessionJSON, err := s.session.Get(ctx, keyWebAuthnReg(userID))
	if err != nil {
		return errors.New("registration session expired")
	}

	var session webauthn.SessionData
	json.Unmarshal([]byte(sessionJSON), &session)

	wUser := &webAuthnUser{
		id:    []byte(user.ID),
		name:  user.Email,
		dName: fmt.Sprintf("%s %s", user.FirstName, user.LastName),
	}

	credential, err := s.webAuthn.FinishRegistration(wUser, session, r)
	if err != nil {
		return fmt.Errorf("passkey registration failed: %w", err)
	}

	// Prefer the canonical User-Agent header spelling
	userAgent := r.Header.Get("User-Agent")
	if userAgent == "" {
		userAgent = r.Header.Get("user-agent")
	}

	dbCred := &Credential{
		UserID:         user.ID,
		CredentialID:   credential.ID,
		PublicKey:      credential.PublicKey,
		SignCount:      int64(credential.Authenticator.SignCount),
		DeviceName:     getDeviceName(userAgent),
		BackupEligible: credential.Flags.BackupEligible,
		BackupState:    credential.Flags.BackupState,
	}

	if err := s.repo.CreateCredential(ctx, dbCred); err != nil {
		return fmt.Errorf("failed to save credential: %w", err)
	}

	// Remove the one-time session from Valkey
	s.session.Delete(ctx, keyWebAuthnReg(userID))

	return nil
}

// Internal WebAuthn helpers

// webAuthnUser adapts our User model to the interface required by go-webauthn.
type webAuthnUser struct {
	id          []byte
	name        string
	dName       string
	credentials []webauthn.Credential
}

func (u *webAuthnUser) WebAuthnID() []byte                         { return u.id }
func (u *webAuthnUser) WebAuthnName() string                       { return u.name }
func (u *webAuthnUser) WebAuthnDisplayName() string                { return u.dName }
func (u *webAuthnUser) WebAuthnCredentials() []webauthn.Credential { return u.credentials }

// getDeviceName parses a User-Agent string into a human-readable label
// such as "Chrome on Windows" or "Safari on iOS".
func getDeviceName(ua string) string {
	if ua == "" {
		return "Unknown Device"
	}

	os := "Unknown OS"
	switch {
	case strings.Contains(ua, "Windows"):
		os = "Windows"
	case strings.Contains(ua, "Mac OS X"):
		os = "macOS"
	case strings.Contains(ua, "Android"):
		os = "Android"
	case strings.Contains(ua, "iPhone"), strings.Contains(ua, "iPad"):
		os = "iOS"
	case strings.Contains(ua, "Linux"):
		os = "Linux"
	}

	browser := "Unknown Browser"
	switch {
	case strings.Contains(ua, "Edg/"):
		browser = "Edge"
	case strings.Contains(ua, "Chrome/"):
		browser = "Chrome"
	case strings.Contains(ua, "Firefox/"):
		browser = "Firefox"
	case strings.Contains(ua, "Safari/") && !strings.Contains(ua, "Chrome/"):
		browser = "Safari"
	}

	if os == "Unknown OS" && browser == "Unknown Browser" {
		return "Unknown Device"
	}

	return fmt.Sprintf("%s on %s", browser, os)
}
