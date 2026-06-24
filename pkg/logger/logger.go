package logger

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
)

// SetupLogger returns a structured slog.Logger and a cleanup function.
// Cleanup is a no-op for now — kept so main.go's `defer cleanup()` call
// doesn't need to change when OTel is added later.
func SetupLogger(service string) (*slog.Logger, func()) {
	handler := &prettyHandler{service: service}
	l := slog.New(handler)
	return l, func() {}
}

// prettyHandler is a minimal slog.Handler that pretty-prints to stdout.
// No OTel, no JSON — just readable console output for local dev.
type prettyHandler struct {
	service string
	attrs   []slog.Attr
	group   string
}

func (h *prettyHandler) Enabled(_ context.Context, _ slog.Level) bool {
	return true
}

func (h *prettyHandler) Handle(_ context.Context, r slog.Record) error {
	level := strings.ToUpper(r.Level.String())
	msg := r.Message
	t := r.Time.Format("15:04:05")

	var color string
	switch level {
	case "ERROR":
		color = "\033[31m"
	case "WARN":
		color = "\033[33m"
	case "INFO":
		color = "\033[32m"
	case "DEBUG":
		color = "\033[36m"
	default:
		color = "\033[0m"
	}
	reset := "\033[0m"

	extras := ""
	for _, a := range h.attrs {
		extras += fmt.Sprintf(" \033[2m%s\033[0m=%v", a.Key, a.Value.Any())
	}
	r.Attrs(func(a slog.Attr) bool {
		extras += fmt.Sprintf(" \033[2m%s\033[0m=%v", a.Key, a.Value.Any())
		return true
	})

	fmt.Printf("%s%-5s%s \033[2m%s\033[0m %s%s\n", color, level, reset, t, msg, extras)
	return nil
}

func (h *prettyHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &prettyHandler{service: h.service, attrs: append(h.attrs, attrs...), group: h.group}
}

func (h *prettyHandler) WithGroup(name string) slog.Handler {
	return &prettyHandler{service: h.service, attrs: h.attrs, group: name}
}
