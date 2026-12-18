package matchmaker

import (
	"strings"
	"testing"
	"time"

	"aidanwoods.dev/go-paseto"
)

func TestBaseProcessEnv_DropsSecrets(t *testing.T) {
	t.Setenv("ACCESS_PASETO_KEY", "secret-access")
	t.Setenv("S2S_PASETO_KEY", "secret-s2s")
	t.Setenv("DB_URL", "postgres://secret")
	t.Setenv("MATCH_DURATION", "15s")

	env := strings.Join(baseProcessEnv(), "\n")

	for _, secret := range []string{"secret-access", "secret-s2s", "postgres://secret"} {
		if strings.Contains(env, secret) {
			t.Fatalf("game server env must not contain %q", secret)
		}
	}
	if !strings.Contains(env, "MATCH_DURATION=15s") {
		t.Fatal("MATCH_DURATION must be passed through")
	}
}

func TestLocalProvisioner_NoBinary_StartsNothing(t *testing.T) {
	p := NewLocalProvisioner(paseto.NewV4SymmetricKey(), time.Minute)

	handle, err := p.Provision(t.Context(), ProvisionRequest{
		MatchID: "match-1", Mode: "casual", Region: "local", Players: []string{"u1", "u2"},
	})
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}
	if handle.ServerID != "local-match-1" {
		t.Fatalf("unexpected server id %q", handle.ServerID)
	}
	if len(p.procs) != 0 {
		t.Fatal("no process should be started without a game server binary")
	}
	if err := p.Deprovision(t.Context(), handle.ServerID); err != nil {
		t.Fatalf("Deprovision: %v", err)
	}
}
