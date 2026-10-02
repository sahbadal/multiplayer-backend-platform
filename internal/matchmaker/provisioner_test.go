package matchmaker

import (
	"strings"
	"testing"
)

func TestProvisionRequestValidate(t *testing.T) {
	tests := []struct {
		name    string
		request ProvisionRequest
		wantErr string
	}{
		{
			name: "valid request",
			request: ProvisionRequest{
				MatchID: "match-1",
				Mode:    "casual",
				Region:  "asia",
				Players: []string{"user-1", "user-2"},
			},
		},
		{
			name: "missing match id",
			request: ProvisionRequest{
				Mode:    "casual",
				Region:  "asia",
				Players: []string{"user-1"},
			},
			wantErr: "match id is required",
		},
		{
			name: "missing mode",
			request: ProvisionRequest{
				MatchID: "match-1",
				Region:  "asia",
				Players: []string{"user-1"},
			},
			wantErr: "mode is required",
		},
		{
			name: "missing region",
			request: ProvisionRequest{
				MatchID: "match-1",
				Mode:    "casual",
				Players: []string{"user-1"},
			},
			wantErr: "region is required",
		},
		{
			name: "missing players",
			request: ProvisionRequest{
				MatchID: "match-1",
				Mode:    "casual",
				Region:  "asia",
			},
			wantErr: "players are required",
		},
		{
			name: "empty player id",
			request: ProvisionRequest{
				MatchID: "match-1",
				Mode:    "casual",
				Region:  "asia",
				Players: []string{"user-1", " "},
			},
			wantErr: "player id is required",
		},
		{
			name: "duplicate player id",
			request: ProvisionRequest{
				MatchID: "match-1",
				Mode:    "casual",
				Region:  "asia",
				Players: []string{"user-1", "user-1"},
			},
			wantErr: "duplicate player id",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.request.Validate()

			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("expected no error, got %v", err)
				}
				return
			}

			if err == nil {
				t.Fatalf("expected error containing %q", tt.wantErr)
			}

			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("expected error containing %q, got %v", tt.wantErr, err)
			}
		})
	}
}

func TestServerHandleValidate(t *testing.T) {
	tests := []struct {
		name    string
		handle  ServerHandle
		wantErr string
	}{
		{
			name: "valid handle",
			handle: ServerHandle{
				ServerID: "server-1",
				Provider: ProviderLocal,
				IP:       "127.0.0.1",
				Port:     7777,
				S2SToken: "token",
			},
		},
		{
			name: "missing server id",
			handle: ServerHandle{
				Provider: ProviderLocal,
				IP:       "127.0.0.1",
				Port:     7777,
				S2SToken: "token",
			},
			wantErr: "server id is required",
		},
		{
			name: "missing provider",
			handle: ServerHandle{
				ServerID: "server-1",
				IP:       "127.0.0.1",
				Port:     7777,
				S2SToken: "token",
			},
			wantErr: "provider is required",
		},
		{
			name: "missing ip",
			handle: ServerHandle{
				ServerID: "server-1",
				Provider: ProviderLocal,
				Port:     7777,
				S2SToken: "token",
			},
			wantErr: "server ip is required",
		},
		{
			name: "invalid port",
			handle: ServerHandle{
				ServerID: "server-1",
				Provider: ProviderLocal,
				IP:       "127.0.0.1",
				Port:     0,
				S2SToken: "token",
			},
			wantErr: "server port must be between",
		},
		{
			name: "missing token",
			handle: ServerHandle{
				ServerID: "server-1",
				Provider: ProviderLocal,
				IP:       "127.0.0.1",
				Port:     7777,
			},
			wantErr: "s2s token is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.handle.Validate()

			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("expected no error, got %v", err)
				}
				return
			}

			if err == nil {
				t.Fatalf("expected error containing %q", tt.wantErr)
			}

			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("expected error containing %q, got %v", tt.wantErr, err)
			}
		})
	}
}
