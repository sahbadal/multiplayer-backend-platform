package matchmaker

import (
	"context"
	"fmt"
	"time"

	"aidanwoods.dev/go-paseto"
)

// LocalProvisioner is a GameServerProvisioner that never calls any external
// API — it instantly returns fake connection details. Use this in place of
// EdgegapProvisioner during local development/testing so the full
// queue -> match -> provision -> announce pipeline can be verified without
// needing a real Edgegap account, app, or container image yet.
type LocalProvisioner struct {
	s2sKey      paseto.V4SymmetricKey
	s2sTokenTTL time.Duration
}

func NewLocalProvisioner(s2sKey paseto.V4SymmetricKey, s2sTokenTTL time.Duration) *LocalProvisioner {
	return &LocalProvisioner{s2sKey: s2sKey, s2sTokenTTL: s2sTokenTTL}
}

func (l *LocalProvisioner) Provision(ctx context.Context, req ProvisionRequest) (*ServerHandle, error) {

	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("validate provision request: %w", err)
	}

	s2sToken, err := l.generateS2SToken(req.MatchID)
	if err != nil {
		return nil, fmt.Errorf("generate s2s token: %w", err)
	}

	handle := &ServerHandle{
		ServerID: "local-" + req.MatchID,
		Provider: ProviderLocal,
		IP:       "127.0.0.1",
		Port:     7777,
		S2SToken: s2sToken,
	}

	if err := handle.Validate(); err != nil {
		return nil, fmt.Errorf("validate local server handle: %w", err)
	}

	return handle, nil
}

func (l *LocalProvisioner) Deprovision(ctx context.Context, serverID string) error {
	return nil
}

func (l *LocalProvisioner) generateS2SToken(matchID string) (string, error) {
	tok := paseto.NewToken()
	tok.SetIssuedAt(time.Now())
	tok.SetExpiration(time.Now().Add(l.s2sTokenTTL))
	tok.SetString("match_id", matchID)
	tok.SetString("type", "s2s")
	return tok.V4Encrypt(l.s2sKey, nil), nil
}
