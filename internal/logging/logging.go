package logging

import (
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/Emmanue707/go-web-starter/internal/clock"
)

func New(level, format string) *slog.Logger {
	lvl := parseLevel(level)
	var handler slog.Handler
	opts := &slog.HandlerOptions{
		Level: lvl,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey && len(groups) == 0 {
				t := a.Value.Time()
				return slog.String(slog.TimeKey, clock.SlogTimeFormat(t))
			}
			return a
		},
	}
	w := io.Writer(os.Stderr)
	switch strings.ToLower(format) {
	case "text":
		handler = slog.NewTextHandler(w, opts)
	default:
		handler = slog.NewJSONHandler(w, opts)
	}
	return slog.New(handler)
}

func parseLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
