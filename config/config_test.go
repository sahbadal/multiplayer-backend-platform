package config

import (
	"strings"
	"testing"
)

func TestValidateMatchmaker(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Config
		wantErr string // empty = no error expected
	}{
		{
			name: "local provider needs nothing else",
			cfg:  Config{MatchmakerProvider: MatchmakerProviderLocal},
		},
		{
			name: "edgegap provider with all settings",
			cfg: Config{
				MatchmakerProvider: MatchmakerProviderEdgegap,
				EdgegapAPIKey:      "key",
				EdgegapAppName:     "app",
				EdgegapVersionName: "v1",
			},
		},
		{
			name:    "edgegap provider missing settings",
			cfg:     Config{MatchmakerProvider: MatchmakerProviderEdgegap, EdgegapAppName: "app"},
			wantErr: "EDGEGAP_API_KEY, EDGEGAP_VERSION_NAME",
		},
		{
			name:    "unknown provider (typo)",
			cfg:     Config{MatchmakerProvider: "edgegapp"},
			wantErr: "MATCHMAKER_PROVIDER",
		},
		{
			name:    "empty provider",
			cfg:     Config{},
			wantErr: "MATCHMAKER_PROVIDER",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.ValidateMatchmaker()

			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("expected no error, got %v", err)
				}
				return
			}

			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("expected error containing %q, got %q", tt.wantErr, err.Error())
			}
		})
	}
}
