package identity

import (
	"net/http"
	"time"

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

	// byEmail: per-email limit (email read from the JSON body the handler uses)
	// plus a 2x per-IP limit. Clients can't dodge it by changing a header.
	byEmail := func(limit int, window time.Duration) func(http.Handler) http.Handler {
		return customMiddleware.RateLimiter(store, limit, window, cfg.TrustProxyHeaders, customMiddleware.EmailFromJSONBody)
	}

	// byIP: per-IP limit only (routes without an email in the body).
	byIP := func(limit int, window time.Duration) func(http.Handler) http.Handler {
		return customMiddleware.RateLimiter(store, limit, window, cfg.TrustProxyHeaders, nil)
	}

	r.Route("/api/v1", func(r chi.Router) {

		r.Route("/auth", func(r chi.Router) {
			// Public Routes

			// Max 3 requests every 5 minutes per email.
			// Prevents email bombing and unnecessary costs from email providers.
			r.With(byEmail(cfg.RegisterInitLimit, cfg.RegisterInitWindow)).Post("/register-init", authHandler.RegisterInit)

			// Max 5 attempts every 2 minutes per email.
			// Blocks brute-force attacks where bots try to guess the 6-digit OTP code.
			r.With(byEmail(cfg.RegisterVerifyLimit, cfg.RegisterVerifyWindow)).Post("/register-verify", authHandler.RegisterVerify)

			// Max 5 login attempts every 2 minutes per email.
			r.With(byEmail(cfg.LoginChallengeLimit, cfg.LoginChallengeWindow)).Post("/login-challenge", authHandler.LoginChallenge)

			// Max 10 login attempts every 1 minute per email.
			r.With(byEmail(cfg.LoginVerifyLimit, cfg.LoginVerifyWindow)).Post("/login-verify-passkey", authHandler.LoginVerify)

			// Max 10 token refreshes every 1 minute per IP (body has no email).
			r.With(byIP(cfg.RefreshLimit, cfg.RefreshWindow)).Post("/refresh", authHandler.RefreshToken)

			// OAuth Routes — IP based rate limit
			r.With(byIP(cfg.LoginChallengeLimit, cfg.LoginChallengeWindow)).Get("/oauth/google/login", oauthHandler.Login)
			r.With(byIP(cfg.LoginChallengeLimit, cfg.LoginChallengeWindow)).Get("/oauth/google/callback", oauthHandler.Callback)
			r.With(byIP(cfg.LoginChallengeLimit, cfg.LoginChallengeWindow)).Post("/oauth/meta/quest", metaQuestHandler.Login)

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
