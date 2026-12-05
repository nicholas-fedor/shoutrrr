// Package standard provides standard implementations for core Shoutrrr service functionality.
//
// The standard package offers reusable components that notification services can embed
// to implement common functionality required by the Shoutrrr framework. Rather than
// implementing logging and templating from scratch, services can embed the Standard
// type to get these capabilities out of the box.
//
// # Overview
//
// The package provides three main components:
//
//   - Standard: A composable type that embeds Logger and Templater
//   - Logger: Standard logging implementation for services
//   - Templater: Template management using Go's text/template package
//
// In addition, EnumlessConfig gives a service config without enum fields its
// Enums method.
//
// # Usage
//
// Services typically embed standard.Standard in their Service struct:
//
//	type Service struct {
//	    standard.Standard
//	    // service-specific fields
//	}
//
// This gives the Service access to all logging and templating methods through
// composition. *Standard has the SetLogger and template methods that
// types.Service requires. It also implements types.ServiceTimeout and reports
// types.DefaultSendTimeout. Override that method when a service's own limit is
// longer.
//
// # Key Types
//
// ## Standard
//
// The Standard type embeds both Logger and Templater, providing a convenient way
// to include all standard functionality in a single embed:
//
//	var service Service
//	service.SetLogger(logger)
//	service.Debug(ctx, "service initialized")
//
// ## Logger
//
// Logger provides methods for outputting non-fatal log information. Debug,
// Info, and Warn log leveled records with a constant message and key/value
// attributes. LogAttrs logs one with slog.Attr values, which allocate nothing
// when the record is dropped. A types.SlogLogger receives the records in its
// slog logger, and any other types.StdLogger receives each one as a line of
// text:
//
//	logger := &standard.Logger{}
//	logger.SetLogger(myLogger)
//	logger.Warn(ctx, "response has no timestamp")
//	logger.LogAttrs(ctx, slog.LevelDebug, "request sent", slog.Int("status", 200))
//
// When SetLogger is called with nil, the logger discards everything.
//
// ## Templater
//
// Templater provides template management using Go's text/template package. Services
// can use it to store and retrieve templates by ID. It is safe to use from
// several goroutines, so templates can be set while sends read them:
//
//	templater := &standard.Templater{}
//	templater.SetTemplateString("welcome", "Hello, {{.Name}}!")
//
//	tpl, found := templater.GetTemplate("welcome")
//	if found {
//	    // Use tpl.Execute() to render the template
//	}
//
// Templates can be loaded from strings or files:
//
//	err := templater.SetTemplateString("my-template", "Template content")
//	err := templater.SetTemplateFile("my-template", "/path/to/template.txt")
//
// # Configuration
//
// EnumlessConfig provides a minimal implementation of types.ServiceConfig for
// services that don't use enumerated configuration fields:
//
//	type Config struct {
//	    standard.EnumlessConfig
//	    // service-specific config fields
//	}
//
// # Examples
//
// ## Basic Service Setup
//
//	func (s *Service) Initialize(serviceURL *url.URL, logger types.StdLogger) error {
//	    s.SetLogger(logger)
//	    // service-specific initialization
//	    return nil
//	}
//
// ## Using Templates
//
//	func (s *Service) Send(message string, params *types.Params) error {
//	    tpl, found := s.GetTemplate("message")
//	    if !found {
//	        return s.sendToProvider(message)
//	    }
//
//	    var buf bytes.Buffer
//	    if err := tpl.Execute(&buf, params); err != nil {
//	        return fmt.Errorf("executing template: %w", err)
//	    }
//
//	    return s.sendToProvider(buf.String())
//	}
//
// # Integration with Services
//
// The standard package is designed to be embedded by notification service implementations.
// All built-in Shoutrrr services use this pattern:
//
//   - Chat services: Discord, Slack, Mattermost, Telegram, Teams, etc.
//   - Push services: Gotify, ntfy, Pushover, Pushbullet, etc.
//   - Email services: SMTP
//   - Incident services: PagerDuty, OpsGenie
//   - Specialized services: Generic, Logger, Notifiarr
//
// By embedding standard.Standard, services automatically get:
//
//   - Leveled logging via Debug, Info, Warn, and LogAttrs
//   - Template management via GetTemplate, SetTemplateString, and SetTemplateFile
//   - The default send budget via ServiceTimeout
//
// This approach promotes code reuse and consistency across different notification
// service implementations while allowing each service to focus on its specific
// provider integration.
package standard
