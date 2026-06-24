package middleware

import (
	"errors"
	"fmt"
	"time"

	"aidanwoods.dev/go-paseto"
)

const s2sTokenType = "s2s"

type S2STokenService struct {
	key    paseto.V4SymmetricKey
	expiry time.Duration
}

// NewS2STokenService creates a service for issuing and verifying S2S tokens.
// hexKey is a 256-bit symmetric key encoded as hex.
func NewS2STokenService(hexKey string, expiry time.Duration) (*S2STokenService, error) {
	key, err := paseto.V4SymmetricKeyFromHex(hexKey)
	if err != nil {
		return nil, fmt.Errorf("invalid s2s paseto key: %w", err)
	}
	return &S2STokenService{key: key, expiry: expiry}, nil
}

func (s *S2STokenService) Issue(matchID string) (string, error) {
	// build token with standard timestamps and required claims

	tok := paseto.NewToken()
	tok.SetIssuedAt(time.Now())
	tok.SetNotBefore(time.Now())
	tok.SetExpiration(time.Now().Add(s.expiry))
	tok.SetString("type", s2sTokenType)
	tok.SetString("match_id", matchID)

	// encrypt and return the token string
	return tok.V4Encrypt(s.key, nil), nil
}

func (s *S2STokenService) Verify(raw string) (matchID string, err error) {
	// parse and validate local (symmetric) V4 token
	parser := paseto.NewParser()
	tok, err := parser.ParseV4Local(s.key, raw, nil)
	if err != nil {
		return "", fmt.Errorf("invalid s2s token: %w", err)
	}

	// ensure token type and required claim exist
	tokenType, err := tok.GetString("type")
	if err != nil || tokenType != s2sTokenType {
		return "", errors.New("wrong token type")
	}

	matchID, err = tok.GetString("match_id")
	if err != nil {
		return "", errors.New("token missing match_id")
	}

	return matchID, nil
}
