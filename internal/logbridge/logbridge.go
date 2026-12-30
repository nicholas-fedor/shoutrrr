package logbridge

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// attrLogger is a [types.StdLogger] whose leveled records carry attributes
// that the plain logger it wraps does not. Text written through its Print
// methods reaches the wrapped logger unchanged.
type attrLogger struct {
	// StdLogger is the wrapped logger. It receives the Print text.
	types.StdLogger

	// logger receives the leveled records, with the attributes added.
	logger *slog.Logger
}

// attrFormatter formats the attributes of one record at a time. slog's text handler does
// the work, so they are quoted and grouped as slog quotes and groups them.
type attrFormatter struct {
	// handler is slog's text handler, which writes to text.
	handler slog.Handler
	// text holds what the handler wrote for the last record.
	text bytes.Buffer
}

// scope is one addition of WithAttrs or WithGroup to a handler.
type scope struct {
	// group is the name of the group that holds everything added later. It is empty for
	// an addition of attributes.
	group string
	// attrs holds the added attributes. It is empty for a group.
	attrs []slog.Attr
}

// textHandler renders each record as one line of text for a plain
// [types.StdLogger], in the format of slog's default handler. The line starts
// with the level and the message, and the attributes follow as key=value
// pairs, such as "WARN config key is deprecated key=scheme
// replacement=disabletls". It handles every level, because a plain logger
// cannot filter by level. A textHandler is safe for concurrent use when its
// logger is.
type textHandler struct {
	// logger receives the lines.
	logger types.StdLogger
	// scopes holds the attributes and groups added with WithAttrs and
	// WithGroup, in order.
	scopes []scope
}

// builtinAttrs is what slog's text handler writes in front of the attributes of a record
// at the Info level that has neither a time nor a message.
const builtinAttrs = `level=INFO msg=""`

// formatters holds idle formatters. Each record takes its own, because formatting an
// attribute can run code that logs another record.
var formatters = sync.Pool{New: func() any {
	formatter := &attrFormatter{handler: nil, text: bytes.Buffer{}}
	formatter.handler = slog.NewTextHandler(&formatter.text, nil)

	return formatter
}}

// New returns the slog logger that receives a service's leveled records.
//
// Parameters:
//   - logger: the logger the library was given.
//
// Returns:
//   - *slog.Logger: the slog logger that logger carries when it carries one,
//     a logger that discards every record when logger is nil, and otherwise a
//     logger that writes each record to logger as one line of text.
func New(logger types.StdLogger) *slog.Logger {
	switch logger := logger.(type) {
	case nil:
		return slog.New(slog.DiscardHandler)
	case *types.SlogLogger:
		return logger.Slog()
	case *attrLogger:
		return logger.logger
	default:
		return slog.New(&textHandler{logger: logger, scopes: nil})
	}
}

// With returns a logger whose leveled records carry the given attributes.
// Text written through its Print methods reaches logger unchanged, so a
// plain logger still gets exactly the text a service prints.
//
// Parameters:
//   - logger: the logger to wrap.
//   - args: attributes as key/value pairs or [slog.Attr] values, as for
//     [slog.Logger.With].
//
// Returns:
//   - types.StdLogger: nil when logger is nil, a [types.SlogLogger] over the
//     attributed slog logger when logger carries one, and otherwise the
//     wrapping logger.
func With(logger types.StdLogger, args ...any) types.StdLogger {
	switch logger := logger.(type) {
	case nil:
		return nil
	case *types.SlogLogger:
		return types.NewSlogLogger(logger.Slog().With(args...))
	case *attrLogger:
		return &attrLogger{StdLogger: logger.StdLogger, logger: logger.logger.With(args...)}
	default:
		return &attrLogger{StdLogger: logger, logger: New(logger).With(args...)}
	}
}

