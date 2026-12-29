package router

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/nicholas-fedor/shoutrrr/internal/logbridge"
	"github.com/nicholas-fedor/shoutrrr/internal/logging"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// ServiceRouter is responsible for routing a message to a specific notification service using the notification URL.
//
// Configure a router before sending through it. AddService, SetLogger, and
// the Timeout field must not change while other calls run. After that, the
// sends, Route, Enqueue, and Flush are safe to call from several goroutines.
// On a nil router, the sends and Route report [ErrNoSenders], and Close and
// Flush do nothing.
type ServiceRouter struct {
	logger     types.StdLogger
	httpClient types.HTTPClient
	//nolint:containedctx // Intentional: router derives per-service timeout contexts from this base.
	ctx         context.Context
	dialContext types.DialContextFunc
	services    []types.Service
	// queue holds the messages that Enqueue added and Flush has not sent.
	queue []string
	// queueMu guards the queue.
	queueMu sync.Mutex
	// Timeout, when positive, is the exact fixed timeout for every service.
	// Zero uses each service's own budget, with [DefaultTimeout] as the floor.
	Timeout time.Duration
}

// DefaultTimeout is the send budget used when a service does not report a longer one.
const DefaultTimeout = types.DefaultSendTimeout

// lateResultWait is how long the router waits for a service's result after its
// budget has run out. A service needs a moment to notice the end of its context
// and return its error, which can take over 100 milliseconds on an overloaded
// machine. A service that ignores its context holds up the send for the whole
// wait.
const lateResultWait = 500 * time.Millisecond

// Errors the router returns.
var (
	// ErrNoSenders is returned by a send on a nil router.
	ErrNoSenders = errors.New("error sending message: no senders")
	// ErrServiceTimeout reports a service whose send budget ran out while the
	// caller's context was still live. It wraps the service's own error when
	// that error arrives within half a second after the budget ran out. A part of
	// a send with an earlier deadline of its own, such as one target of several,
	// is reported with the service's error alone.
	ErrServiceTimeout = errors.New("failed to send: timed out")
	// ErrCustomURLsNotSupported reports a custom URL, such as
	// generic+https://, for a service that does not accept one.
	ErrCustomURLsNotSupported = errors.New("custom URLs are not supported by service")
	// ErrUnknownService reports a URL scheme that names no service.
	ErrUnknownService = errors.New("unknown service")
	// ErrParseURLFailed reports a service URL that does not parse.
	ErrParseURLFailed = errors.New("failed to parse URL")
	// ErrCustomURLConversion reports a custom URL that its service could not
	// turn into a service URL.
	ErrCustomURLConversion = errors.New("failed to convert custom URL")
	// ErrEmptyFragment indicates a service URL that ends in a "#" with nothing
	// after it. A parsed URL cannot tell that from a URL without one, so the
	// "#", such as an MQTT wildcard written unescaped, would be lost.
	ErrEmptyFragment = errors.New("service URL ends in an empty fragment")
)

// New creates a new service router using the specified logger and service URLs.
//
// Deprecated: Use NewWithOptions.
//
//go:fix inline
func New(logger types.StdLogger, serviceURLs ...string) (*ServiceRouter, error) {
	return NewWithOptions(logger, types.SenderOptions{}, serviceURLs...)
}

// NewWithOptions creates a new service router using the specified logger, options,
// and service URLs. If opts.HTTPClient is non-nil, it will be injected into
// services that support it (via SetHTTPClient). If opts.DialContext is non-nil,
// it will be injected into services that implement [types.DialContextSetter].
//
// Parameters:
//   - logger: the logger for service output, or nil to discard it.
//   - opts: the sender options, including timeout, HTTP client, and dial function.
//   - serviceURLs: the service URLs to initialize.
//
// Returns:
//   - *ServiceRouter: the initialized router.
//   - error: an error if any service fails to initialize.
func NewWithOptions(logger types.StdLogger, opts types.SenderOptions, serviceURLs ...string) (*ServiceRouter, error) {
	router := ServiceRouter{
		logger:      logger,
		services:    nil,
		queue:       nil,
		queueMu:     sync.Mutex{},
		Timeout:     opts.Timeout,
		httpClient:  opts.HTTPClient,
		dialContext: opts.DialContext,
		ctx:         context.Background(),
	}

	for i, serviceURL := range serviceURLs {
		if err := router.AddService(serviceURL); err != nil {
			return nil, fmt.Errorf("error initializing router services: URL %d: %w", i, err)
		}
	}

	return &router, nil
}

