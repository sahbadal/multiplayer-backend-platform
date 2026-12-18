package testutil

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"aidanwoods.dev/go-paseto"
	"github.com/joho/godotenv"

	config "github.com/sahbadal/multiplayer-backend-platform/config"
)

var loadEnvOnce sync.Once

// loadRootEnv loads <repo root>/.env once. Existing environment variables
// always win (godotenv.Load never overrides), so CI values are respected.
func loadRootEnv() {
	loadEnvOnce.Do(func() {
		dir, err := os.Getwd()
		if err != nil {
			return
		}
		for {
			if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
				_ = godotenv.Load(filepath.Join(dir, ".env"))
				return
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				return // reached filesystem root, no go.mod found
			}
			dir = parent
		}
	})
}

// RandomKeyHex returns a fresh 256-bit PASETO v4 symmetric key as hex.
func RandomKeyHex() string {
	return paseto.NewV4SymmetricKey().ExportHex()
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func Config(t testing.TB) *config.Config {
	t.Helper()
	loadRootEnv()

	return &config.Config{
		// infrastructure (from env — never hardcoded)
		DBUrl:         os.Getenv("DB_URL"),
		ValkeyAddr:    envOr("VALKEY_ADDR", "localhost:6379"),
		DBMinConns:    2,
		DBMaxConns:    10,
		DBMaxConnIdle: 15 * time.Minute,

		// keys (random per run)
		AccessPasetoKey:  RandomKeyHex(),
		RefreshPasetoKey: RandomKeyHex(),
		S2SPasetoKey:     RandomKeyHex(),
		ServicePasetoKey: RandomKeyHex(),
		ServiceTokenTTL:  15 * time.Minute,

		// identity
		OTPExpiry:          5 * time.Minute,
		OTPMaxAttempts:     5,
		OTPLockoutDuration: 10 * time.Minute,
		AccessTokenExpiry:  15 * time.Minute,
		RefreshTokenExpiry: 7 * 24 * time.Hour,
		ResendKey:          "mock_key",
		ResendURL:          "https://mock.resend.invalid",
		ResendFrom:         "noreply@test.invalid",

		// profile
		ProfileCacheTTL: 5 * time.Minute,

		// social
		WSPresenceTTL:    5 * time.Minute,
		WSJSONMode:       true,
		WSSendBufferSize: 256,
		WSPingInterval:   30 * time.Second,
		WSWriteTimeout:   10 * time.Second,
	}
}
