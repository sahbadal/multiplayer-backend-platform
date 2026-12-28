package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {

	// Server Settings
	Port             string
	PortProfile      string
	PortSocial       string
	PortMatchmaker   string
	PortPersistence  string
	AllowedOrigins   []string
	HTTPReadTimeout  time.Duration
	HTTPWriteTimeout time.Duration
	HTTPIdleTimeout  time.Duration
	StartupTimeout   time.Duration
	ShutdownTimeout  time.Duration

	// Database
	DBUrl         string
	DBMinConns    int32
	DBMaxConns    int32
	DBMaxConnIdle time.Duration

	// Cache
	ValkeyAddr             string
	TokenCleanupInterval   time.Duration
	AccountCleanupInterval time.Duration

	// Email API Config
	ResendKey  string
	ResendURL  string
	ResendFrom string

	// PASETO / Token
	AccessPasetoKey    string
	RefreshPasetoKey   string
	AccessTokenExpiry  time.Duration
	RefreshTokenExpiry time.Duration
	ProfileCacheTTL    time.Duration

	// OTP
	OTPExpiry          time.Duration
	OTPMaxAttempts     int
	OTPLockoutDuration time.Duration

	// OAuth
	GoogleClientID     string
	GoogleClientSecret string
	GoogleRedirectURL  string

	// Meta Quest
	MetaAppID         string
	MetaAppSecret     string
	DevMode           bool
	TrustProxyHeaders bool
	MetaAPITimeout    time.Duration

	// WebAuthn
	WebAuthnLoginTimeout time.Duration
	WebAuthnRegTimeout   time.Duration

	// Identity Rate Limits
	RegisterInitLimit    int
	RegisterInitWindow   time.Duration
	RegisterVerifyLimit  int
	RegisterVerifyWindow time.Duration
	LoginChallengeLimit  int
	LoginChallengeWindow time.Duration
	LoginVerifyLimit     int
	LoginVerifyWindow    time.Duration
	RefreshLimit         int
	RefreshWindow        time.Duration

	// gRPC Rate Limiter
	GRPCRateLimit  int
	GRPCRateWindow time.Duration

	// WebSocket settings
	WSSendBufferSize int
	WSWriteTimeout   time.Duration
	WSPingInterval   time.Duration
	WSPresenceTTL    time.Duration
	SocialServerID   string
	WSReconnectGrace time.Duration

	// WebSocket Rate Limit
	WSConnectRateLimit  int
	WSConnectRateWindow time.Duration

	// Flags
	WSJSONMode              bool
	MatchmakerProvider      string
	MatchmakerDefaultRegion string
	MatchmakerRegions       []string

	// Matchmaker
	MatchmakerModes        []string
	MatchmakerGRPCAddr     string
	ProfileGRPCAddr        string
	PersistenceGRPCAddr    string
	MatchCheckInterval     time.Duration
	MatchProvisionTimeout  time.Duration
	PlayersPerMatch        int
	MaxSkillDiff           int
	MatchSkillWindowGrowth int
	MatchSkillWindowMax    int
	EdgegapAPIKey          string
	EdgegapAppName         string
	EdgegapVersionName     string
	LocalGameServerBin     string
	S2SPasetoKey           string
	S2STokenTTL            time.Duration
	ServicePasetoKey       string
	ServiceTokenTTL        time.Duration
	ActiveGameServerTTL    time.Duration
	MatchMaxDuration       time.Duration
	JoinTicketTTL          time.Duration
	MatchMaxXP             int
	MatchMaxCoins          int
	MatchMaxQuests         int
	MatchMaxLootQuantity   int

	// AWS Configuration
	AWSRegion               string
	SQSMatchResultsQueueURL string
}

