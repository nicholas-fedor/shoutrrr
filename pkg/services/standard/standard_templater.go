package standard

import (
	"fmt"
	"maps"
	"os"
	"sync/atomic"
	"text/template"
)

// Templater is the standard implementation of ApplyTemplate using the "text/template" library.
// It is safe to use from several goroutines, so a service can read its
// templates on each send while they are set.
type Templater struct {
	// templates holds each template by its ID, or nil before the first set. A
	// set stores a new map, so a read never sees one being changed.
	templates atomic.Pointer[map[string]*template.Template]
}

// GetTemplate attempts to retrieve the template identified with templateID.
//
// Parameters:
//   - templateID: the ID the template was set with.
//
// Returns:
//   - *template.Template: the template, or nil when none has the ID.
//   - bool: whether a template has the ID.
func (t *Templater) GetTemplate(templateID string) (*template.Template, bool) {
	templates := t.templates.Load()
	if templates == nil {
		return nil, false
	}

	tpl, found := (*templates)[templateID]

	return tpl, found
}

// SetTemplateFile creates a new template from the file and stores it under templateID.
//
// Parameters:
//   - templateID: the ID to store the template under, replacing any template
//     it already names.
//   - file: the path of the template file.
//
// Returns:
//   - error: the error from reading the file or parsing the template.
func (t *Templater) SetTemplateFile(templateID, file string) error {
	bytes, err := os.ReadFile(file) // #nosec G304 -- The caller names the template file to read.
	if err != nil {
		return fmt.Errorf("reading template file %q for ID %q: %w", file, templateID, err)
	}

	return t.SetTemplateString(templateID, string(bytes))
}

// SetTemplateString creates a new template from the body and stores it under templateID.
//
// Parameters:
//   - templateID: the ID to store the template under, replacing any template
//     it already names.
//   - body: the template text.
//
// Returns:
//   - error: the error from parsing the template. A failed parse stores
//     nothing.
func (t *Templater) SetTemplateString(templateID, body string) error {
	tpl, err := template.New("").Parse(body)
	if err != nil {
		return fmt.Errorf("parsing template string for ID %q: %w", templateID, err)
	}

	// A set that loses a race with another set copies the map again.
	for {
		current := t.templates.Load()

		var stored map[string]*template.Template
		if current != nil {
			stored = *current
		}

		next := make(map[string]*template.Template, len(stored)+1)
		maps.Copy(next, stored)
		next[templateID] = tpl

		if t.templates.CompareAndSwap(current, &next) {
			return nil
		}
	}
}
