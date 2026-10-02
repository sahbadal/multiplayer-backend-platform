package middleware

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"aidanwoods.dev/go-paseto"
)

const (
	s2sTokenType   = "s2s"
	joinTicketType = "join"
)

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

// Issue creates an S2S token for the game server of matchID.
func (s *S2STokenService) Issue(matchID string) (string, error) {
	if strings.TrimSpace(matchID) == "" {
		return "", errors.New("match id is required")
	}

	now := time.Now()
	tok := paseto.NewToken()
	tok.SetIssuedAt(now)
	tok.SetNotBefore(now)
	tok.SetExpiration(now.Add(s.expiry))
	tok.SetString("type", s2sTokenType)
	tok.SetString("match_id", matchID)

	return tok.V4Encrypt(s.key, nil), nil
}

// Verify checks an S2S token and returns its match_id.
func (s *S2STokenService) Verify(raw string) (matchID string, err error) {
	tok, err := s.parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid s2s token: %w", err)
	}

	tokenType, err := tok.GetString("type")
	if err != nil || tokenType != s2sTokenType {
		return "", errors.New("wrong token type")
	}

	matchID, err = tok.GetString("match_id")
	if err != nil || matchID == "" {
		return "", errors.New("token missing match_id")
	}

	return matchID, nil
}

// IssueJoinTicket creates a short-lived ticket that lets userID join matchID.
func (s *S2STokenService) IssueJoinTicket(matchID, userID string, ttl time.Duration) (string, error) {
	if strings.TrimSpace(matchID) == "" {
		return "", errors.New("match id is required")
	}
	if strings.TrimSpace(userID) == "" {
		return "", errors.New("user id is required")
	}
	if ttl <= 0 {
		return "", errors.New("join ticket ttl must be positive")
	}

	now := time.Now()
	tok := paseto.NewToken()
	tok.SetIssuedAt(now)
	tok.SetNotBefore(now)
	tok.SetExpiration(now.Add(ttl))
	tok.SetString("type", joinTicketType)
	tok.SetString("match_id", matchID)
	tok.SetString("user_id", userID)

	return tok.V4Encrypt(s.key, nil), nil
}

// VerifyJoinTicket checks a join ticket and returns its match_id and user_id.
func (s *S2STokenService) VerifyJoinTicket(raw string) (matchID, userID string, err error) {
	tok, err := s.parse(raw)
	if err != nil {
		return "", "", fmt.Errorf("invalid join ticket: %w", err)
	}

	tokenType, err := tok.GetString("type")
	if err != nil || tokenType != joinTicketType {
		return "", "", errors.New("wrong token type")
	}

	matchID, err = tok.GetString("match_id")
	if err != nil || matchID == "" {
		return "", "", errors.New("ticket missing match_id")
	}

	userID, err = tok.GetString("user_id")
	if err != nil || userID == "" {
		return "", "", errors.New("ticket missing user_id")
	}

	return matchID, userID, nil
}

// parse decrypts the token and rejects it if expired.
// (Only NotExpired, not ValidAt: tokens minted by the provisioners don't set nbf.)
func (s *S2STokenService) parse(raw string) (*paseto.Token, error) {
	parser := paseto.NewParser()
	parser.AddRule(paseto.NotExpired())
	return parser.ParseV4Local(s.key, raw, nil)
}
