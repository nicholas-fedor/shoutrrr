// Package farazsms sends SMS notifications through the official Faraz SMS web service.
//
// # URL Format
//
//	farazsms://API_KEY@LINE_NUMBER/RECIPIENT_1[/RECIPIENT_2/...][?title=TITLE][&numberformat=english][&pattern=CODE][&attribute=NAME]
//
// The API key is the user of the service URL. The sender line number is the host.
// Each recipient is one path segment.
//
// Requests are JSON POST requests to https://api.farazsms.com, authenticated with
// the Api-Key header. A simple send posts every recipient to /ws/v1/sms/simple.
// When pattern is set, each recipient is posted to /ws/v1/sms/pattern, and the
// message is sent as the pattern attribute named by attribute (default "message").
//
// Documentation: https://docs.farazsms.com
package farazsms