// AddService initializes the specified service from its URL, and adds it if no errors occur.
//
// Parameters:
//   - serviceURL: the service URL to initialize and add.
//
// Returns:
//   - error: an error if initialization fails.
func (r *ServiceRouter) AddService(serviceURL string) error {
	service, err := r.initService(serviceURL)
	if err == nil {
		r.services = append(r.services, service)
	}

	return err
}

// Close closes every service that holds resources between sends, such as the
// MQTT connection. Services without resources are skipped. The router can still
// send afterwards, and services reopen their resources as needed.
//
// Returns:
//   - error: the services' close failures joined, each a *types.TargetError, or
//     nil when every close succeeds.
func (r *ServiceRouter) Close() error {
	if r == nil {
		return nil
	}

	var errs []error

	for i, service := range r.services {
		closer, ok := service.(io.Closer)
		if !ok {
			continue
		}

		if err := closer.Close(); err != nil {
			errs = append(errs, &types.TargetError{URL: service.GetID(), Index: i, Err: err})
		}
	}

	return errors.Join(errs...)
}

// Enqueue adds the message to an internal queue and sends it when Flush is
// invoked.
//
// Parameters:
//   - message: the message to queue.
//   - v: optional format arguments for the message.
func (r *ServiceRouter) Enqueue(message string, v ...any) {
	if len(v) > 0 {
		message = fmt.Sprintf(message, v...)
	}

	r.queueMu.Lock()
	defer r.queueMu.Unlock()

	r.queue = append(r.queue, message)
}

// ExtractServiceName extracts the service name from a service URL.
//
// A URL that ends in a "#" with nothing after it is rejected. The parsed URL
// would be the same as without the "#", so a service could not tell that it
// was there, such as an MQTT wildcard written unescaped.
//
// Parameters:
//   - rawURL: the raw service URL.
//
// Returns:
//   - string: the extracted service scheme.
//   - *url.URL: the parsed URL.
//   - error: [ErrParseURLFailed] if parsing fails, or [ErrEmptyFragment].
func (r *ServiceRouter) ExtractServiceName(rawURL string) (string, *url.URL, error) {
	serviceURL, err := url.Parse(rawURL)
	if err != nil {
		// Parse errors quote parts of the URL, such as an invalid port, which can
		// carry credentials, so the cause is not included.
		return "", &url.URL{}, ErrParseURLFailed
	}

	// url.Parse splits at the first "#", so the fragment is empty exactly when
	// nothing follows that "#".
	if _, fragment, found := strings.Cut(rawURL, "#"); found && fragment == "" {
		return "", &url.URL{}, ErrEmptyFragment
	}

	scheme := serviceURL.Scheme
	schemeParts := strings.Split(scheme, "+")

	if len(schemeParts) > 1 {
		scheme = schemeParts[0]
	}

	return scheme, serviceURL, nil
}

// Flush sends all messages that have been queued up as a combined message,
// and empties the queue. It sends nothing when the queue is empty. Messages
// queued while it sends wait for the next Flush.
//
// Parameters:
//   - params: the parameters to apply to the combined message.
func (r *ServiceRouter) Flush(params *types.Params) {
	if r == nil {
		return
	}

	r.queueMu.Lock()
	queue := r.queue
	r.queue = nil
	r.queueMu.Unlock()

	if len(queue) == 0 {
		return
	}

	// Flush is meant to be deferred, so it has no caller to report failures to.
	_ = r.Send(strings.Join(queue, "\n"), params)
}

