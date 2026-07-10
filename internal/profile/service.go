package profile

import (
	"context"
	"fmt"
	"time"

	"aidanwoods.dev/go-paseto"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
)

// Interface definition for ProfileService
type ProfileManager interface {
	LoadInitState(ctx context.Context, userID string) (*InitStateResponse, error)
	InvalidateCache(ctx context.Context, userID string) error
	VerifyToken(tokenString string) (string, error)
	GetInventory(ctx context.Context, userID, itemType string, equippedOnly bool, limit, offset int) ([]InventoryItem, error)
	EquipItem(ctx context.Context, userID, inventoryItemID string) (*InventoryItem, error)
	UnequipItem(ctx context.Context, userID, inventoryItemID string) (*InventoryItem, error)
	UseItem(ctx context.Context, userID, inventoryItemID string, quantity int) (int, error)
	GetMatchmakingStats(ctx context.Context, userID string) (*PlayerStats, error)
	UpdateUsername(ctx context.Context, userID, username string) (*PlayerProfile, error)
	UpdateAvatarData(ctx context.Context, userID, avatarData string) (*PlayerProfile, error)
	GrantReward(ctx context.Context, userID string, req GrantRewardRequest) (*GrantRewardResponse, error)
}

// Concrete struct
type ProfileService struct {
	repo       PlayerRepository
	cache      cache.SessionStore
	profileTTL time.Duration
	accessKey  paseto.V4SymmetricKey
}

func NewProfileService(
	repo PlayerRepository,
	store cache.SessionStore,
	profileTTL time.Duration,
	accessKey paseto.V4SymmetricKey,
) *ProfileService {
	return &ProfileService{
		repo:       repo,
		cache:      store,
		profileTTL: profileTTL,
		accessKey:  accessKey,
	}
}

// Compile time check
var _ ProfileManager = (*ProfileService)(nil)

// verifyToken validates the provided PASETO token and extracts the user ID claim
func (s *ProfileService) VerifyToken(tokenString string) (string, error) {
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
