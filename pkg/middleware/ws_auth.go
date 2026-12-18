package middleware

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/sahbadal/multiplayer-backend-platform/pkg/utils"
)

const (
	// WSSubprotocol is the protocol the server answers with on every
	// WebSocket upgrade. Browser clients must offer it.
	WSSubprotocol = "mbp.v1"

	// wsTokenProtocolPrefix marks the subprotocol entry that carries the token.
	wsTokenProtocolPrefix = "bearer."

	AccessTokenKey contextKey = "access_token"
)

// RequireWSAuth authenticates a WebSocket upgrade request.
//
// Native clients send "Authorization: Bearer <token>". Browsers cannot set
// headers on a WebSocket, so they pass the token as a subprotocol instead:
//
//	new WebSocket(url, ["mbp.v1", "bearer." + accessToken])
//
// The token is kept out of the URL so it never lands in access logs.
func RequireWSAuth(verifier TokenVerifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := bearerFromHeader(r)
			if token == "" {
				token = tokenFromSubprotocols(r)
			}
			if token == "" {
				utils.WriteError(w, http.StatusUnauthorized, nil, "Missing access token")
				return
			}

			userID, err := verifier.VerifyToken(token)
			if err != nil {
				utils.WriteError(w, http.StatusUnauthorized, err, "Invalid or expired token")
				return
			}

			ctx := context.WithValue(r.Context(), UserIDKey, userID)
			ctx = context.WithValue(ctx, AccessTokenKey, token)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// GetAccessToken returns the raw access token stored by RequireWSAuth.
func GetAccessToken(ctx context.Context) string {
	token, _ := ctx.Value(AccessTokenKey).(string)
	return token
}

// OriginHosts turns origins like "http://localhost:5173" into the host
// patterns ("localhost:5173") that websocket.AcceptOptions.OriginPatterns expects.
func OriginHosts(origins []string) []string {
	hosts := make([]string, 0, len(origins))
	for _, origin := range origins {
		origin = strings.TrimSpace(origin)
		if origin == "" {
			continue
		}
		if u, err := url.Parse(origin); err == nil && u.Host != "" {
			hosts = append(hosts, u.Host)
			continue
		}
		hosts = append(hosts, origin)
	}
	return hosts
}

func bearerFromHeader(r *http.Request) string {
	header := r.Header.Get("Authorization")
	if len(header) > 7 && strings.EqualFold(header[:7], "bearer ") {
		return strings.TrimSpace(header[7:])
	}
	return ""
}

func tokenFromSubprotocols(r *http.Request) string {
	for _, header := range r.Header.Values("Sec-WebSocket-Protocol") {
		for _, protocol := range strings.Split(header, ",") {
			protocol = strings.TrimSpace(protocol)
			if strings.HasPrefix(protocol, wsTokenProtocolPrefix) {
				return strings.TrimPrefix(protocol, wsTokenProtocolPrefix)
			}
		}
	}
	return ""
}
