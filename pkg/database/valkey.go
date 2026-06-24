package database

import (
	"context"
	"fmt"

	config "github.com/sahbadal/multiplayer-backend-platform/config"
	"github.com/valkey-io/valkey-go"
)

func NewValkey(ctx context.Context, cfg *config.Config) (valkey.Client, error) {

	client, err := valkey.NewClient(valkey.ClientOption{
		InitAddress: []string{cfg.ValkeyAddr},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create valkey client: %w", err)
	}

	// Verify connection
	if err := client.Do(ctx, client.B().Ping().Build()).Error(); err != nil {
		return nil, fmt.Errorf("valkey ping failed: %w", err)
	}

	return client, nil
}