// ListServices returns the available services, as [SupportedSchemas] does.
//
// Returns:
//   - []string: the sorted list of supported service schemas.
func (*ServiceRouter) ListServices() []string {
	return SupportedSchemas()
}

// Locate returns the service implementation that corresponds to the given service URL.
//
// Parameters:
//   - rawURL: the service URL to locate.
//
// Returns:
//   - types.Service: the located service implementation.
//   - error: an error if the service cannot be located or initialized.
func (r *ServiceRouter) Locate(rawURL string) (types.Service, error) {
	service, err := r.initService(rawURL)

	return service, err
}

// NewService returns a new uninitialized service instance.
//
// Parameters:
//   - serviceScheme: the service scheme to instantiate.
//
// Returns:
//   - types.Service: the new service instance.
//   - error: an error if the scheme is unknown.
func (*ServiceRouter) NewService(serviceScheme string) (types.Service, error) {
	return newService(serviceScheme)
}

// Route sends a message to a specific notification service using the
// notification URL. The send has the same budget as a send to a configured
// service. The service is closed once the send ends, so it keeps no
// connection open. Route returns after the close, which can outlast the
// budget, such as while an MQTT connection disconnects.
//
// Parameters:
//   - rawURL: the service URL to send to.
//   - message: the message to send.
//
// Returns:
//   - error: the error from locating the service, or a send failure wrapped
//     in a *types.TargetError at index 0.
func (r *ServiceRouter) Route(rawURL, message string) error {
	if r == nil {
		return ErrNoSenders
	}

	service, err := r.Locate(rawURL)
	if err != nil {
		return err
	}

	// Route reports the send's outcome before Close runs, so a close failure
	// does not change it.
	if closer, ok := service.(io.Closer); ok {
		defer func() { _ = closer.Close() }()
	}

	return r.sendToService(r.baseContext(), 0, service, message, nil)
}

// Send sends the specified message using the routers underlying services. It is
// [ServiceRouter.SendContext] without a caller context.
//
// Parameters:
//   - message: the message to send.
//   - params: the parameters to apply.
//
// Returns:
//   - []error: one error per service, in the same order as the configured URLs.
func (r *ServiceRouter) Send(message string, params *types.Params) []error {
	return r.SendContext(context.Background(), message, params)
}

// SendAsync sends the specified message using the routers underlying services.
//
// Parameters:
//   - message: the message to send.
//   - params: the parameters to apply.
//
// Returns:
//   - chan error: a channel that receives one result per service in completion
//     order, then closes. Failures are *types.TargetError values whose Index
//     identifies the configured URL. On a nil router it receives
//     [ErrNoSenders] alone.
func (r *ServiceRouter) SendAsync(message string, params *types.Params) chan error {
	if r == nil {
		errs := make(chan error, 1)
		errs <- ErrNoSenders

		close(errs)

		return errs
	}

	errs := make(chan error, len(r.services))

	var waitGroup sync.WaitGroup

	for i, service := range r.services {
		serviceParams := cloneParams(params)

		waitGroup.Go(func() { errs <- r.sendToService(r.baseContext(), i, service, message, serviceParams) })
	}

	go func() {
		waitGroup.Wait()
		close(errs)
	}()

	return errs
}

// SendContext sends the specified message using the routers underlying services.
// Each service's send is bounded by ctx and by the service's send budget. When ctx
// ends, SendContext returns at once, and each service that has not finished
// reports ctx's error.
//
// Parameters:
//   - ctx: cancels the sends and bounds how long SendContext waits.
//   - message: the message to send.
//   - params: the parameters to apply.
//
// Returns:
//   - []error: one error per service, in the same order as the configured URLs.
//     Failures are *types.TargetError values.
func (r *ServiceRouter) SendContext(ctx context.Context, message string, params *types.Params) []error {
	if r == nil {
		return []error{ErrNoSenders}
	}

	ctx = r.parentContext(ctx)
	errs := make([]error, len(r.services))

	var waitGroup sync.WaitGroup

	for i, service := range r.services {
		serviceParams := cloneParams(params)

		waitGroup.Go(func() { errs[i] = r.sendToService(ctx, i, service, message, serviceParams) })
	}

	waitGroup.Wait()

	return errs
}

