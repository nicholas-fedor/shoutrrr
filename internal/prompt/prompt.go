package prompt

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/mattn/go-colorable"

	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Dialog asks the user questions and reads the answers line by line.
//
// A prop value given for a question answers it without asking. A Dialog is not
// safe for concurrent use.
type Dialog struct {
	// writer receives the prompts and messages.
	writer io.Writer
	// scanner reads the answers, one per line.
	scanner *bufio.Scanner
	// props holds the prop values that answer questions by key.
	props map[string]string
	// err records why the input stopped, so every later query returns it.
	err error
}

// Errors returned by a [Dialog].
var (
	// ErrInputClosed indicates that the input ended before a valid answer was
	// given.
	ErrInputClosed = errors.New("input closed before a valid answer was given")

	// errInvalidBoolFormat indicates that a yes or no answer was neither.
	errInvalidBoolFormat = errors.New("answer must be yes or no")
)

// NewDialog returns a Dialog that reads answers from a reader and writes prompts
// to a writer.
//
// Parameters:
//   - reader: the answers, one per line, or nil for os.Stdin.
//   - writer: the destination for prompts and messages, or nil for os.Stdout.
//   - props: the prop values that answer questions by key, or nil for none.
//
// Returns:
//   - *Dialog: the dialog.
func NewDialog(reader io.Reader, writer io.Writer, props map[string]string) *Dialog {
	if reader == nil {
		reader = os.Stdin
	}

	if writer == nil {
		writer = os.Stdout
	}

	// A Windows console without terminal processing prints escape codes as
	// text. The colorable writer translates them there and returns any other
	// file unchanged.
	if file, ok := writer.(*os.File); ok && file != nil {
		writer = colorable.NewColorable(file)
	}

	return &Dialog{
		writer:  writer,
		scanner: bufio.NewScanner(reader),
		props:   props,
		err:     nil,
	}
}

// QueryBool asks for a yes or no answer and asks again until it gets one.
//
// It accepts the answers [format.ParseBool] reads, such as yes, no, true, and
// false. A valid prop value under the key answers it without asking.
//
// Parameters:
//   - prompt: the question.
//   - key: the prop key whose value answers the question.
//
// Returns:
//   - bool: the answer, or false without one.
//   - error: nil for an answer, else the error [Dialog.QueryString] returns.
func (d *Dialog) QueryBool(prompt, key string) (bool, error) {
	var value bool

	_, err := d.QueryString(prompt, func(answer string) error {
		parsed, ok := format.ParseBool(answer, false)
		if ok {
			value = parsed

			return nil
		}

		return fmt.Errorf(
			"%w: use %v or %v",
			errInvalidBoolFormat,
			format.ColorizeTrue("yes"),
			format.ColorizeFalse("no"),
		)
	}, key)

	return value, err
}

// QueryString asks for an answer and asks again until the answer passes the
// validator.
//
// A prop value under the key that passes the validator answers it without
// asking. A prop value that fails is reported and the question is asked. Once
// the input ends or fails, QueryString and every later query return without
// asking, unless a valid prop value answers them.
//
// Parameters:
//   - prompt: the question.
//   - validator: the check an answer must pass. It must not be nil.
//   - key: the prop key whose value answers the question.
//
// Returns:
//   - string: the answer, or an empty string without one.
//   - error: nil for an answer, else why the input stopped, as [ScanError]
//     reports it.
func (d *Dialog) QueryString(prompt string, validator func(string) error, key string) (string, error) {
	answer, foundProp := d.props[key]
	if foundProp {
		err := validator(answer)
		colAnswer := format.ColorizeValue(answer, false)
		colKey := format.ColorizeProp(key)

		if err == nil {
			d.Writelnf("Using prop value %v for %v", colAnswer, colKey)

			return answer, nil
		}

		d.Writelnf("Supplied prop value %v is not valid for %v: %v", colAnswer, colKey, err)
	}

	for {
		if d.err != nil {
			return "", d.err
		}

		_, _ = fmt.Fprint(d.writer, prompt, " ")

		if !d.scanner.Scan() {
			// A scanner stops for good after an error or the end of input, so
			// prompting again would loop forever.
			d.err = ScanError(d.scanner)

			d.Writelnf("")

			return "", d.err
		}

		answer = d.scanner.Text()

		if err := validator(answer); err != nil {
			d.Writelnf("%v\n", err)

			continue
		}

		return answer, nil
	}
}

// Writelnf writes a formatted message followed by a line break.
//
// Parameters:
//   - fmtStr: the format string.
//   - v: the values for the format string.
func (d *Dialog) Writelnf(fmtStr string, v ...any) {
	_, _ = fmt.Fprintf(d.writer, fmtStr+"\n", v...)
}

// ScanError returns why a scanner stopped, once its Scan has returned false.
//
// Parameters:
//   - scanner: the stopped scanner.
//
// Returns:
//   - error: an error wrapping the read error, or [ErrInputClosed] when the
//     input ended.
func ScanError(scanner *bufio.Scanner) error {
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("reading input: %w", err)
	}

	return ErrInputClosed
}

// KnownProps returns the props keyed in lower case, after checking that each one
// names a key the caller reads. Keys match in any case, as service URL keys do.
//
// Parameters:
//   - props: the props as given, which may be nil.
//   - keys: the lower-case keys the caller reads.
//
// Returns:
//   - map[string]string: the props by lower-case key.
//   - error: an error wrapping [types.ErrInvalidProp] and either
//     [format.ErrInvalidConfigKey], which names a prop the caller does not read
//     and lists the keys, or [format.ErrConflictingKeys], which names both
//     spellings of one key.
func KnownProps(props map[string]string, keys ...string) (map[string]string, error) {
	// given holds each prop's key as the user spelled it, by its lower-case key.
	given := make(map[string]string, len(props))

	// The keys are sorted, so the error names the same props on every run.
	for _, key := range slices.Sorted(maps.Keys(props)) {
		lower := strings.ToLower(key)
		if !slices.Contains(keys, lower) {
			return nil, fmt.Errorf("%w: %w: %q (available: %s)",
				types.ErrInvalidProp, format.ErrInvalidConfigKey, key, strings.Join(slices.Sorted(slices.Values(keys)), ", "))
		}

		if first, repeated := given[lower]; repeated {
			return nil, fmt.Errorf("%w: %w: %q and %q", types.ErrInvalidProp, format.ErrConflictingKeys, first, key)
		}

		given[lower] = key
	}

	known := make(map[string]string, len(given))
	for lower, key := range given {
		known[lower] = props[key]
	}

	return known, nil
}

// KnownArgs checks that no more args were given than the caller reads.
//
// Parameters:
//   - args: the args as given, which may be nil.
//   - most: how many args the caller reads.
//
// Returns:
//   - error: nil when the args fit, else an error wrapping
//     [types.ErrInvalidArgs] that gives both counts.
func KnownArgs(args []string, most int) error {
	if len(args) <= most {
		return nil
	}

	if most == 0 {
		return fmt.Errorf("%w: %d given, none read", types.ErrInvalidArgs, len(args))
	}

	return fmt.Errorf("%w: %d given, at most %d read", types.ErrInvalidArgs, len(args), most)
}
