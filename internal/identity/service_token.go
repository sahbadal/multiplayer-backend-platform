package identity

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"aidanwoods.dev/go-paseto"
	config "github.com/sahbadal/multiplayer-backend-platform/config"
)

// NewTokenService initializes a new TokenService with the given configuration and repository.
type TokenService struct {
	repo               UserRepository
	accessKey          paseto.V4SymmetricKey
	refreshKey         paseto.V4SymmetricKey
	accessTokenExpiry  time.Duration
	refreshTokenExpiry time.Duration
}

func NewTokenService(cfg *config.Config, repo UserRepository) (*TokenService, error) {
	accessKey, err := paseto.V4SymmetricKeyFromHex(cfg.AccessPasetoKey)
	if err != nil {
		return nil, fmt.Errorf("invalid access paseto key: %w", err)
	}

	refreshKey, err := paseto.V4SymmetricKeyFromHex(cfg.RefreshPasetoKey)
	if err != nil {
		return nil, fmt.Errorf("invalid refresh paseto key: %w", err)
	}

	return &TokenService{
		repo:               repo,
		accessKey:          accessKey,
		refreshKey:         refreshKey,
		accessTokenExpiry:  cfg.AccessTokenExpiry,
		refreshTokenExpiry: cfg.RefreshTokenExpiry,
	}, nil
}

// generateAccessToken mints a short-lived PASETO v4 local token.
func (s *TokenService) generateAccessToken(user *User) (string, error) {
	tok := paseto.NewToken()
	tok.SetIssuedAt(time.Now())
	tok.SetNotBefore(time.Now())
	tok.SetExpiration(time.Now().Add(s.accessTokenExpiry))
	tok.SetString("id", user.ID)
	tok.SetString("email", user.Email)
	tok.SetString("type", "access")

	return tok.V4Encrypt(s.accessKey, nil), nil
}

// generateRefreshToken mints a long-lived PASETO v4 local token.
func (s *TokenService) generateRefreshToken(ctx context.Context, user *User) (string, error) {
	tok := paseto.NewToken()
	tok.SetIssuedAt(time.Now())
	tok.SetNotBefore(time.Now())
	tok.SetExpiration(time.Now().Add(s.refreshTokenExpiry))
	tok.SetString("id", user.ID)
	tok.SetString("type", "refresh")

	raw := tok.V4Encrypt(s.refreshKey, nil)

	hash := hashToken(raw)
	expiresAt := time.Now().Add(s.refreshTokenExpiry)

	if err := s.repo.InsertRefreshToken(ctx, user.ID, hash, expiresAt); err != nil {
		return "", fmt.Errorf("store refresh token: %w", err)
	}

	return raw, nil
}

// issueTokenPair generates both an access token and a refresh token in one call.
// Used by RegisterVerify and FinishLogin.
func (s *TokenService) IssueTokenPair(ctx context.Context, user *User) (string, string, error) {
	accessToken, err := s.generateAccessToken(user)
	if err != nil {
		return "", "", err
	}

	refreshToken, err := s.generateRefreshToken(ctx, user)
	if err != nil {
		return "", "", err
	}

	return accessToken, refreshToken, nil
}

// IssueTokenPairTx issues a token pair using a tx-wrapped repo.
// Called during registration so CreateUser and InsertRefreshToken
// happen inside the same atomic transaction.
func (s *TokenService) IssueTokenPairTx(ctx context.Context, txRepo UserRepository, user *User) (string, string, error) {
	accessToken, err := s.generateAccessToken(user)
	if err != nil {
		return "", "", err
	}

	// Mint refresh token
	tok := paseto.NewToken()
	tok.SetIssuedAt(time.Now())
	tok.SetNotBefore(time.Now())
	tok.SetExpiration(time.Now().Add(s.refreshTokenExpiry))
	tok.SetString("id", user.ID)
	tok.SetString("type", "refresh")
	raw := tok.V4Encrypt(s.refreshKey, nil)

	// Store hash using the tx-wrapped repo — same transaction as CreateUser
	hash := hashToken(raw)
	if err := txRepo.InsertRefreshToken(ctx, user.ID, hash, time.Now().Add(s.refreshTokenExpiry)); err != nil {
		return "", "", fmt.Errorf("store refresh token in tx: %w", err)
	}

	return accessToken, raw, nil
}

// VerifyToken validates a PASETO access token and returns the user ID it carries.
// Called by the auth middleware on every protected request.
func (s *TokenService) VerifyToken(tokenString string) (string, error) {
	parser := paseto.NewParser()
	tok, err := parser.ParseV4Local(s.accessKey, tokenString, nil)
	if err != nil {
		return "", fmt.Errorf("invalid token: %w", err)
	}

	// Reject refresh tokens being used as access tokens
	tokenType, err := tok.GetString("type")
	if err != nil || tokenType != "access" {
		return "", errors.New("invalid token type")
	}

	id, err := tok.GetString("id")
	if err != nil {
		return "", errors.New("token missing user id")
	}

	return id, nil
}

// Refresh validates the incoming refresh token, rotates it (revoke old, issue new),
// and returns a fresh token pair. If a revoked token is replayed, all sessions for
// that user are immediately invalidated as a security precaution.
func (s *TokenService) Refresh(ctx context.Context, rawRefreshToken string) (string, string, error) {
	parser := paseto.NewParser()
	tok, err := parser.ParseV4Local(s.refreshKey, rawRefreshToken, nil)
	if err != nil {
		return "", "", errors.New("invalid refresh token")
	}

	tokenType, _ := tok.GetString("type")
	if tokenType != "refresh" {
		return "", "", errors.New("wrong token type")
	}

	userID, err := tok.GetString("id")
	if err != nil {
		return "", "", errors.New("token missing user id")
	}

	// Check the DB — if the hash is not found the token was already rotated or revoked
	hash := hashToken(rawRefreshToken)
	rt, err := s.repo.GetRefreshToken(ctx, hash)
	if errors.Is(err, ErrNotFound) {
		// Possible token theft — nuke every session for this user
		_ = s.repo.RevokeAllUserTokens(ctx, userID)
		return "", "", ErrTokenAlreadyUsed
	}
	if err != nil {
		return "", "", fmt.Errorf("db error: %w", err)
	}

	// Rotate — the old token must never be usable again
	if err := s.repo.RevokeRefreshToken(ctx, rt.TokenHash); err != nil {
		return "", "", fmt.Errorf("revoke old token: %w", err)
	}

	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return "", "", ErrUserNotFound
	}

	return s.IssueTokenPair(ctx, user)
}

// Logout revokes the refresh token for the current device.
func (s *TokenService) Logout(ctx context.Context, rawRefreshToken string) error {
	if rawRefreshToken == "" {
		return errors.New("refresh_token is required")
	}
	hash := hashToken(rawRefreshToken)
	err := s.repo.RevokeRefreshToken(ctx, hash)
	if errors.Is(err, ErrNotFound) {
		return ErrInvalidToken
	}
	return err
}

// LogoutAll revokes every active refresh token for a user across all devices.
func (s *TokenService) LogoutAll(ctx context.Context, userID string) error {
	return s.repo.RevokeAllUserTokens(ctx, userID)
}

// hashToken returns the SHA-256 hex digest of a raw token string.
// Only the hash is persisted — the raw token is never stored.
func hashToken(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}