// SendItems sends the specified message items using the routers underlying
// services. It is [ServiceRouter.SendItemsContext] without a caller context.
//
// Parameters:
//   - items: the message items to send.
//   - params: the parameters to apply.
//
// Returns:
//   - []error: one error per service, in the same order as the configured URLs.
func (r *ServiceRouter) SendItems(items []types.MessageItem, params types.Params) []error {
	return r.SendItemsContext(context.Background(), items, params)
}

// SendItemsContext sends the specified message items using the routers
// underlying services. Each service's send is bounded by ctx and by the service's
// send budget. When ctx ends, SendItemsContext returns at once, and each service
// that has not finished reports ctx's error.
//
// Parameters:
//   - ctx: cancels the sends and bounds how long SendItemsContext waits.
//   - items: the message items to send.
//   - params: the parameters to apply.
//
// Returns:
//   - []error: one error per service, in the same order as the configured URLs.
//     Failures are *types.TargetError values.
func (r *ServiceRouter) SendItemsContext(
	ctx context.Context,
	items []types.MessageItem,
	params types.Params,
) []error {
	if r == nil {
		return []error{ErrNoSenders}
	}

	ctx = r.parentContext(ctx)
	errs := make([]error, len(r.services))

	var waitGroup sync.WaitGroup

	for i, service := range r.services {
		serviceParams := cloneParams(&params)

		waitGroup.Go(func() { errs[i] = r.sendItemsToService(ctx, i, service, items, serviceParams) })
	}

	waitGroup.Wait()

	return errs
}

// SetLogger sets the logger that the services will use to write progress logs.
// Each service's leveled records carry its ID as the "service" attribute.
//
// Parameters:
//   - logger: the logger for service output, or nil to discard it.
func (r *ServiceRouter) SetLogger(logger types.StdLogger) {
	r.logger = logger
	for _, service := range r.services {
		service.SetLogger(serviceLogger(logger, service))
	}
}

// baseContext returns the context that per-service send contexts derive from.
// A zero-value ServiceRouter has no context, so it falls back to the background
// context.
//
// Returns:
//   - context.Context: the base context for sends.
func (r *ServiceRouter) baseContext() context.Context {
	if r.ctx == nil {
		return context.Background()
	}

	return r.ctx
}

// initService initializes a service from the given URL.
//
// Parameters:
//   - rawURL: the raw service URL.
//
// Returns:
//   - types.Service: the initialized service.
//   - error: an error if initialization fails.
func (r *ServiceRouter) initService(rawURL string) (types.Service, error) {
	scheme, serviceURL, err := r.ExtractServiceName(rawURL)
	if err != nil {
		return nil, err
	}

	service, err := newService(scheme)
	if err != nil {
		return nil, err
	}

	logger := serviceLogger(r.logger, service)

	if serviceURL.Scheme != scheme {
		// Custom URLs can carry credentials and headers, so log no part of
		// them. The record carries only the service's ID.
		logbridge.New(logger).Debug("got custom URL")

		customURLService, ok := service.(types.CustomURLService)
		if !ok {
			return nil, fmt.Errorf("%w: '%s' service", ErrCustomURLsNotSupported, scheme)
		}

		convertedURL, err := customURLService.GetServiceURLFromCustom(serviceURL)
		if err != nil {
			return nil, fmt.Errorf("%w for '%s' service: %w", ErrCustomURLConversion, scheme, err)
		}

		if convertedURL == nil {
			return nil, fmt.Errorf("%w for '%s' service: no service URL returned", ErrCustomURLConversion, scheme)
		}

		serviceURL = convertedURL

		logbridge.New(logger).Debug("converted custom URL")
	}

	err = service.Initialize(serviceURL, logger)
	if err != nil {
		return service, fmt.Errorf("%s: %w", scheme, err)
	}

	// Inject the custom HTTP client if one is set and the service supports it.
	// The service decides what a nil client means, and redacts the URLs in its
	// own request errors.
	if r.httpClient != nil {
		if setter, ok := service.(types.HTTPClientSetter); ok {
			setter.SetHTTPClient(r.httpClient)
		}
	}

	if r.dialContext != nil {
		if setter, ok := service.(types.DialContextSetter); ok {
			setter.SetDialContext(r.dialContext)
		}
	}

	return service, nil
}

