package logbridge

import (
	"bytes"
	"context"
	"log"
	"log/slog"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// loggingValue is an attribute value that logs a record when it is resolved.
type loggingValue struct {
	// logger receives the record.
	logger *slog.Logger
}

// countingValue is an attribute value that counts how often it is resolved.
type countingValue struct {
	// count is the number of times.
	count *int
}

// LogValue logs a record and returns a fixed text.
//
// Returns:
//   - slog.Value: the text.
func (v loggingValue) LogValue() slog.Value {
	v.logger.Info("inner", "count", 1)

	return slog.StringValue("resolved")
}

// LogValue counts the call.
//
// Returns:
//   - slog.Value: the number of calls so far.
func (v countingValue) LogValue() slog.Value {
	*v.count++

	return slog.IntValue(*v.count)
}

// TestNew verifies which slog logger each kind of library logger turns into.
func TestNew(t *testing.T) {
	t.Parallel()

	t.Run("nil discards", func(t *testing.T) {
		t.Parallel()

		assert.False(t, New(nil).Enabled(t.Context(), slog.LevelError))
	})

	t.Run("slog logger as given", func(t *testing.T) {
		t.Parallel()

		logger := slog.New(slog.DiscardHandler)
		assert.Same(t, logger, New(types.NewSlogLogger(logger)))
	})

	t.Run("wrapped logger keeps its attributes", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer

		New(With(log.New(&out, "", 0), "service", "ntfy")).Warn("sending without TLS")
		assert.Equal(t, "WARN sending without TLS service=ntfy\n", out.String())
	})

	t.Run("plain logger gets lines", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer

		New(log.New(&out, "", 0)).Info("sent")
		assert.Equal(t, "INFO sent\n", out.String())
	})
}

// TestTextHandler verifies the line a plain logger receives for each record:
// the level, the message, then the attributes quoted and grouped as slog's
// text handler writes them.
func TestTextHandler(t *testing.T) {
	t.Parallel()

	// tests lists log calls with the line each should write.
	tests := []struct {
		log  func(logger *slog.Logger)
		name string
		want string
	}{
		{
			name: "debug",
			log:  func(logger *slog.Logger) { logger.Debug("sent") },
			want: "DEBUG sent",
		},
		{
			name: "info",
			log:  func(logger *slog.Logger) { logger.Info("sent") },
			want: "INFO sent",
		},
		{
			name: "warn with attributes",
			log: func(logger *slog.Logger) {
				logger.Warn("config key is deprecated", "key", "scheme", "replacement", "disabletls")
			},
			want: "WARN config key is deprecated key=scheme replacement=disabletls",
		},
		{
			name: "error",
			log:  func(logger *slog.Logger) { logger.Error("failed") },
			want: "ERROR failed",
		},
		{
			name: "quoted value",
			log:  func(logger *slog.Logger) { logger.Info("failed", "error", `bad "x" y`) },
			want: `INFO failed error="bad \"x\" y"`,
		},
		{
			name: "with attributes",
			log:  func(logger *slog.Logger) { logger.With("service", "mqtt").Warn("port", "port", 1883) },
			want: "WARN port service=mqtt port=1883",
		},
		{
			name: "with group",
			log:  func(logger *slog.Logger) { logger.WithGroup("tls").Info("connected", "verify", false) },
			want: "INFO connected tls.verify=false",
		},
		{
			name: "with nested groups and attributes",
			log: func(logger *slog.Logger) {
				logger.With("a", 1).WithGroup("b").With("c", 2).WithGroup("d").Info("sent", "e", 3)
			},
			want: "INFO sent a=1 b.c=2 b.d.e=3",
		},
		{
			name: "with a group that has only an empty attribute",
			log: func(logger *slog.Logger) {
				logger.With(slog.GroupAttrs("tls", slog.Attr{})).Info("sent", "status", 200)
			},
			want: "INFO sent status=200",
		},
		{
			name: "with nested groups that have only empty attributes",
			log: func(logger *slog.Logger) {
				logger.With(slog.GroupAttrs("tls", slog.GroupAttrs("peer", slog.Attr{}))).WithGroup("http").Info("sent", "status", 200)
			},
			want: "INFO sent http.status=200",
		},
		{
			name: "group attribute",
			log:  func(logger *slog.Logger) { logger.Info("failed", slog.Group("response", "status", 500)) },
			want: "INFO failed response.status=500",
		},
		{
			name: "empty group name",
			log:  func(logger *slog.Logger) { logger.WithGroup("").Info("sent", "count", 1) },
			want: "INFO sent count=1",
		},
		{
			name: "group without attributes",
			log:  func(logger *slog.Logger) { logger.WithGroup("tls").Info("sent") },
			want: "INFO sent",
		},
		{
			name: "empty attributes",
			log:  func(logger *slog.Logger) { logger.With().Info("sent") },
			want: "INFO sent",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer

			tt.log(New(log.New(&out, "", 0)))
			assert.Equal(t, tt.want+"\n", out.String())
		})
	}
}

