package middleware

import (
	"net"
	"net/http"
	"time"

	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
)

// WSConnectRateLimiter — connection limit
func WSConnectRateLimiter(store cache.SessionStore, maxAttempts int, window time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Key extractor — IP based
			ip := extractIP(r)
			key := "ws:ratelimit:" + ip

			count, err := store.Increment(r.Context(), key)
			if err != nil {
				// Store error
				next.ServeHTTP(w, r)
				return
			}

			// set TTL first time
			if count == 1 {
				store.Expire(r.Context(), key, window)
			}

			if count > int64(maxAttempts) {
				http.Error(w, "too many connection attempts", http.StatusTooManyRequests)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func extractIP(r *http.Request) string {
	ip := r.Header.Get("X-Forwarded-For")
	if ip != "" {
		return ip
	}
	ip = r.Header.Get("X-Real-IP")
	if ip != "" {
		return ip
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return host
}
