package send

import (
	"context"
	"io"
	"log"
	"log/slog"

	"github.com/nicholas-fedor/shoutrrr/internal/logbridge"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// levelHandler passes on the records at or above a level and drops the rest.
type levelHandler struct {
	// Handler writes the records that pass.
	slog.Handler

	// level is the lowest level that passes.
	level slog.Level
}

// newLogger returns the logger that receives the services' output. Each record is
// one line on stderr, such as "WARN key is deprecated service=gotify".
//
// Parameters:
//   - stderr: receives the lines.
//   - level: the lowest level written. Services log progress at Debug and
//     warnings at Warn. The logger service logs its notifications at Info.
//
// Returns:
//   - types.StdLogger: the logger for the router.
func newLogger(stderr io.Writer, level slog.Level) types.StdLogger {
	text := logbridge.New(log.New(stderr, "", 0)).Handler()

	return types.NewSlogLogger(slog.New(levelHandler{Handler: text, level: level}))
}

// Enabled reports whether a record at the level passes.
//
// Parameters:
//   - ctx: passed to the wrapped handler.
//   - level: the record's level.
//
// Returns:
//   - bool: true when the level is at least the handler's level and the wrapped
//     handler takes it.
func (h levelHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= h.level && h.Handler.Enabled(ctx, level)
}

// WithAttrs returns a handler whose records also carry the attributes.
//
// Parameters:
//   - attrs: the attributes to add.
//
// Returns:
//   - slog.Handler: the new handler, filtering at the same level.
func (h levelHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return levelHandler{Handler: h.Handler.WithAttrs(attrs), level: h.level}
}

// WithGroup returns a handler whose later attributes go in a group.
//
// Parameters:
//   - name: the group name.
//
// Returns:
//   - slog.Handler: the new handler, filtering at the same level.
func (h levelHandler) WithGroup(name string) slog.Handler {
	return levelHandler{Handler: h.Handler.WithGroup(name), level: h.level}
}