// parentContext returns the context a send derives its per-service contexts from:
// ctx, or the router's base context when ctx is nil.
//
// Parameters:
//   - ctx: the caller's context, which may be nil.
//
// Returns:
//   - context.Context: the parent context for the send.
func (r *ServiceRouter) parentContext(ctx context.Context) context.Context {
	if ctx == nil {
		return r.baseContext()
	}

	return ctx
}

// newService returns a new uninitialized service instance.
func newService(serviceScheme string) (types.Service, error) {
	serviceFactory, valid := serviceMap[strings.ToLower(serviceScheme)]
	if !valid {
		return nil, fmt.Errorf("%w: %q", ErrUnknownService, serviceScheme)
	}

	return serviceFactory(), nil
}

// serviceLogger returns the logger the router gives a service. Its leveled
// records carry the service's ID as the "service" attribute, so a router with
// several services shows which one logged. Text the service prints reaches
// logger unchanged.
//
// Parameters:
//   - logger: the router's logger. Nil discards the service's output.
//   - service: the service that receives the logger.
//
// Returns:
//   - types.StdLogger: the service's logger, or nil when logger is nil.
func serviceLogger(logger types.StdLogger, service types.Service) types.StdLogger {
	return logbridge.With(logger, logging.KeyService, service.GetID())
}

// sendBudget returns how long one service may take to send.
//
// A positive Timeout is the exact fixed timeout for every service. Otherwise the
// budget is the greater of [DefaultTimeout] and the service's [types.ServiceTimeout].
//
// Parameters:
//   - service: The service being sent to.
//   - params: Send parameters passed through to ServiceTimeout.
//
// Returns:
//   - The budget for this send.
func (r *ServiceRouter) sendBudget(service types.Service, params *types.Params) time.Duration {
	if r.Timeout > 0 {
		return r.Timeout
	}

	budget := DefaultTimeout

	serviceTimeout, ok := service.(types.ServiceTimeout)
	if !ok {
		return budget
	}

	if reported := serviceTimeout.ServiceTimeout(params); reported > budget {
		return reported
	}

	return budget
}

// sendItemsToService sends message items to a single service, respecting context and timeout.
//
// Parameters:
//   - ctx: the parent context for the send.
//   - index: the position of the service among the configured URLs.
//   - service: the service to send to.
//   - items: the message items to send.
//   - params: the parameters to apply, owned by this send.
//
// Returns:
//   - error: nil on success, otherwise a *types.TargetError for the service.
func (r *ServiceRouter) sendItemsToService(
	ctx context.Context,
	index int,
	service types.Service,
	items []types.MessageItem,
	params types.Params,
) error {
	result := make(chan error, 1)
	timeout := r.sendBudget(service, &params)

	sendCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	switch sender := service.(type) {
	case types.ContextAttachmentSender:
		go func() { result <- sender.SendItemsContext(sendCtx, items, params) }()
	case types.RichSender:
		go func() { result <- sender.SendItems(items, params) }()
	case types.ContextSender:
		go func() { result <- sender.SendContext(sendCtx, types.ItemsToPlain(items), &params) }()
	default:
		go func() { result <- service.Send(types.ItemsToPlain(items), &params) }()
	}

	return awaitResult(ctx, sendCtx, result, service.GetID(), index)
}