func Load() (*Config, error) {

	_ = godotenv.Load()

	cfg := &Config{

		// Server Settings
		Port:             getEnv("PORT", ""),
		PortProfile:      getEnv("PORT_PROFILE", ""),
		PortSocial:       getEnv("PORT_SOCIAL", ""),
		PortMatchmaker:   getEnv("PORT_MATCHMAKER", ""),
		PortPersistence:  getEnv("PORT_PERSISTENCE", ""),
		AllowedOrigins:   getEnvSlice("ALLOWED_ORIGINS", nil),
		HTTPReadTimeout:  getEnvDuration("HTTP_READ_TIMEOUT", 5*time.Second),
		HTTPWriteTimeout: getEnvDuration("HTTP_WRITE_TIMEOUT", 10*time.Second),
		HTTPIdleTimeout:  getEnvDuration("HTTP_IDLE_TIMEOUT", 15*time.Second),
		StartupTimeout:   getEnvDuration("STARTUP_TIMEOUT", 10*time.Second),
		ShutdownTimeout:  getEnvDuration("SHUTDOWN_TIMEOUT", 10*time.Second),

		// Database
		DBUrl:         getEnv("DB_URL", ""),
		DBMinConns:    getEnvInt("DB_MIN_CONNS", 2),
		DBMaxConns:    getEnvInt("DB_MAX_CONNS", 25),
		DBMaxConnIdle: getEnvDuration("DB_MAX_CONN_IDLE", 15*time.Minute),

		// Cache
		ValkeyAddr:             getEnv("VALKEY_ADDR", ""),
		TokenCleanupInterval:   getEnvDuration("TOKEN_CLEANUP_INTERVAL", 24*time.Hour),
		AccountCleanupInterval: getEnvDuration("ACCOUNT_CLEANUP_INTERVAL", 24*time.Hour),

		// Email API Config
		ResendKey:  getEnv("RESEND_API_KEY", ""),
		ResendURL:  getEnv("RESEND_URL", ""),
		ResendFrom: getEnv("RESEND_FROM", ""),

		// PASETO / Token
		AccessPasetoKey:    getEnv("ACCESS_PASETO_KEY", ""),
		RefreshPasetoKey:   getEnv("REFRESH_PASETO_KEY", ""),
		AccessTokenExpiry:  getEnvDuration("ACCESS_TOKEN_EXPIRY", 7*24*time.Minute),
		RefreshTokenExpiry: getEnvDuration("REFRESH_TOKEN_EXPIRY", 7*24*time.Hour),
		ProfileCacheTTL:    getEnvDuration("PROFILE_CACHE_TTL", 30*time.Minute),

		// OTP
		OTPExpiry:          getEnvDuration("OTP_EXPIRY", 10*time.Minute),
		OTPMaxAttempts:     getEnvIntStd("OTP_MAX_ATTEMPTS", 5),
		OTPLockoutDuration: getEnvDuration("OTP_LOCKOUT_DURATION", 600*time.Second),

		// OAuth
		GoogleClientID:     getEnv("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret: getEnv("GOOGLE_CLIENT_SECRET", ""),
		GoogleRedirectURL:  getEnv("GOOGLE_REDIRECT_URL", ""),

		// Meta Quest
		MetaAppID:         getEnv("META_APP_ID", ""),
		MetaAppSecret:     getEnv("META_APP_SECRET", ""),
		DevMode:           getEnvBool("DEV_MODE", false),
		TrustProxyHeaders: getEnvBool("TRUST_PROXY_HEADERS", false),
		MetaAPITimeout:    getEnvDuration("META_API_TIMEOUT", 10*time.Second),

		// WebAuthn
		WebAuthnLoginTimeout: getEnvDuration("WEBAUTHN_LOGIN_TIMEOUT", 2*time.Minute),
		WebAuthnRegTimeout:   getEnvDuration("WEBAUTHN_REG_TIMEOUT", 5*time.Minute),

		// Identity Rate Limits
		RegisterInitLimit:    getEnvIntStd("REGISTER_INIT_LIMIT", 3),
		RegisterInitWindow:   getEnvDuration("REGISTER_INIT_WINDOW", 5*time.Minute),
		RegisterVerifyLimit:  getEnvIntStd("REGISTER_VERIFY_LIMIT", 5),
		RegisterVerifyWindow: getEnvDuration("REGISTER_VERIFY_WINDOW", 2*time.Minute),
		LoginChallengeLimit:  getEnvIntStd("LOGIN_CHALLENGE_LIMIT", 5),
		LoginChallengeWindow: getEnvDuration("LOGIN_CHALLENGE_WINDOW", 2*time.Minute),
		LoginVerifyLimit:     getEnvIntStd("LOGIN_VERIFY_LIMIT", 10),
		LoginVerifyWindow:    getEnvDuration("LOGIN_VERIFY_WINDOW", time.Minute),
		RefreshLimit:         getEnvIntStd("REFRESH_LIMIT", 10),
		RefreshWindow:        getEnvDuration("REFRESH_WINDOW", time.Minute),

		// gRPC Rate Limiter
		GRPCRateLimit:  int(getEnvInt("GRPC_RATE_LIMIT", 10)),
		GRPCRateWindow: getEnvDuration("GRPC_RATE_WINDOW", time.Minute),

		// WebSocket settings
		WSSendBufferSize: getEnvIntStd("WS_SEND_BUFFER_SIZE", 32),
		WSWriteTimeout:   getEnvDuration("WS_WRITE_TIMEOUT", 10*time.Second),
		WSPingInterval:   getEnvDuration("WS_PING_INTERVAL", 30*time.Second),
		WSPresenceTTL:    getEnvDuration("WS_PRESENCE_TTL", 90*time.Second),
		SocialServerID:   getEnv("SOCIAL_SERVER_ID", "social-local"),
		WSReconnectGrace: getEnvDuration("WS_RECONNECT_GRACE", 30*time.Second),

		// WebSocket Rate Limit
		WSConnectRateLimit:  getEnvIntStd("WS_CONNECT_RATE_LIMIT", 10),
		WSConnectRateWindow: getEnvDuration("WS_CONNECT_RATE_WINDOW", time.Minute),

		// Flags
		WSJSONMode:              getEnvBool("WS_JSON_MODE", false),
		MatchmakerProvider:      getEnv("MATCHMAKER_PROVIDER", "local"),
		MatchmakerDefaultRegion: getEnv("MATCHMAKER_DEFAULT_REGION", "local"),
		MatchmakerRegions:       getEnvSlice("MATCHMAKER_REGIONS", []string{"local"}),

		// Matchmaker
		MatchmakerModes:        getEnvSlice("MATCHMAKER_MODES", []string{"casual", "ranked"}),
		MatchmakerGRPCAddr:     getEnv("MATCHMAKER_GRPC_ADDR", "localhost:8083"),
		ProfileGRPCAddr:        getEnv("PROFILE_GRPC_ADDR", "localhost:8081"),
		PersistenceGRPCAddr:    getEnv("PERSISTENCE_GRPC_ADDR", "localhost:8084"),
		MatchCheckInterval:     getEnvDuration("MATCH_CHECK_INTERVAL", 5*time.Second),
		MatchProvisionTimeout:  getEnvDuration("MATCH_PROVISION_TIMEOUT", 30*time.Second),
		PlayersPerMatch:        getEnvIntStd("PLAYERS_PER_MATCH", 2),
		MaxSkillDiff:           getEnvIntStd("MAX_SKILL_DIFF", 300),
		MatchSkillWindowGrowth: getEnvIntStd("MATCH_SKILL_WINDOW_GROWTH", 10),
		MatchSkillWindowMax:    getEnvIntStd("MATCH_SKILL_WINDOW_MAX", 1000),
		EdgegapAPIKey:          getEnv("EDGEGAP_API_KEY", ""),
		EdgegapAppName:         getEnv("EDGEGAP_APP_NAME", ""),
		EdgegapVersionName:     getEnv("EDGEGAP_VERSION_NAME", ""),
		LocalGameServerBin:     getEnv("LOCAL_GAME_SERVER_BIN", ""),
		S2SPasetoKey:           getEnv("S2S_PASETO_KEY", ""),
		S2STokenTTL:            getEnvDuration("S2S_TOKEN_TTL", 6*time.Hour),
		ServicePasetoKey:       getEnv("SERVICE_PASETO_KEY", ""),
		ServiceTokenTTL:        getEnvDuration("SERVICE_TOKEN_TTL", 15*time.Minute),
		ActiveGameServerTTL:    getEnvDuration("ACTIVE_GAME_SERVER_TTL", 6*time.Hour),
		MatchMaxDuration:       getEnvDuration("MATCH_MAX_DURATION", 30*time.Minute),
		JoinTicketTTL:          getEnvDuration("JOIN_TICKET_TTL", 5*time.Minute),
		MatchMaxXP:             getEnvIntStd("MATCH_MAX_XP", 5000),
		MatchMaxCoins:          getEnvIntStd("MATCH_MAX_COINS", 2000),
		MatchMaxQuests:         getEnvIntStd("MATCH_MAX_QUESTS", 20),
		MatchMaxLootQuantity:   getEnvIntStd("MATCH_MAX_LOOT_QUANTITY", 10),

		// AWS Configuration
		AWSRegion:               getEnv("AWS_REGION", "ap-south-1"),
		SQSMatchResultsQueueURL: getEnv("SQS_MATCH_RESULTS_QUEUE_URL", ""),
	}

	if cfg.DBUrl == "" {
		return nil, fmt.Errorf("DB_URL is required")
	}
	if cfg.ValkeyAddr == "" {
		return nil, fmt.Errorf("VALKEY_ADDR is required")
	}

	if len(cfg.AccessPasetoKey) != 64 {
		return nil, fmt.Errorf("ACCESS_PASETO_KEY must be a 64-character hex string (32 bytes)")
	}

	if len(cfg.RefreshPasetoKey) != 64 {
		return nil, fmt.Errorf("REFRESH_PASETO_KEY must be a 64-character hex string (32 bytes)")
	}

	if cfg.ResendKey == "" {
		return nil, fmt.Errorf("RESEND_API_KEY is required")
	}

	if len(cfg.S2SPasetoKey) != 64 {
		return nil, fmt.Errorf("S2S_PASETO_KEY must be a 64-character hex string (32 bytes)")
	}

	if len(cfg.ServicePasetoKey) != 64 {
		return nil, fmt.Errorf("SERVICE_PASETO_KEY must be a 64-character hex string (32 bytes)")
	}
	if cfg.ServicePasetoKey == cfg.S2SPasetoKey {
		return nil, fmt.Errorf("SERVICE_PASETO_KEY must be different from S2S_PASETO_KEY")
	}

	if cfg.MatchMaxDuration <= 0 || cfg.MatchMaxDuration >= cfg.ActiveGameServerTTL {
		return nil, fmt.Errorf("MATCH_MAX_DURATION (%s) must be > 0 and < ACTIVE_GAME_SERVER_TTL (%s)",
			cfg.MatchMaxDuration, cfg.ActiveGameServerTTL)
	}
	if cfg.S2STokenTTL < cfg.ActiveGameServerTTL {
		return nil, fmt.Errorf("S2S_TOKEN_TTL (%s) must be >= ACTIVE_GAME_SERVER_TTL (%s)",
			cfg.S2STokenTTL, cfg.ActiveGameServerTTL)
	}

	if cfg.JoinTicketTTL <= 0 {
		return nil, fmt.Errorf("JOIN_TICKET_TTL must be positive")
	}

	if cfg.MatchSkillWindowGrowth < 0 {
		return nil, fmt.Errorf("MATCH_SKILL_WINDOW_GROWTH must be >= 0")
	}
	if cfg.MatchSkillWindowMax > 0 && cfg.MatchSkillWindowMax < cfg.MaxSkillDiff {
		return nil, fmt.Errorf("MATCH_SKILL_WINDOW_MAX (%d) must be >= MAX_SKILL_DIFF (%d)",
			cfg.MatchSkillWindowMax, cfg.MaxSkillDiff)
	}

	if cfg.MatchMaxXP <= 0 || cfg.MatchMaxCoins <= 0 || cfg.MatchMaxQuests <= 0 || cfg.MatchMaxLootQuantity <= 0 {
		return nil, fmt.Errorf("MATCH_MAX_* reward limits must be positive")
	}

	return cfg, nil
}

// Helper Functions
func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}

