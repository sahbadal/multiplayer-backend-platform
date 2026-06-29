package matchmaker

import "context"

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

type ServerHandle struct {
	ServerID string
	IP       string
	Port     int
	S2SToken string
}
