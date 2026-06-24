package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

// RequestLogger wraps the standard library logger with structured fields.
// Tracing (spans, trace_id) removed for now — add back when OTel comes in.
func RequestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Skip noisy health checks to keep logs clean
		if r.URL.Path == "/health" {
			next.ServeHTTP(w, r)
			return
		}

		start := time.Now()

		reqID := generateRequestID()
		w.Header().Set("X-Request-ID", reqID)

		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

		remoteIP, _, _ := net.SplitHostPort(r.RemoteAddr)
		clientIP := r.Header.Get("X-Forwarded-For")
		if clientIP == "" {
			clientIP = remoteIP
		}

		next.ServeHTTP(ww, r)

		userID, _ := GetUserID(r.Context())

		status := ww.Status()
		if status == 0 {
			status = 200
		}
		duration := time.Since(start)

		attrs := []any{
			slog.String("req_id", reqID),
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.String("ip", clientIP),
			slog.String("user_id", userID),
			slog.Int("status", status),
			slog.String("duration", formatDuration(duration)),
			slog.Int("bytes", ww.BytesWritten()),
		}

		ctx := r.Context()
		switch {
		case status >= 500:
			slog.ErrorContext(ctx, "request failed", attrs...)
		case status >= 400:
			slog.WarnContext(ctx, "request warn", attrs...)
		default:
			slog.InfoContext(ctx, "request completed", attrs...)
		}
	})
}

func generateRequestID() string {
	b := make([]byte, 4) // 8 chars hex
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// formatDuration formats time.Duration into a human-readable string with appropriate units
func formatDuration(d time.Duration) string {
	switch {
	case d < time.Microsecond:
		return d.String()
	case d < time.Millisecond:
		return d.Round(time.Microsecond).String()
	case d < time.Second:
		return d.Round(time.Millisecond).String()
	default:
		return d.Round(time.Millisecond).String()
	}
}
