package middleware

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
)

// maxRateLimitedBody caps request bodies on rate-limited routes (OOM protection).
const maxRateLimitedBody = 1 << 20 // 1 MB

// KeyExtractor returns an extra identity to rate limit on (e.g. an email),
// or "" to rely on the IP limit only.
type KeyExtractor func(r *http.Request) string

// Pass extract = nil for IP-only limiting.
func RateLimiter(
	store cache.SessionStore,
	limit int,
	window time.Duration,
	trustProxy bool,
	extract KeyExtractor,
) func(http.Handler) http.Handler {
	ipLimit := limit
	if extract != nil {
		ipLimit = limit * 2
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, maxRateLimitedBody)
			path := r.URL.Path

			ip := ClientIP(r, trustProxy)
			ipKey := fmt.Sprintf("rate_limit:%s:ip:%s", path, ip)
			if exceeded(r, store, ipKey, ipLimit, window) {
				writeTooMany(w, "Too many requests from this IP.")
				return
			}

			if extract != nil {
				if identity := extract(r); identity != "" {
					key := fmt.Sprintf("rate_limit:%s:id:%s", path, identity)
					if exceeded(r, store, key, limit, window) {
						writeTooMany(w, "Too many requests for this account.")
						return
					}
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}

// exceeded increments the counter for key and reports whether it is over limit.
// Store errors fail open (request allowed) but are logged.
func exceeded(r *http.Request, store cache.SessionStore, key string, limit int, window time.Duration) bool {
	ctx := r.Context()

	count, err := store.Increment(ctx, key)
	if err != nil {
		slog.WarnContext(ctx, "rate limiter store error, allowing request", "key", key, "err", err)
		return false
	}
	if count == 1 {
		if err := store.Expire(ctx, key, window); err != nil {
			slog.WarnContext(ctx, "rate limiter expire failed", "key", key, "err", err)
		}
	}
	return count > int64(limit)
}

func writeTooMany(w http.ResponseWriter, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusTooManyRequests)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success": false,
		"message": message,
	})
}

// EmailFromJSONBody reads {"email": "..."} from the request body and
// restores the body so the handler can decode it again.
//
// Unlike a client-sent header, the email in the body is the one the handler
// actually acts on — so changing it to dodge the limit also changes the target.
func EmailFromJSONBody(r *http.Request) string {
	if r.Body == nil {
		return ""
	}

	raw, err := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(raw)) // always restore what we read
	if err != nil {
		return ""
	}

	var payload struct {
		Email string `json:"email"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return ""
	}

	return strings.ToLower(strings.TrimSpace(payload.Email))
}
