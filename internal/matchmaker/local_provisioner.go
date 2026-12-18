package matchmaker

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"aidanwoods.dev/go-paseto"
)

// gameServerStopGrace is how long Deprovision waits for a local game server
// process to exit on its own (it usually calls EndMatch itself) before killing it.
const gameServerStopGrace = 5 * time.Second

// LocalProvisioner is a GameServerProvisioner for local development.
//
// By default it starts nothing and instantly returns fake connection details,
// so the queue -> match -> provision -> announce pipeline can be tested
// without an Edgegap account. With WithGameServerProcess it also starts a
// local game server process per match (e.g. cmd/dummy-game-server), using the
// same env var contract as the Edgegap provisioner.
type LocalProvisioner struct {
	s2sKey      paseto.V4SymmetricKey
	s2sTokenTTL time.Duration

	gameServerBin string
	extraEnv      []string

	mu    sync.Mutex
	procs map[string]*localProcess
}

type localProcess struct {
	cmd  *exec.Cmd
	done chan struct{}
}

func NewLocalProvisioner(s2sKey paseto.V4SymmetricKey, s2sTokenTTL time.Duration) *LocalProvisioner {
	return &LocalProvisioner{
		s2sKey:      s2sKey,
		s2sTokenTTL: s2sTokenTTL,
		procs:       make(map[string]*localProcess),
	}
}

// WithGameServerProcess makes Provision start bin for every match.
// extraEnv (KEY=VALUE) is added on top of the match env vars.
func (l *LocalProvisioner) WithGameServerProcess(bin string, extraEnv ...string) *LocalProvisioner {
	l.gameServerBin = bin
	l.extraEnv = extraEnv
	return l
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

	if l.gameServerBin != "" {
		if err := l.startProcess(handle.ServerID, req, s2sToken); err != nil {
			return nil, fmt.Errorf("start local game server: %w", err)
		}
	}

	return handle, nil
}

func (l *LocalProvisioner) startProcess(serverID string, req ProvisionRequest, s2sToken string) error {
	// not exec.CommandContext: the provision ctx ends long before the match does
	cmd := exec.Command(l.gameServerBin)
	cmd.Env = append(baseProcessEnv(), l.extraEnv...)
	cmd.Env = append(cmd.Env,
		"MATCH_ID="+req.MatchID,
		"MATCH_MODE="+req.Mode,
		"MATCH_REGION="+req.Region,
		"EXPECTED_PLAYERS="+strings.Join(req.Players, ","),
		"S2S_TOKEN="+s2sToken,
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return err
	}

	proc := &localProcess{cmd: cmd, done: make(chan struct{})}
	l.mu.Lock()
	l.procs[serverID] = proc
	l.mu.Unlock()

	go func() {
		err := cmd.Wait()
		close(proc.done)
		l.mu.Lock()
		delete(l.procs, serverID)
		l.mu.Unlock()
		slog.Info("local game server exited", "serverID", serverID, "err", err)
	}()

	slog.Info("local game server started", "serverID", serverID, "pid", cmd.Process.Pid)
	return nil
}

// Deprovision stops the local game server process, if one was started.
// It returns at once; the process gets a short grace period to exit by itself.
func (l *LocalProvisioner) Deprovision(ctx context.Context, serverID string) error {
	l.mu.Lock()
	proc, ok := l.procs[serverID]
	l.mu.Unlock()
	if !ok {
		return nil
	}

	go func() {
		select {
		case <-proc.done:
		case <-time.After(gameServerStopGrace):
			if err := proc.cmd.Process.Kill(); err != nil {
				slog.Warn("failed to kill local game server", "serverID", serverID, "err", err)
			}
		}
	}()
	return nil
}

// baseProcessEnv passes only harmless OS variables to the game server.
// The matchmaker's own env holds every service key and must not leak into it.
func baseProcessEnv() []string {
	allowed := map[string]bool{
		"PATH": true, "SYSTEMROOT": true, "TEMP": true, "TMP": true,
		"HOME": true, "USERPROFILE": true, "TZ": true, "MATCH_DURATION": true,
	}
	var env []string
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if allowed[strings.ToUpper(key)] {
			env = append(env, kv)
		}
	}
	return env
}

func (l *LocalProvisioner) generateS2SToken(matchID string) (string, error) {
	tok := paseto.NewToken()
	tok.SetIssuedAt(time.Now())
	tok.SetExpiration(time.Now().Add(l.s2sTokenTTL))
	tok.SetString("match_id", matchID)
	tok.SetString("type", "s2s")
	return tok.V4Encrypt(l.s2sKey, nil), nil
}
