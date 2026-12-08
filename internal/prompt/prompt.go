package prompt

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/mattn/go-colorable"

	"github.com/nicholas-fedor/shoutrrr/pkg/color"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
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
	// answerColor colors the answer the terminal echoes.
	answerColor *color.Color
	// err records why the input stopped, such as [ErrInputClosed].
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
//   - reader: the answers, one per line.
//   - writer: the destination for prompts and messages.
//   - props: the prop values that answer questions by key, or nil for none.
//
// Returns:
//   - *Dialog: the dialog.
func NewDialog(reader io.Reader, writer io.Writer, props map[string]string) *Dialog {
	// A Windows console without terminal processing prints escape codes as
	// text. The colorable writer translates them there and returns any other
	// file unchanged.
	if file, ok := writer.(*os.File); ok && file != nil {
		writer = colorable.NewColorable(file)
	}

	return &Dialog{
		writer:      writer,
		scanner:     bufio.NewScanner(reader),
		props:       props,
		answerColor: color.New(color.FgHiWhite),
		err:         nil,
	}
}

// Err reports why the dialog stopped reading input.
//
// Once the input ends or fails, every query returns without prompting, and the
// prop values supplied for later queries are still used. Generators check Err
// after their queries to tell an empty answer from missing input.
//
// Returns:
//   - error: [ErrInputClosed] when the input ended before a valid answer, the
//     read error when reading failed, or nil while input is still available.
func (d *Dialog) Err() error {
	return d.err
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
//   - bool: the answer, or false when the input ended first.
func (d *Dialog) QueryBool(prompt, key string) bool {
	var value bool

	d.QueryString(prompt, func(answer string) error {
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

	return value
}

// QueryString asks for an answer and asks again until the answer passes the
// validator.
//
// A prop value under the key that passes the validator answers it without
// asking. A prop value that fails is reported and the question is asked. Once
// the input ends or fails, QueryString and every later query return an empty
// answer without asking, unless a valid prop value answers them, and
// [Dialog.Err] reports why.
//
// Parameters:
//   - prompt: the question.
//   - validator: the check an answer must pass. It must not be nil.
//   - key: the prop key whose value answers the question.
//
// Returns:
//   - string: the answer, or an empty string when the input ended first.
func (d *Dialog) QueryString(prompt string, validator func(string) error, key string) string {
	answer, foundProp := d.props[key]
	if foundProp {
		err := validator(answer)
		colAnswer := format.ColorizeValue(answer, false)
		colKey := format.ColorizeProp(key)

		if err == nil {
			d.Writelnf("Using prop value %v for %v", colAnswer, colKey)

			return answer
		}

		d.Writelnf("Supplied prop value %v is not valid for %v: %v", colAnswer, colKey, err)
	}

	for {
		if d.err != nil {
			return ""
		}

		_, _ = fmt.Fprint(d.writer, prompt, " ")

		// The color's codes go to the writer with the prompt, so they reach the
		// same output as the prompt's own colors.
		d.answerColor.SetWriter(d.writer)

		scanned := d.scanner.Scan()

		d.answerColor.UnsetWriter(d.writer)

		if !scanned {
			// A scanner stops for good after an error or the end of input, so
			// prompting again would loop forever.
			d.err = ScanError(d.scanner)

			d.Writelnf("")

			return ""
		}

		answer = d.scanner.Text()

		if err := validator(answer); err != nil {
			d.Writelnf("%v\n", err)

			continue
		}

		return answer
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
