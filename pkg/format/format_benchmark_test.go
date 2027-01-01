package format_test

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/chat/discord"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/push/gotify"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/push/ntfy"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// benchBody is a named message for the conversion benchmarks.
type benchBody struct {
	// name names the case.
	name string
	// body is the message.
	body string
}

// benchConfigURL is an ntfy URL that sets keys of each kind the formatter
// supports.
//
// The kinds are strings, an enum, booleans, and string slices. ntfy has the
// most keyed fields of any service, so its config is the costliest to reflect
// over.
const benchConfigURL = "ntfy://user:pass@ntfy.example.com/alerts?title=Backup&priority=high" +
	"&tags=warning,skull&markdown=yes&cache=no&click=https://example.com" +
	"&actions=view,Open,https://example.com;http,Ping,https://example.com/ping"

// htmlBodies lists the HTML messages the HTML benchmarks convert. The cases
// are a message without tags, a short notification, and a longer body of the
// kind a feed summary holds, with a heading, paragraphs, a list, a table, and
// code.
var htmlBodies = []benchBody{
	{name: "text", body: "Updated nginx to 1.27 &amp; restarted it."},
	{name: "notification", body: `<p>Updated <b>nginx</b> to <a href="https://example.com/r/1.27">1.27</a>.</p>`},
	{
		name: "report",
		body: strings.Repeat(
			`<h2>Backup &amp; restore</h2>`+
				`<p>The nightly run <b>finished</b> with <a href="https://example.com/runs/42">2 warnings</a>.</p>`+
				`<ul><li>db-primary: 14 GB</li><li>db-replica: skipped</li></ul>`+
				`<table><tr><th>Host</th><th>Time</th></tr><tr><td>db-primary</td><td>12 m</td></tr></table>`+
				"<pre><code>restic snapshots\n  --latest 1\n</code></pre>",
			8,
		),
	},
}

// markdownBodies lists the Markdown messages the Markdown benchmarks convert. The
// cases are a message without formatting, a short notification, and a longer
// body with headings, paragraphs, a list, and code.
var markdownBodies = []benchBody{
	{name: "text", body: "Updated nginx to 1.27 and restarted it."},
	{name: "notification", body: "Updated **nginx** to [1.27](https://example.com/r/1.27)."},
	{
		name: "report",
		body: strings.Repeat(
			"## Backup & restore\n\n"+
				"The nightly run **finished** with [2 warnings](https://example.com/runs/42).\n\n"+
				"- db-primary: 14 GB\n- db-replica: skipped\n\n"+
				"```\nrestic snapshots\n  --latest 1\n```\n\n",
			8,
		),
	},
}

// BenchmarkNewPropKeyResolver measures building a resolver for a config type
// whose key tables are already read, as every resolver after the first is.
// Every service URL that is read or written builds one.
func BenchmarkNewPropKeyResolver(b *testing.B) {
	b.ReportAllocs()

	for b.Loop() {
		_ = format.NewPropKeyResolver(&ntfy.Config{})
	}
}