// sendToService sends a message to a single service, respecting context and timeout.
//
// Parameters:
//   - ctx: the parent context for the send.
//   - index: the position of the service among the configured URLs.
//   - service: the service to send to.
//   - message: the message to send.
//   - params: the parameters to apply, owned by this send.
//
// Returns:
//   - error: nil on success, otherwise a *types.TargetError for the service.
func (r *ServiceRouter) sendToService(
	ctx context.Context,
	index int,
	service types.Service,
	message string,
	params types.Params,
) error {
	result := make(chan error, 1)
	timeout := r.sendBudget(service, &params)

	sendCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if sender, ok := service.(types.ContextSender); ok {
		go func() { result <- sender.SendContext(sendCtx, message, &params) }()
	} else {
		go func() { result <- service.Send(message, &params) }()
	}

	return awaitResult(ctx, sendCtx, result, service.GetID(), index)
}

// awaitResult waits for the service's result and wraps a failure in a
// *types.TargetError. When the caller's context ends before the service
// returns, it returns that context's error at once.
//
// When the service's budget runs out first, awaitResult gives the service half a
// second more to return. A failure then matches [ErrServiceTimeout] and keeps
// the service's own error if one arrived. A success that arrives in that time
// counts as sent, because the provider took the message.
//
// Parameters:
//   - ctx: the caller's context the send derives from.
//   - sendCtx: the send's context, bounded by the service's budget.
//   - result: the channel carrying the service result.
//   - serviceID: the identifier of the service for error wrapping.
//   - index: the position of the service among the configured URLs.
//
// Returns:
//   - error: nil on success, otherwise a *types.TargetError for the service.
func awaitResult(
	ctx, sendCtx context.Context,
	result <-chan error,
	serviceID string,
	index int,
) error {
	var (
		err      error
		timedOut bool
	)

	select {
	case err = <-result:
		timedOut = err != nil && budgetSpent(ctx, sendCtx)
	case <-sendCtx.Done():
		if ctxErr := ctx.Err(); ctxErr != nil {
			err = fmt.Errorf("sending to %v: %w", serviceID, ctxErr)

			break
		}

		lateCtx, cancel := context.WithTimeout(ctx, lateResultWait)
		defer cancel()

		select {
		case err = <-result:
			timedOut = true
		case <-lateCtx.Done():
			err = fmt.Errorf("%w: %v", ErrServiceTimeout, serviceID)

			if ctxErr := ctx.Err(); ctxErr != nil {
				err = fmt.Errorf("sending to %v: %w", serviceID, ctxErr)
			}
		}
	}

	if err == nil {
		return nil
	}

	if timedOut {
		err = fmt.Errorf("%w: %v: %w", ErrServiceTimeout, serviceID, err)
	}

	return &types.TargetError{URL: serviceID, Index: index, Err: err}
}

// budgetSpent reports whether the service's own budget has run out, rather than
// the caller's context.
//
// It compares the clock with the deadlines, because a service's error can arrive
// just before either context reports its end.
//
// Parameters:
//   - ctx: the caller's context the send derives from.
//   - sendCtx: the send's context, bounded by the service's budget.
//
// Returns:
//   - bool: true when the budget ended first and has passed.
func budgetSpent(ctx, sendCtx context.Context) bool {
	budget, _ := sendCtx.Deadline()
	if ctx.Err() != nil || time.Now().Before(budget) {
		return false
	}

	callerDeadline, ok := ctx.Deadline()

	return !ok || budget.Before(callerDeadline)
}

// cloneParams returns a copy of params that a single service send can own.
//
// Parameters:
//   - params: the caller's params, which may be nil.
//
// Returns:
//   - types.Params: an independent copy, empty when params is nil.
func cloneParams(params *types.Params) types.Params {
	if params == nil || *params == nil {
		return types.Params{}
	}

	return maps.Clone(*params)
}
