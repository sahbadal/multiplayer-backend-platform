package identity

import (
	"context"
	"fmt"
)

// AccountService handles account lifecycle operations like soft-deletion.
type AccountService struct {
	repo UserRepository
}

func NewAccountService(repo UserRepository) *AccountService {
	return &AccountService{repo: repo}
}

// RequestDeletion marks the account for deletion (sets deleted_at = NOW()).
// The account enters a 30-day grace period — logging back in during this
// window automatically reactivates it (see BeginLogin's reactivation check).
func (s *AccountService) RequestDeletion(ctx context.Context, userID string) error {
	if err := s.repo.RequestAccountDeletion(ctx, userID); err != nil {
		return fmt.Errorf("request deletion: %w", err)
	}
	if err := s.repo.RevokeAllUserTokens(ctx, userID); err != nil {
		return fmt.Errorf("revoke tokens after deletion: %w", err)
	}
	return nil
}
