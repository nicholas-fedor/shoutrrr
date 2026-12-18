package format

import (
	"strings"
	"sync"

	"github.com/yuin/goldmark/v2/parser"
	"github.com/yuin/goldmark/v2/renderer/html"
	"github.com/yuin/goldmark/v2/util"
)

// markdownConverter holds the parser and renderer that turn Markdown into HTML.
type markdownConverter struct {
	// parser reads Markdown into a document tree.
	parser parser.Parser
	// renderer writes a document tree as HTML.
	renderer html.Renderer
}

// sharedMarkdownConverter returns the converter that every Markdown conversion
// uses. It is built at its first use, so a program that never converts
// Markdown does not build it. goldmark keeps the state of a conversion apart
// from the parser and renderer, so conversions may run at the same time.
var sharedMarkdownConverter = sync.OnceValue(newMarkdownConverter)

// markdownToHTML renders Markdown to the HTML that [ConvertFormat] describes.
//
// Parameters:
//   - body: the Markdown text.
//
// Returns:
//   - string: the HTML, without a line break at its end.
func markdownToHTML(body string) string {
	converter := sharedMarkdownConverter()

	var out strings.Builder

	// HTML tags make the output longer than its Markdown, so the builder starts
	// with room for half as much again.
	out.Grow(len(body) + len(body)/2)

	//nolint:errcheck // A write to a strings.Builder cannot fail.
	_ = converter.renderer.RenderStringSource(&out, body, converter.parser.ParseStringSource(body))

	return strings.TrimSuffix(out.String(), "\n")
}

// newMarkdownConverter builds the Markdown converter.
//
// The parser reads every CommonMark construct but HTML, in goldmark's default
// order, so HTML written in the Markdown is read as text and escaped. The
// renderer turns each line break into a <br> tag.
//
// Returns:
//   - markdownConverter: the converter.
func newMarkdownConverter() markdownConverter {
	return markdownConverter{
		parser: parser.New(
			parser.WithDefaultParsers(false),
			parser.WithBlockParsers(inOrder(
				parser.NewSetextHeadingParser(),
				parser.NewThematicBreakParser(),
				parser.NewListParser(),
				parser.NewListItemParser(),
				parser.NewCodeBlockParser(),
				parser.NewATXHeadingParser(),
				parser.NewFencedCodeBlockParser(),
				parser.NewBlockquoteParser(),
				parser.NewParagraphParser(),
			)...),
			parser.WithInlineParsers(inOrder(
				parser.NewCodeSpanParser(),
				parser.NewLinkParser(),
				parser.NewAutoLinkParser(),
				parser.NewEmphasisParser(),
			)...),
			parser.WithParagraphTransformers(inOrder(parser.LinkReferenceParagraphTransformer)...),
		),
		renderer: html.New(html.WithHardWraps()),
	}
}

// inOrder gives values rising priorities in the order they are listed, which
// is the order goldmark tries them in.
//
// Parameters:
//   - values: the parsers or transformers, first tried first.
//
// Returns:
//   - []util.PrioritizedValue[T]: the values with their priorities.
func inOrder[T any](values ...T) []util.PrioritizedValue[T] {
	prioritized := make([]util.PrioritizedValue[T], len(values))

	for i, value := range values {
		prioritized[i] = util.Prioritized(value, i)
	}

	return prioritized
}
