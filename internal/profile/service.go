package profile

import (
	"context"
	"fmt"
	"time"

	"aidanwoods.dev/go-paseto"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
)

// Interface definition for MetaService
type MetaManager interface {
	LoadInitState(ctx context.Context, userID string) (*InitStateResponse, error)
	InvalidateCache(ctx context.Context, userID string) error
	VerifyToken(tokenString string) (string, error)
}

// Concrete struct
type MetaService struct {
	repo       PlayerRepository
	cache      cache.SessionStore
	profileTTL time.Duration
	accessKey  paseto.V4SymmetricKey
}

func NewMetaService(
	repo PlayerRepository,
	store cache.SessionStore,
	profileTTL time.Duration,
	accessKey paseto.V4SymmetricKey,
) *MetaService {
	return &MetaService{
		repo:       repo,
		cache:      store,
		profileTTL: profileTTL,
		accessKey:  accessKey,
	}
}

// Compile time check
var _ MetaManager = (*MetaService)(nil)

// verifyToken validates the provided PASETO token and extracts the user ID claim
func (s *MetaService) VerifyToken(tokenString string) (string, error) {
	parser := paseto.NewParser()
	parser.AddRule(paseto.NotExpired())

	token, err := parser.ParseV4Local(s.accessKey, tokenString, nil)
	if err != nil {
		return "", fmt.Errorf("invalid access token: %w", err)
	}

	userID, err := token.GetString("id")
	if err != nil {
		return "", fmt.Errorf("missing id claim: %w", err)
	}
	return userID, nil
}