// Log logs a record to logger with a call further up the stack as its source,
// as slog's documentation on wrapping output methods describes. A handler that
// adds the source then shows the service's call instead of the library's
// logging code. Finding that call walks the stack, so a level the logger drops
// returns before it. Errors from the handler are discarded, as [slog.Logger]
// discards them.
//
// Parameters:
//   - ctx: the context of the call, passed to the handler. Nil means the
//     background context.
//   - logger: the logger that receives the record.
//   - skip: how many calls above the function that calls Log the source is.
//     With 0, it is the call to Log.
//   - level: the level of the record.
//   - msg: the message.
//   - args: attributes as key/value pairs or [slog.Attr] values.
//
//nolint:contextcheck // A nil context is replaced with the background context, as slog.Logger does.
func Log(ctx context.Context, logger *slog.Logger, skip int, level slog.Level, msg string, args ...any) {
	if ctx == nil {
		ctx = context.Background()
	}

	if !logger.Enabled(ctx, level) {
		return
	}

	record := slog.NewRecord(time.Now(), level, msg, callerPC(skip))
	record.Add(args...)

	_ = logger.Handler().Handle(ctx, record) //nolint:errcheck // Discarded as slog.Logger discards it.
}

// LogAttrs logs a record to logger as [Log] does, with attributes given as
// [slog.Attr] values. Unlike the arguments of Log, they are not converted to
// interface values, so a record that the logger drops costs no allocation.
//
// Parameters:
//   - ctx: the context of the call, passed to the handler. Nil means the
//     background context.
//   - logger: the logger that receives the record.
//   - skip: how many calls above the function that calls LogAttrs the source
//     is. With 0, it is the call to LogAttrs.
//   - level: the level of the record.
//   - msg: the message.
//   - attrs: the attributes.
//
//nolint:contextcheck // A nil context is replaced with the background context, as slog.Logger does.
func LogAttrs(ctx context.Context, logger *slog.Logger, skip int, level slog.Level, msg string, attrs ...slog.Attr) {
	if ctx == nil {
		ctx = context.Background()
	}

	if !logger.Enabled(ctx, level) {
		return
	}

	record := slog.NewRecord(time.Now(), level, msg, callerPC(skip))
	record.AddAttrs(attrs...)

	_ = logger.Handler().Handle(ctx, record) //nolint:errcheck // Discarded as slog.Logger discards it.
}

// Enabled reports true for every level, because a plain logger cannot filter
// by level.
//
// Returns:
//   - bool: always true.
func (*textHandler) Enabled(context.Context, slog.Level) bool {
	return true
}

// Handle writes the record to the logger as one line.
//
// Parameters:
//   - ctx: passed to the handler that formats the attributes.
//   - record: the record to write.
//
// Returns:
//   - error: an error from formatting the attributes.
//
//nolint:gocritic // slog.Handler defines Handle with a Record value.
func (h *textHandler) Handle(ctx context.Context, record slog.Record) error {
	level, message := record.Level.String(), record.Message

	if len(h.scopes) > 0 {
		record = applyScopes(h.scopes, record)
	}

	var attrs []byte

	if record.NumAttrs() > 0 {
		formatter, _ := formatters.Get().(*attrFormatter) //nolint:errcheck // The pool holds only this type.
		defer formatters.Put(formatter)

		var err error
		if attrs, err = formatter.format(ctx, record); err != nil {
			return err
		}
	}

	h.logger.Print(level + " " + message + string(attrs))

	return nil
}

// WithAttrs returns a handler whose lines also carry attrs.
//
// Parameters:
//   - attrs: the attributes to add.
//
// Returns:
//   - slog.Handler: the new handler.
func (h *textHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}

	return h.withScope(scope{group: "", attrs: attrs})
}

// WithGroup returns a handler that qualifies later attributes with name.
//
// Parameters:
//   - name: the group name. An empty name returns h.
//
// Returns:
//   - slog.Handler: the new handler.
func (h *textHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}

	return h.withScope(scope{group: name, attrs: nil})
}