// TestTextHandlerBuiltinKeys verifies that attributes keyed time, level, or
// msg reach a plain logger, while the record's own time, level, and message
// are not repeated among the attributes.
func TestTextHandlerBuiltinKeys(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	at := time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)

	New(log.New(&out, "", 0)).Warn("retry scheduled",
		"time", at, "level", "high", "msg", "other", "msg", "retry scheduled")

	assert.Equal(t,
		`WARN retry scheduled time=2026-10-28T12:00:00.000Z level=high msg=other msg="retry scheduled"`+"\n",
		out.String())
}

// TestTextHandlerNestedLog verifies that an attribute can log to the same logger while
// its record is formatted. Both records arrive whole.
func TestTextHandlerNestedLog(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	logger := New(log.New(&out, "", 0)).With("service", "ntfy")

	logger.Info("outer", "value", loggingValue{logger: logger})

	assert.Equal(t, "INFO inner service=ntfy count=1\nINFO outer service=ntfy value=resolved\n", out.String())
}

// TestTextHandlerLoggerValue verifies that each record shows the current value of an
// attribute that was added to the logger.
func TestTextHandlerLoggerValue(t *testing.T) {
	t.Parallel()

	var (
		out  bytes.Buffer
		sent int
	)

	logger := New(log.New(&out, "", 0)).With("sent", countingValue{count: &sent}).WithGroup("tls")

	logger.Info("first", "verify", true)
	logger.Info("second")

	assert.Equal(t, "INFO first sent=1 tls.verify=true\nINFO second sent=2\n", out.String())
}

// TestTextHandlerLoggerValueOrder verifies that the values of the logger's attributes are
// resolved in the order they were added, before the values of the record.
func TestTextHandlerLoggerValueOrder(t *testing.T) {
	t.Parallel()

	var (
		out   bytes.Buffer
		count int
	)

	value := countingValue{count: &count}
	logger := New(log.New(&out, "", 0)).
		With("a", value).
		With("b", value, slog.Group("c", "d", value)).
		WithGroup("tls").
		With("e", value)

	logger.Info("first", "f", value)
	logger.Info("second", "f", value)

	assert.Equal(t,
		"INFO first a=1 b=2 c.d=3 tls.e=4 tls.f=5\nINFO second a=6 b=7 c.d=8 tls.e=9 tls.f=10\n",
		out.String())
}

// TestLog verifies that Log gives the record the caller's location as its
// source, passes the caller's context, and replaces a nil context with the
// background context. A disabled level logs nothing.
func TestLog(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	logger := newSourceLogger(&out)

	Log(t.Context(), logger, 0, slog.LevelDebug, "discarded")
	assert.Empty(t, out.String())

	_, file, line, _ := runtime.Caller(0)

	Log(nil, logger, 0, slog.LevelWarn, "sending without TLS", "service", "ntfy") //nolint:staticcheck // Checks that a nil context is replaced.

	assert.Equal(t,
		"level=WARN source="+file+":"+strconv.Itoa(line+2)+` msg="sending without TLS" service=ntfy`+"\n",
		out.String())
}

