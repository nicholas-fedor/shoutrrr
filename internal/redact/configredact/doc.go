// Package configredact finds the credentials in a service's config, so that they can be
// removed from the text of a server.
//
// The `sensitive:"true"` tag of a config field decides what is a credential, as it does
// when a config is shown. [Secrets] returns the values of these fields for
// [redact.ServerText].
//
// It is a package of its own, because it depends on package format and its Markdown and
// HTML libraries. Package redact serves the JSON client too, which needs none of them.
package configredact
