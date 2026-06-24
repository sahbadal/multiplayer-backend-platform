package identity

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	config "github.com/sahbadal/multiplayer-backend-platform/config"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
	customMiddleware "github.com/sahbadal/multiplayer-backend-platform/pkg/middleware"
)

func NewRouter(cfg *config.Config, authHandler *AuthHandler, oauthHandler *OAuthHandler, metaQuestHandler *MetaQuestHandler, tokenSvc *TokenService, store cache.SessionStore) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.Recoverer)
	r.Use(customMiddleware.RequestLogger)

	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   cfg.AllowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	})

	// Rate limiter key extractor — uses Email from header for more accurate rate limiting.
	emailExtractor := func(r *http.Request) string {
		return r.Header.Get("X-RateLimit-Email")
	}

	r.Route("/api/v1", func(r chi.Router) {

		r.Route("/auth", func(r chi.Router) {
			// Public Routes

			// Max 3 requests every 5 minutes per Email/IP.
			// Prevents Email bombing and unnecessary costs from email providers.
			r.With(customMiddleware.RateLimiter(store, cfg.RegisterInitLimit, cfg.RegisterInitWindow, emailExtractor)).Post("/register-init", authHandler.RegisterInit)

			// Max 5 attempts every 2 minutes per Email/IP.
			// Blocks brute-force attacks where bots try to guess the 6-digit OTP code.
			r.With(customMiddleware.RateLimiter(store, cfg.RegisterVerifyLimit, cfg.RegisterVerifyWindow, emailExtractor)).Post("/register-verify", authHandler.RegisterVerify)

			// Max 5 login attempts every 2 minutes per Email/IP.
			// Protects the server from rapid-fire login requests and potential database stress.
			r.With(customMiddleware.RateLimiter(store, cfg.LoginChallengeLimit, cfg.LoginChallengeWindow, emailExtractor)).Post("/login-challenge", authHandler.LoginChallenge)

			// Max 10 login attempts every 1 minute per Email/IP.
			// Provides a bit more room for legitimate users but still stops automated login flooding.
			r.With(customMiddleware.RateLimiter(store, cfg.LoginVerifyLimit, cfg.LoginVerifyWindow, emailExtractor)).Post("/login-verify-passkey", authHandler.LoginVerify)

			// Max 10 token refreshes every 1 minute per Email/IP.
			// Prevents abuse of the refresh endpoint which could lead to excessive token generation and database writes.
			r.With(customMiddleware.RateLimiter(store, cfg.RefreshLimit, cfg.RefreshWindow, emailExtractor)).
				Post("/refresh", authHandler.RefreshToken)

			// OAuth Routes — IP based rate limit
			ipExtractor := func(r *http.Request) string {
				return r.RemoteAddr
			}

			r.With(customMiddleware.RateLimiter(store, cfg.LoginChallengeLimit, cfg.LoginChallengeWindow, ipExtractor)).Get("/oauth/google/login", oauthHandler.Login)
			r.With(customMiddleware.RateLimiter(store, cfg.LoginChallengeLimit, cfg.LoginChallengeWindow, ipExtractor)).Get("/oauth/google/callback", oauthHandler.Callback)
			r.With(customMiddleware.RateLimiter(store, cfg.LoginChallengeLimit, cfg.LoginChallengeWindow, ipExtractor)).Post("/oauth/meta/quest", metaQuestHandler.Login)

			// Protected Routes
			r.Group(func(r chi.Router) {
				r.Use(customMiddleware.RequireAuth(tokenSvc))
				r.Post("/webauthn/challenge", authHandler.WebAuthnChallenge)
				r.Post("/webauthn/register", authHandler.WebAuthnRegister)

				// Logout routes — access token required (This is why in protected routes group)
				r.Post("/logout", authHandler.Logout)           // current device
				r.Post("/logout-all", authHandler.LogoutAll)    // all devices
				r.Delete("/account", authHandler.DeleteAccount) // request account deletion
			})
		})

	})

	return r
}
