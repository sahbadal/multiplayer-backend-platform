package social

import (
	"errors"
	"fmt"

	"aidanwoods.dev/go-paseto"
	config "github.com/sahbadal/multiplayer-backend-platform/config"
)

type AuthService struct {
	accessKey paseto.V4SymmetricKey
}

func NewAuthService(cfg *config.Config) (*AuthService, error) {
	accessKey, err := paseto.V4SymmetricKeyFromHex(cfg.AccessPasetoKey)
	if err != nil {
		return nil, fmt.Errorf("invalid paseto key: %w", err)
	}
	return &AuthService{accessKey: accessKey}, nil
}

func (a *AuthService) VerifyToken(tokenString string) (string, error) {
	parser := paseto.NewParser()
	parser.AddRule(paseto.NotExpired())

	tok, err := parser.ParseV4Local(a.accessKey, tokenString, nil)
	if err != nil {
		return "", fmt.Errorf("invalid token: %w", err)
	}

	// Type check
	tokenType, err := tok.GetString("type")
	if err != nil || tokenType != "access" {
		return "", errors.New("invalid token type")
	}

	id, err := tok.GetString("id")
	if err != nil {
		return "", errors.New("id claim missing in token")
	}

	if id == "" {
		return "", errors.New("id claim is empty")
	}

	return id, nil
}
