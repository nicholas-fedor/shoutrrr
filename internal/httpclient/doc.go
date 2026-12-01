// Package httpclient holds the HTTP client of a notification service and
// bounds the time of its sends.
//
// A service sends through the client a caller injects with SetHTTPClient, or
// through a default client. A [Holder] keeps both. It treats a nil client,
// including a nil *http.Client, as no client. The Holder builds the default
// once, when a send first needs it, and reuses it after that. When the user
// turns off TLS certificate verification, the service sends through
// [Holder.InsecureClient] instead, which keeps a second default client. A
// service that keeps an exported client field for compatibility sends through
// [Holder.Prefer].
//
// The default clients refuse a redirect to another host or from HTTPS to HTTP
// with [ErrRedirectRefused]. Such a redirect could carry a service's
// credentials elsewhere. They also refuse a redirect that changes the request
// method, except a 303, because a POST resent as a GET never delivers its
// message. [NewClient] builds a client with the same policy for code that does
// not send through a Holder. An injected client keeps its owner's redirect
// policy.
//
// [BoundContext] bounds a send whose context has no deadline, such as a
// service's own Send method called without the router. [SendItems] sends a
// send's items one after another, such as its chats or message batches, and
// an [ItemBudget] decides how long each item may take. [RetryAfter] reads the
// wait that a rate-limited response asks for, so services read the header
// alike.
// [Duration] turns a wait that a response body gives as a count of a unit
// into a [time.Duration] the same way.
package httpclient
