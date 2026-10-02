package matchmaker

import (
	"context"
	"fmt"
	"strings"
)

const (
	ProviderLocal   = "local"
	ProviderEdgegap = "edgegap"
)

type GameServerProvisioner interface {
	Provision(ctx context.Context, req ProvisionRequest) (*ServerHandle, error)
	Deprovision(ctx context.Context, serverID string) error
}

type ProvisionRequest struct {
	MatchID string
	Mode    string
	Players []string
	Region  string
}

func (r ProvisionRequest) Validate() error {
	if strings.TrimSpace(r.MatchID) == "" {
		return fmt.Errorf("match id is required")
	}

	if strings.TrimSpace(r.Mode) == "" {
		return fmt.Errorf("mode is required")
	}

	if strings.TrimSpace(r.Region) == "" {
		return fmt.Errorf("region is required")
	}

	if len(r.Players) == 0 {
		return fmt.Errorf("players are required")
	}

	seen := make(map[string]struct{}, len(r.Players))

	for _, playerID := range r.Players {
		playerID = strings.TrimSpace(playerID)

		if playerID == "" {
			return fmt.Errorf("player id is required")
		}

		if _, exists := seen[playerID]; exists {
			return fmt.Errorf("duplicate player id: %s", playerID)
		}

		seen[playerID] = struct{}{}
	}

	return nil
}

type ServerHandle struct {
	ServerID string
	Provider string
	IP       string
	Port     int
	S2SToken string
}

func (h ServerHandle) Validate() error {
	if strings.TrimSpace(h.ServerID) == "" {
		return fmt.Errorf("server id is required")
	}

	if strings.TrimSpace(h.Provider) == "" {
		return fmt.Errorf("provider is required")
	}

	if strings.TrimSpace(h.IP) == "" {
		return fmt.Errorf("server ip is required")
	}

	if h.Port < 1 || h.Port > 65535 {
		return fmt.Errorf("server port must be between 1 and 65535")
	}

	if strings.TrimSpace(h.S2SToken) == "" {
		return fmt.Errorf("s2s token is required")
	}

	return nil
}
