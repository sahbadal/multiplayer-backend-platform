package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/sahbadal/multiplayer-backend-platform/pkg/utils"
)

type contextKey string

const UserIDKey contextKey = "user_id"

// TokenVerifier isolates the middleware from the concrete service implementation.
type TokenVerifier interface {
	VerifyToken(tokenString string) (string, error)
}

// RequireAuth validates the token via the interface and injects the UUID.
func RequireAuth(verifier TokenVerifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")

			// Use case-insensitive check for maximum RFC 6750 compliance
			if authHeader == "" || !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
				utils.WriteError(w, http.StatusUnauthorized, nil, "Missing or invalid authorization header")
				return
			}

			tokenString := authHeader[7:] // Safely slice exactly 7 characters ("Bearer ")

			userID, err := verifier.VerifyToken(tokenString)
			if err != nil {
				utils.WriteError(w, http.StatusUnauthorized, err, "Invalid or expired token")
				return
			}

			ctx := context.WithValue(r.Context(), UserIDKey, userID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// GetUserID safely extracts the user UUID from the request context
func GetUserID(ctx context.Context) (string, error) {
	userID, ok := ctx.Value(UserIDKey).(string)
	if !ok || userID == "" {
		return "", errors.New("user id not found in context")
	}
	return userID, nil
}