// TestLogSkip verifies that Log names as its source the call the given number
// of calls above the function that calls Log, as a function that logs for its
// caller needs.
func TestLogSkip(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	logger := newSourceLogger(&out)

	_, file, line, _ := runtime.Caller(0)

	logForCaller(logger)

	assert.Equal(t, "level=WARN source="+file+":"+strconv.Itoa(line+2)+" msg=insecure\n", out.String())
}

// TestLogAttrs verifies that LogAttrs logs its attributes as given and names
// as its source the call the given number of calls above the function that
// calls LogAttrs. It replaces a nil context with the background context. A
// disabled level logs nothing.
func TestLogAttrs(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	logger := newSourceLogger(&out)

	LogAttrs(t.Context(), logger, 0, slog.LevelDebug, "discarded", slog.String("service", "ntfy"))
	assert.Empty(t, out.String())

	_, file, line, _ := runtime.Caller(0)

	LogAttrs(nil, logger, 0, slog.LevelWarn, "sending without TLS", //nolint:staticcheck // Checks that a nil context is replaced.
		slog.String("service", "ntfy"), slog.Int("port", 80))

	logAttrsForCaller(logger)

	assert.Equal(t,
		"level=WARN source="+file+":"+strconv.Itoa(line+2)+` msg="sending without TLS" service=ntfy port=80`+"\n"+
			"level=WARN source="+file+":"+strconv.Itoa(line+5)+" msg=insecure\n",
		out.String())
}

// TestTextHandlerConcurrent verifies that loggers derived from one handler
// can log at the same time, each record as one whole line. Run it with -race.
func TestTextHandlerConcurrent(t *testing.T) {
	t.Parallel()

	var (
		out bytes.Buffer
		wg  sync.WaitGroup
	)

	logger := New(log.New(&out, "", 0))

	for range 8 {
		wg.Go(func() { logger.With("service", "ntfy").WithGroup("tls").Warn("insecure", "verify", false) })
	}

	wg.Wait()

	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	require.Len(t, lines, 8)

	for _, line := range lines {
		assert.Equal(t, "WARN insecure service=ntfy tls.verify=false", line)
	}
}

