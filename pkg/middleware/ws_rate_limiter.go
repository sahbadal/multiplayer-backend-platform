package middleware

import (
	"net/http"
	"time"

	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
)

// WSConnectRateLimiter limits WebSocket connection attempts per client IP.
func WSConnectRateLimiter(store cache.SessionStore, maxAttempts int, window time.Duration, trustProxy bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := "ws:ratelimit:" + ClientIP(r, trustProxy)

			if exceeded(r, store, key, maxAttempts, window) {
				http.Error(w, "too many connection attempts", http.StatusTooManyRequests)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