// BenchmarkInitialize measures initializing a service from its URL, which
// builds a resolver for its config and reads the URL with it.
func BenchmarkInitialize(b *testing.B) {
	serviceURL, err := url.Parse(benchConfigURL)
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()

	for b.Loop() {
		if err := (&ntfy.Service{}).Initialize(serviceURL, nil); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkSetDefaultProps measures setting every keyed field of a config to
// its default, as reading a service URL does. ntfy has as many keyed fields as any
// service, deprecated keys among them.
func BenchmarkSetDefaultProps(b *testing.B) {
	resolver := format.NewPropKeyResolver(&ntfy.Config{})
	config := &ntfy.Config{}

	b.ReportAllocs()

	for b.Loop() {
		if err := resolver.SetDefaultProps(config); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkPropKeyResolverSet measures setting a config key from its string,
// for each kind of field.
func BenchmarkPropKeyResolverSet(b *testing.B) {
	// values lists a key of each field kind, with a value to set.
	values := []struct{ kind, key, value string }{
		{kind: "string", key: "title", value: "Backup"},
		{kind: "enum", key: "priority", value: "high"},
		{kind: "bool", key: "markdown", value: "yes"},
		{kind: "slice", key: "tags", value: "warning,skull,fire"},
	}

	for _, kv := range values {
		b.Run(kv.kind, func(b *testing.B) {
			resolver := format.NewPropKeyResolver(&ntfy.Config{})

			b.ReportAllocs()

			for b.Loop() {
				if err := resolver.Set(kv.key, kv.value); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkApplyParams measures applying send params to a send's config, as
// every send that has params does. The known case also carries params that
// are not config keys, as a webhook's payload fields are. Each case runs with
// a resolver from NewPropKeyResolver and with the zero value that a service
// built without Initialize holds.
func BenchmarkApplyParams(b *testing.B) {
	resolvers := []struct {
		resolver *format.PropKeyResolver
		name     string
	}{
		{resolver: new(format.NewPropKeyResolver(&ntfy.Config{})), name: "initialized"},
		{resolver: &format.PropKeyResolver{}, name: "without Initialize"},
	}

	// cases lists the apply functions with the params each applies.
	cases := []struct {
		apply  func(*format.PropKeyResolver, *ntfy.Config, *types.Params) error
		params types.Params
		name   string
	}{
		{
			name:   "params",
			params: types.Params{"title": "Backup", "Priority": "high"},
			apply: func(resolver *format.PropKeyResolver, config *ntfy.Config, params *types.Params) error {
				return format.ApplyParams(resolver, config, params)
			},
		},
		{
			name:   "known params",
			params: types.Params{"title": "Backup", "Priority": "high", "source": "backup", "host": "db1"},
			apply:  format.ApplyKnownParams[ntfy.Config],
		},
	}

	for _, rc := range resolvers {
		for _, tc := range cases {
			b.Run(rc.name+"/"+tc.name, func(b *testing.B) {
				b.ReportAllocs()

				for b.Loop() {
					config := ntfy.Config{}
					if err := tc.apply(rc.resolver, &config, &tc.params); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

// BenchmarkDeprecatedParams measures reporting the deprecated keys among send
// params, as services with deprecated keys do on each send. The usual send
// holds none.
func BenchmarkDeprecatedParams(b *testing.B) {
	config := &ntfy.Config{}
	resolver := format.NewPropKeyResolver(config)

	// cases lists params without and with a deprecated key.
	cases := []struct {
		params types.Params
		name   string
	}{
		{name: "none", params: types.Params{"title": "Backup", "level": "warning"}},
		{name: "deprecated", params: types.Params{"title": "Backup", "DisableTLSVerification": "yes"}},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				_ = resolver.DeprecatedParams(config, &tc.params)
			}
		})
	}
}

// BenchmarkDeprecatedFieldSync measures copying the deprecated fields of a
// config into their replacements, through SyncDeprecatedFields and through
// ApplyDeprecatedFields as Bark, Gotify, MQTT, and ntfy do on each send. Each
// run starts from a fresh copy of the config, as a send does, so a set
// deprecated field is copied into its replacement every time. The usual config
// sets no deprecated field.
func BenchmarkDeprecatedFieldSync(b *testing.B) {
	// cases lists ntfy configs without and with a deprecated field set, with
	// the replacement each sync should leave.
	cases := []struct {
		name       string
		config     ntfy.Config
		used       int
		skipVerify bool
	}{
		{name: "unset", config: ntfy.Config{Topic: "alerts"}, used: 0, skipVerify: false},
		{
			name: "set",
			//nolint:staticcheck // The benchmark sets the deprecated field on purpose.
			config:     ntfy.Config{Topic: "alerts", DisableTLSVerification: true},
			used:       1,
			skipVerify: true,
		},
	}

	// syncs lists the two ways a config's deprecated fields are synced.
	syncs := []struct {
		sync func(config *ntfy.Config) ([]format.Deprecation, error)
		name string
	}{
		{name: "sync", sync: func(config *ntfy.Config) ([]format.Deprecation, error) { return format.SyncDeprecatedFields(config) }},
		{name: "apply", sync: format.ApplyDeprecatedFields[ntfy.Config]},
	}

	for _, sync := range syncs {
		for i := range cases {
			tc := &cases[i]

			b.Run(sync.name+"/"+tc.name, func(b *testing.B) {
				config := new(tc.config)

				used, err := sync.sync(config)
				if err != nil {
					b.Fatal(err)
				}

				if len(used) != tc.used {
					b.Fatalf("%d deprecated fields reported, want %d", len(used), tc.used)
				}

				if config.SkipTLSVerify != tc.skipVerify {
					b.Fatalf("SkipTLSVerify is %t after the sync, want %t", config.SkipTLSVerify, tc.skipVerify)
				}

				b.ReportAllocs()

				for b.Loop() {
					*config = tc.config
					_, _ = sync.sync(config)
				}
			})
		}
	}
}

// BenchmarkKeepsDefault measures checking whether a send keeps a property's
// default, as services do on each send to map the message level.
//
// Discord's color and ntfy's priority have default tags that differ in text
// from the printed value, so the check compares against the parsed default.
// Gotify's priority default matches its printed value. Each config is checked
// with a resolver from NewPropKeyResolver and with the zero value that a
// service built without Initialize holds.
func BenchmarkKeepsDefault(b *testing.B) {
	// configs lists the service configs and the key each send checks.
	configs := []struct {
		config types.ServiceConfig
		name   string
		key    string
	}{
		{config: &discord.Config{}, name: "discord color", key: "color"},
		{config: &ntfy.Config{}, name: "ntfy priority", key: "priority"},
		{config: &gotify.Config{}, name: "gotify priority", key: "priority"},
	}

	// params are send params that set the level and a title, as a router send
	// with a level does.
	params := types.Params{types.LevelKey: "warn", types.TitleKey: "Backup"}

	for _, tc := range configs {
		made := format.NewPropKeyResolver(tc.config)
		if err := made.SetDefaultProps(tc.config); err != nil {
			b.Fatal(err)
		}

		resolvers := []struct {
			resolver *format.PropKeyResolver
			name     string
		}{
			{resolver: &made, name: "initialized"},
			{resolver: &format.PropKeyResolver{}, name: "without Initialize"},
		}

		for _, rc := range resolvers {
			b.Run(tc.name+"/"+rc.name, func(b *testing.B) {
				if !rc.resolver.KeepsDefault(tc.config, &params, tc.key) {
					b.Fatalf("%s: the default config does not keep its default", tc.name)
				}

				b.ReportAllocs()

				for b.Loop() {
					_ = rc.resolver.KeepsDefault(tc.config, &params, tc.key)
				}
			})
		}
	}
}

// BenchmarkBuildQuery measures writing a config's keys as a URL query, leaving
// out the defaults.
func BenchmarkBuildQuery(b *testing.B) {
	config := benchConfig(b)
	resolver := format.NewPropKeyResolver(config)

	b.ReportAllocs()

	for b.Loop() {
		_ = format.BuildQuery(&resolver)
	}
}

// BenchmarkConfigURLRoundTrip measures reading a config from its URL and
// writing it back, as a service does when it is located and saved.
func BenchmarkConfigURLRoundTrip(b *testing.B) {
	serviceURL, err := url.Parse(benchConfigURL)
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()

	for b.Loop() {
		config := &ntfy.Config{}
		if err := config.SetURL(serviceURL); err != nil {
			b.Fatal(err)
		}

		_ = config.GetURL()
	}
}

// benchConfig returns the config [benchConfigURL] sets.
//
// Parameters:
//   - b: the benchmark.
//
// Returns:
//   - *ntfy.Config: the config read from the URL.
func benchConfig(b *testing.B) *ntfy.Config {
	b.Helper()

	serviceURL, err := url.Parse(benchConfigURL)
	if err != nil {
		b.Fatal(err)
	}

	config := &ntfy.Config{}
	if err := config.SetURL(serviceURL); err != nil {
		b.Fatal(err)
	}

	return config
}

// BenchmarkCheckEnumValue measures checking an enum field of a config, as
// each send of a service with one does.
//
// A defined value must not allocate.
func BenchmarkCheckEnumValue(b *testing.B) {
	// modes is an enum with three names, as Signal's text modes have.
	modes := format.CreateEnumFormatter([]string{"None", "Normal", "Styled"})

	// values lists the first and last values of the enum, and one past its last.
	values := []struct {
		name  string
		value int
	}{
		{name: "first", value: 0},
		{name: "last", value: 2},
		{name: "undefined", value: 3},
	}

	for _, value := range values {
		b.Run(value.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				_ = format.CheckEnumValue(modes, value.value)
			}
		})
	}
}

// BenchmarkHTMLToText measures converting HTML to plain text.
//
// A service that sends HTML converts each message once, for the plain text
// that goes with it. The cases are the messages in htmlBodies.
func BenchmarkHTMLToText(b *testing.B) {
	for _, body := range htmlBodies {
		b.Run(body.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(body.body)))

			for b.Loop() {
				_, _ = format.ConvertFormat(body.body, "html", "text")
			}
		})
	}
}

// BenchmarkHTMLToMarkdown measures converting HTML to Markdown.
//
// A program that relays HTML to a service that takes Markdown converts each
// message once. The cases are the messages in htmlBodies, which
// [BenchmarkHTMLToText] converts too.
func BenchmarkHTMLToMarkdown(b *testing.B) {
	for _, body := range htmlBodies {
		b.Run(body.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(body.body)))

			for b.Loop() {
				_, _ = format.ConvertFormat(body.body, "html", "markdown")
			}
		})
	}
}

// BenchmarkMarkdownToHTML measures rendering Markdown to HTML.
//
// A service that sends Markdown renders each message once, for the HTML that
// goes with it. The cases are the messages in markdownBodies, and 64 KB of
// unclosed links, which takes time that grows with the square of its length in
// parsers that rescan them.
func BenchmarkMarkdownToHTML(b *testing.B) {
	bodies := slices.Concat(markdownBodies, []benchBody{{name: "unclosed links", body: strings.Repeat("[a](", 16<<10)}})

	for _, body := range bodies {
		b.Run(body.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(body.body)))

			for b.Loop() {
				_, _ = format.ConvertFormat(body.body, "markdown", "html")
			}
		})
	}
}

// BenchmarkMarkdownToText measures converting Markdown to plain text.
//
// A service that takes Markdown but sends text converts each message once. The
// cases are the messages in markdownBodies, which [BenchmarkMarkdownToHTML]
// renders too. The difference between the two is the cost of taking the text.
func BenchmarkMarkdownToText(b *testing.B) {
	for _, body := range markdownBodies {
		b.Run(body.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(body.body)))

			for b.Loop() {
				_, _ = format.ConvertFormat(body.body, "markdown", "text")
			}
		})
	}
}

// BenchmarkTextToMarkdown measures converting plain text to Markdown.
//
// A program that relays text to a service that takes Markdown converts each
// message once. The first case has no syntax to escape. The notification has a
// few such characters. The report has many.
func BenchmarkTextToMarkdown(b *testing.B) {
	bodies := []benchBody{
		{name: "plain", body: "The backup finished and every volume was copied to the remote store."},
		{name: "notification", body: "Updated my_container:\n- nginx [1.29] -> [1.30]\n- https://example.com/?a=1&b=2"},
		{name: "report", body: strings.Repeat("## Host *a*\n\n1. `web` updated\n    details: x < y\n", 40)},
	}

	for _, body := range bodies {
		b.Run(body.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(body.body)))

			for b.Loop() {
				_, _ = format.ConvertFormat(body.body, "text", "markdown")
			}
		})
	}
}
