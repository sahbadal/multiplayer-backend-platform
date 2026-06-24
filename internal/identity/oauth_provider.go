package identity

import (
	"context"
)

// OAuthProvider is the interface every OAuth provider must implement.
type OAuthProvider interface {
	AuthURL(state string) string
	ExchangeUser(ctx context.Context, code string) (*OAuthUser, error)
	ProviderName() string
}

// OAuthUser is the normalized user profile returned by any provider.
// Provider-specific fields are mapped into this common struct.
type OAuthUser struct {
	ProviderID string
	Email      string
	FirstName  string
	LastName   string
	Provider   string // "google" | "meta"
}