func getEnvInt(key string, fallback int32) int32 {
	if val, ok := os.LookupEnv(key); ok {
		if i, err := strconv.Atoi(val); err == nil {
			return int32(i)
		}
	}
	return fallback
}

func getEnvSlice(key string, fallback []string) []string {
	if val, ok := os.LookupEnv(key); ok {
		return strings.Split(val, ",")
	}
	return fallback
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	if val, ok := os.LookupEnv(key); ok {
		if d, err := time.ParseDuration(val); err == nil {
			return d
		}
	}
	return fallback
}

func getEnvIntStd(key string, fallback int) int {
	if val, ok := os.LookupEnv(key); ok {
		if i, err := strconv.Atoi(val); err == nil {
			return i
		}
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	if val, ok := os.LookupEnv(key); ok {
		b, err := strconv.ParseBool(val)
		if err == nil {
			return b
		}
	}
	return fallback
}

const (
	MatchmakerProviderLocal   = "local"
	MatchmakerProviderEdgegap = "edgegap"
)

// ValidateMatchmaker checks settings that only the matchmaker server needs.
// Kept out of Load() because every service shares Load().
func (c *Config) ValidateMatchmaker() error {
	switch c.MatchmakerProvider {
	case MatchmakerProviderLocal:
		return nil

	case MatchmakerProviderEdgegap:
		var missing []string
		if c.EdgegapAPIKey == "" {
			missing = append(missing, "EDGEGAP_API_KEY")
		}
		if c.EdgegapAppName == "" {
			missing = append(missing, "EDGEGAP_APP_NAME")
		}
		if c.EdgegapVersionName == "" {
			missing = append(missing, "EDGEGAP_VERSION_NAME")
		}
		if len(missing) > 0 {
			return fmt.Errorf("MATCHMAKER_PROVIDER=edgegap requires: %s", strings.Join(missing, ", "))
		}
		return nil

	default:
		return fmt.Errorf("MATCHMAKER_PROVIDER must be %q or %q, got %q",
			MatchmakerProviderLocal, MatchmakerProviderEdgegap, c.MatchmakerProvider)
	}
}
