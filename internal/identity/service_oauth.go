package identity

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	config "github.com/sahbadal/multiplayer-backend-platform/config"
)

type OAuthService struct {
	repo          UserRepository
	tokenSvc      *TokenService
	metaAppID     string
	metaAppSecret string
	devMode       bool
	httpClient    *http.Client
}

func NewOAuthService(cfg *config.Config, repo UserRepository, tokenSvc *TokenService) *OAuthService {
	return &OAuthService{
		repo:          repo,
		tokenSvc:      tokenSvc,
		metaAppID:     cfg.MetaAppID,
		metaAppSecret: cfg.MetaAppSecret,
		devMode:       cfg.DevMode,
		httpClient:    &http.Client{Timeout: cfg.MetaAPITimeout},
	}
}

// LoginOrRegister takes a verified OAuthUser and either:
// - logs them in if email already exists in DB
// - registers them as a new user if not
// Returns PASETO token pair either way.
func (s *OAuthService) LoginOrRegister(ctx context.Context, ou *OAuthUser) (accessToken, refreshToken string, err error) {
	user, err := s.repo.GetUserByEmail(ctx, ou.Email)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return "", "", fmt.Errorf("db lookup: %w", err)
	}

	if errors.Is(err, ErrNotFound) {
		newUser := &User{
			Email:     ou.Email,
			FirstName: ou.FirstName,
			LastName:  ou.LastName,
			DOB:       nil,
		}

		var at, rt string
		txErr := s.repo.ExecTx(ctx, func(txRepo UserRepository) error {
			if err := txRepo.CreateUser(ctx, newUser); err != nil {
				return err
			}
			at, rt, err = s.tokenSvc.IssueTokenPairTx(ctx, txRepo, newUser)
			return err
		})
		if txErr != nil {
			return "", "", fmt.Errorf("oauth register: %w", txErr)
		}
		return at, rt, nil
	}

	if user.DeletedAt != nil {
		if err := s.repo.CancelAccountDeletion(ctx, user.ID); err != nil {
			return "", "", fmt.Errorf("reactivate account: %w", err)
		}
		user.DeletedAt = nil
	}

	at, rt, err := s.tokenSvc.IssueTokenPair(ctx, user)
	if err != nil {
		return "", "", fmt.Errorf("oauth login: %w", err)
	}
	return at, rt, nil
}
