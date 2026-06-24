package middleware

import (
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
)

type KeyExtractor func(r *http.Request) string

func RateLimiter(store cache.SessionStore, limit int, window time.Duration, extract KeyExtractor) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			path := r.URL.Path

			// OOM Protection: Limit request body size to 1MB.
			r.Body = http.MaxBytesReader(w, r.Body, 1024*1024)

			// Extract clean IP (removing port if present).
			remoteIP, _, _ := net.SplitHostPort(r.RemoteAddr)
			ip := r.Header.Get("X-Forwarded-For")
			if ip == "" {
				ip = remoteIP
			}

			// IP-based Limit (Route specific and clean)
			ipKey := fmt.Sprintf("rate_limit:%s:ip:%s", path, ip)
			ipCount, err := store.Increment(ctx, ipKey)

			if err == nil && ipCount == 1 {
				store.Expire(ctx, ipKey, window)
			}

			if ipCount > int64(limit)*2 {
				http.Error(w, `{"error": "IP limit exceeded"}`, http.StatusTooManyRequests)
				return
			}

			// Apply Email-based limit (Namespaced with path).
			emailIdentifier := extract(r)
			if emailIdentifier != "" {
				key := fmt.Sprintf("rate_limit:%s:%s", path, emailIdentifier)
				count, err := store.Increment(ctx, key)
				if err == nil && count == 1 {
					store.Expire(ctx, key, window)
				}

				if count > int64(limit) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusTooManyRequests)
					w.Write([]byte(`{"error": "Too many requests for this email."}`))
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}
