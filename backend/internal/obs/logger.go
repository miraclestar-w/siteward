package obs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"log/slog"
	"os"
	"strings"
)

type ctxKey string

const requestIDKey ctxKey = "request_id"

// LogConfig controls structured log/slog initialization.
type LogConfig struct {
	Env    string    // "production" | "development"
	Format string    // "json" | "text" (empty => json in production, text otherwise)
	Level  string    // "debug" | "info" | "warn" | "error" (default: info)
	NodeID string    // attached to every log record as "node"
	Writer io.Writer // defaults to os.Stdout
}

// ParseLevel converts a level string into slog.Level, defaulting to slog.LevelInfo.
func ParseLevel(raw string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(raw)) {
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

// InitLogger builds a structured slog.Logger, sets it as the process default
// (which also bridges standard library log.Printf calls), and returns it.
func InitLogger(cfg LogConfig) *slog.Logger {
	w := cfg.Writer
	if w == nil {
		w = os.Stdout
	}
	opts := &slog.HandlerOptions{
		Level: ParseLevel(cfg.Level),
	}

	format := strings.ToLower(strings.TrimSpace(cfg.Format))
	if format == "" {
		if strings.EqualFold(strings.TrimSpace(cfg.Env), "production") {
			format = "json"
		} else {
			format = "text"
		}
	}

	var handler slog.Handler
	if format == "json" {
		handler = slog.NewJSONHandler(w, opts)
	} else {
		handler = slog.NewTextHandler(w, opts)
	}

	logger := slog.New(handler)
	if nodeID := strings.TrimSpace(cfg.NodeID); nodeID != "" {
		logger = logger.With("node", nodeID)
	}
	slog.SetDefault(logger)
	return logger
}

// WithRequestID stores a correlation request ID inside ctx.
func WithRequestID(ctx context.Context, reqID string) context.Context {
	if ctx == nil || reqID == "" {
		return ctx
	}
	return context.WithValue(ctx, requestIDKey, reqID)
}

// RequestIDFromContext retrieves the correlation request ID, or "" if absent.
func RequestIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.Value(requestIDKey).(string); ok {
		return v
	}
	return ""
}

// LoggerFromContext returns the default slog.Logger enriched with request_id when present.
func LoggerFromContext(ctx context.Context) *slog.Logger {
	l := slog.Default()
	if reqID := RequestIDFromContext(ctx); reqID != "" {
		return l.With("request_id", reqID)
	}
	return l
}

// SanitizeOrGenerateRequestID keeps a short safe client-provided X-Request-ID or creates a random hex ID.
func SanitizeOrGenerateRequestID(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) >= 6 && len(raw) <= 64 {
		valid := true
		for _, r := range raw {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.') {
				valid = false
				break
			}
		}
		if valid {
			return raw
		}
	}
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "req-fallback"
	}
	return hex.EncodeToString(b[:])
}