// TestTextHandlerConcurrentRecords verifies that records logged to one logger at the same
// time keep their own level, message and attributes. Run it with -race.
func TestTextHandlerConcurrentRecords(t *testing.T) {
	t.Parallel()

	const records = 64

	var (
		out bytes.Buffer
		wg  sync.WaitGroup
	)

	logger := New(log.New(&out, "", 0)).With("service", "ntfy")
	want := make([]string, records)

	for i := range records {
		number := strconv.Itoa(i)
		level := slog.Level(i)
		want[i] = level.String() + " message " + number + " service=ntfy number=" + number

		wg.Go(func() { logger.Log(t.Context(), level, "message "+number, "number", i) })
	}

	wg.Wait()

	assert.ElementsMatch(t, want, strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n"))
}

// TestTextHandlerEmptyScopes verifies that adding no attributes, or a group
// without a name, returns the same handler. slog.Logger skips the handler in
// both cases, so the handler is called directly.
func TestTextHandlerEmptyScopes(t *testing.T) {
	t.Parallel()

	handler := New(log.New(&bytes.Buffer{}, "", 0)).Handler()

	assert.Same(t, handler, handler.WithAttrs(nil))
	assert.Same(t, handler, handler.WithGroup(""))
}

// TestTextHandlerSiblings verifies that loggers derived from the same logger
// keep their own attributes, even when the attributes they share leave spare
// room behind them.
func TestTextHandlerSiblings(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	parent := New(log.New(&out, "", 0)).With("a", 1).With("b", 2).With("c", 3)
	first := parent.With("d", "first")
	second := parent.With("d", "second")

	first.Info("sent")
	second.Info("sent")

	assert.Equal(t, "INFO sent a=1 b=2 c=3 d=first\nINFO sent a=1 b=2 c=3 d=second\n", out.String())
}

// TestWith verifies that a wrapped logger passes printed text to the logger it
// wraps unchanged, and adds its attributes only to leveled records.
func TestWith(t *testing.T) {
	t.Parallel()

	t.Run("plain logger", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer

		logger := With(log.New(&out, "", 0), "service", "logger")
		logger.Print("raw ", "text")
		logger.Printf("raw %d", 1)
		logger.Println("raw", 2)
		New(logger).Warn("sending without TLS")

		assert.Equal(t, "raw text\nraw 1\nraw 2\nWARN sending without TLS service=logger\n", out.String())
	})

	t.Run("nested", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer

		logger := With(With(log.New(&out, "", 0), "a", 1), "b", 2)
		logger.Print("raw")
		New(logger).Info("sent")

		assert.Equal(t, "raw\nINFO sent a=1 b=2\n", out.String())
	})

	t.Run("slog logger", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer

		logger := With(types.NewSlogLogger(newTextLogger(&out)), "service", "logger")
		logger.Print("raw ", "text")
		logger.Printf("raw %d", 1)
		logger.Println("raw", 2)
		New(logger).Warn("sending without TLS")

		assert.Equal(t,
			`level=INFO msg="raw text" service=logger`+"\n"+
				`level=INFO msg="raw 1" service=logger`+"\n"+
				`level=INFO msg="raw 2" service=logger`+"\n"+
				`level=WARN msg="sending without TLS" service=logger`+"\n",
			out.String())
	})

	t.Run("nil", func(t *testing.T) {
		t.Parallel()

		assert.Nil(t, With(nil, "service", "ntfy"))
	})
}

// logForCaller logs a warning to logger whose source is the call to
// logForCaller, as a function that logs for its caller does.
//
// Parameters:
//   - logger: the logger that receives the warning.
func logForCaller(logger *slog.Logger) {
	Log(context.Background(), logger, 1, slog.LevelWarn, "insecure")
}

// logAttrsForCaller logs a warning to logger with LogAttrs whose source is the
// call to logAttrsForCaller, as a function that logs for its caller does.
//
// Parameters:
//   - logger: the logger that receives the warning.
func logAttrsForCaller(logger *slog.Logger) {
	LogAttrs(context.Background(), logger, 1, slog.LevelWarn, "insecure")
}

// newSourceLogger returns a slog logger that writes records at Info and above
// to out with slog's text handler, with each record's source. It leaves out
// the time so the output can be compared.
//
// Parameters:
//   - out: the buffer that receives the records.
//
// Returns:
//   - *slog.Logger: the logger.
func newSourceLogger(out *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewTextHandler(out, &slog.HandlerOptions{
		AddSource:   true,
		Level:       slog.LevelInfo,
		ReplaceAttr: dropTime,
	}))
}

// newTextLogger returns a slog logger that writes records to out with slog's
// text handler, leaving out the time so the output can be compared.
//
// Parameters:
//   - out: the buffer that receives the records.
//
// Returns:
//   - *slog.Logger: the logger.
func newTextLogger(out *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewTextHandler(out, &slog.HandlerOptions{
		AddSource:   false,
		Level:       slog.LevelDebug,
		ReplaceAttr: dropTime,
	}))
}

// dropTime leaves the time out of a record written by slog's text handler, so
// the output can be compared. It suits [slog.HandlerOptions.ReplaceAttr].
//
// Parameters:
//   - groups: the groups of attr.
//   - attr: the attribute.
//
// Returns:
//   - slog.Attr: an empty attribute for the record's time, and attr otherwise.
func dropTime(groups []string, attr slog.Attr) slog.Attr {
	if len(groups) == 0 && attr.Key == slog.TimeKey {
		return slog.Attr{}
	}

	return attr
}