// withScope returns a copy of h with an addition after its other ones.
//
// Parameters:
//   - added: the addition.
//
// Returns:
//   - *textHandler: the copy.
func (h *textHandler) withScope(added scope) *textHandler {
	return &textHandler{logger: h.logger, scopes: append(slices.Clip(h.scopes), added)}
}

// format formats the attributes of a record.
//
// Parameters:
//   - ctx: passed to slog's text handler.
//   - record: the record.
//
// Returns:
//   - []byte: the attributes, each with a space in front of it. They are valid until the
//     next call.
//   - error: an error from formatting the attributes.
//
//nolint:gocritic // slog passes a Record by value.
func (f *attrFormatter) format(ctx context.Context, record slog.Record) ([]byte, error) {
	// The text in front of the attributes is then the same for every record.
	record.Time, record.Level, record.Message = time.Time{}, slog.LevelInfo, ""

	f.text.Reset()

	if err := f.handler.Handle(ctx, record); err != nil {
		return nil, fmt.Errorf("formatting log attributes: %w", err)
	}

	return bytes.TrimSuffix(bytes.TrimPrefix(f.text.Bytes(), []byte(builtinAttrs)), []byte("\n")), nil
}

// applyScopes returns a record that carries the additions of a handler as well. Attributes
// go in front of everything added later. A group takes in everything added later. The
// values of the added attributes are resolved in the order they were added, because
// resolving one can run code whose result depends on the calls before it.
//
// Parameters:
//   - scopes: the additions, in order.
//   - record: the record.
//
// Returns:
//   - slog.Record: the new record, which has only attributes.
//
//nolint:gocritic // slog passes a Record by value.
func applyScopes(scopes []scope, record slog.Record) slog.Record {
	scoped := slog.Record{} //nolint:exhaustruct // The handler has already read the other fields.

	for i, scope := range scopes {
		if scope.group != "" {
			inner := applyScopes(scopes[i+1:], record)
			grouped := make([]slog.Attr, 0, inner.NumAttrs())

			inner.Attrs(func(attr slog.Attr) bool {
				grouped = append(grouped, attr)

				return true
			})

			scoped.AddAttrs(slog.GroupAttrs(scope.group, grouped...))

			return scoped
		}

		for _, attr := range scope.attrs {
			scoped.AddAttrs(pruneGroups(attr))
		}
	}

	record.Attrs(func(attr slog.Attr) bool {
		scoped.AddAttrs(attr)

		return true
	})

	return scoped
}

// pruneGroups resolves an attribute and leaves out the empty attributes of its groups.
// slog's text handler puts the name of a group that has only empty attributes in front of
// the attributes that follow the group. It skips a group that has none.
//
// Parameters:
//   - attr: the attribute.
//
// Returns:
//   - slog.Attr: the resolved attribute.
func pruneGroups(attr slog.Attr) slog.Attr {
	attr.Value = attr.Value.Resolve()
	if attr.Value.Kind() != slog.KindGroup {
		return attr
	}

	members := attr.Value.Group()
	kept := make([]slog.Attr, 0, len(members))

	for _, member := range members {
		if member = pruneGroups(member); !member.Equal(slog.Attr{}) {
			kept = append(kept, member)
		}
	}

	return slog.GroupAttrs(attr.Key, kept...)
}

// callerPC returns the program counter of the source of the record that [Log]
// or [LogAttrs] logs. Log and LogAttrs call it only for a record the logger
// handles, because walking the stack costs more than the level check. They
// keep the level check in their own bodies, so a dropped record costs no
// further call.
//
// Parameters:
//   - skip: how many calls above the function that calls Log or LogAttrs the
//     source is.
//
// Returns:
//   - uintptr: the program counter of the source.
func callerPC(skip int) uintptr {
	// Skip runtime.Callers, callerPC, and Log or LogAttrs, as slog's
	// documentation on wrapping output methods describes.
	var pcs [1]uintptr

	runtime.Callers(skip+3, pcs[:]) //nolint:mnd // The three frames explained above.

	return pcs[0]
}
