# Shoutrrr Playground

A browser-based interactive tool for configuring, generating, and testing Shoutrrr notification URLs.

## Architecture

```bash
tools/playground/         # Go source of the WASM module
├── doc.go                # Package documentation
├── types.go              # JSON-serializable type definitions
├── schema.go             # Service listing and config schema generation
├── parser.go             # URL parsing and validation
├── generator.go          # URL generation from config values
├── helpers.go            # Utility functions
├── main.go               # WASM entry point, JS function registration (WASM-only)
├── fetch.go              # Send implementation using Shoutrrr (WASM-only)
├── helpers_test.go       # Helper function tests
├── schema_test.go        # Schema generation tests
├── parser_test.go        # URL parsing tests
├── generator_test.go     # URL generation tests
├── main_test.go          # JS binding tests
├── fetch_test.go         # Send function tests
└── wasm_integration_test.go # Integration-style tests (the only ones that also run natively)

docs/                                    # Page and frontend, in the Hugo site
├── content/playground/index.md         # Page that calls the playground shortcode
├── layouts/_shortcodes/playground.html # Markup and asset loading
└── static/playground/assets/
    ├── shoutrrr-playground.js          # Frontend: WASM loader, UI logic
    ├── shoutrrr-playground.css         # Styling
    ├── shoutrrr.wasm.gz                # Compressed WASM module (build output)
    └── wasm_exec.js                    # Go WASM runtime (build output)
```

## How It Works

1. **WASM Module**: The Go code compiles to WASM and exposes functions to JavaScript via `syscall/js`:
   - `shoutrrrGetServices()` — lists all registered service schemes
   - `shoutrrrGetConfigSchema(service)` — returns field metadata for a service
   - `shoutrrrParseURL(url)` — parses a Shoutrrr URL into config values
   - `shoutrrrGenerateURL(service, config)` — builds a Shoutrrr URL from config
   - `shoutrrrValidateURL(url)` — validates a Shoutrrr URL
   - `shoutrrrSend(url, message)` — sends a notification (returns Promise)

2. **Automatic Parity**: The WASM module calls the same public API as the Shoutrrr CLI:
   - `router.ListServices()` — reads directly from `serviceMap`
   - `router.NewService()` — creates service instances
   - `format.GetServiceConfig()` — extracts service config
   - `format.GetConfigFormat()` — introspects struct tags via reflection

   New services, changed fields, and updated defaults propagate automatically on rebuild.

3. **Send Functionality**: Uses Shoutrrr's `Send()` function directly in the browser via WASM. When Shoutrrr's `Send()` makes HTTP requests, the browser includes a `User-Agent` header that triggers CORS preflight failures when target servers don't list `User-Agent` in their `Access-Control-Allow-Headers` response.

   **Fetch Patching Approach**: The frontend uses a scoped `wasmFetch` wrapper that strips `User-Agent` variants from request headers. During WASM bootstrap, `window.fetch` is temporarily overridden with `wasmFetch` and restored after `go.run()` completes, so only WASM-initiated requests are affected and normal page fetches remain untouched.

   **Risks of Global `window.fetch` Override**: Globally patching `window.fetch` (rather than scoping it) can break third-party scripts, browser extensions, analytics libraries, and other code that depends on the standard fetch behavior. It may also cause conflicts when multiple scripts attempt to override fetch.

   **Mitigation Strategies**:
   - **Scoped fetch wrapper** (current approach): Temporarily override `window.fetch` only during WASM execution, restoring it immediately after.
   - **XMLHttpRequest fallback**: Use `XMLHttpRequest` for WASM HTTP calls, which provides finer-grained header control without overriding fetch.
   - **Server-side proxy**: Route notifications through a same-origin proxy endpoint to avoid CORS entirely.
   - **Target CORS configuration**: Configure the notification service's server to include `User-Agent` in `Access-Control-Allow-Headers`.

   **Testing and Rollback**: If the fetch override causes issues, the patch is isolated in `shoutrrr-playground.js` (`wasmFetch` function and `loadWasm` function). To disable, remove the `window.fetch = wasmFetch` line and the `wasmFetch` function; the WASM module will use the browser's default fetch (note: send functionality may fail for services with strict CORS policies).

## Build

```bash
task wasm
```

This runs `scripts/build-playground-wasm.sh`, which the docs workflow runs too. The script does three things:

1. It compiles the Go source to WASM.
2. It compresses the module with gzip into `shoutrrr.wasm.gz`.
3. It copies `wasm_exec.js` from the Go toolchain.

The module is published compressed because Cloudflare Pages serves no file over 25 MiB, and the uncompressed module comes close to that.
`shoutrrr-playground.js` decompresses the module with the browser's `DecompressionStream` as it downloads, then compiles it.

### Build Flags

| Flag                 | Purpose                                                                     |
|----------------------|-----------------------------------------------------------------------------|
| `-trimpath`          | Removes file system paths from the binary for security and reproducibility |
| `-buildvcs=false`    | Leaves out version control information, so unchanged code builds the same   |
| `-ldflags="-s"`      | Strips the symbol table                                                     |
| `-ldflags="-w"`      | Strips DWARF debug info                                                     |
| `gzip -9 --no-name`  | Compresses the module without its file name and time, for the same reason   |

## Test

```bash
PATH="$(go env GOROOT)/lib/wasm:$PATH" GOOS=js GOARCH=wasm go test ./tools/playground/
```

The tests use Testify and run in [Node.js](https://nodejs.org/).
The command adds Go's Node.js runner, a Bash script, to `PATH`.
Windows cannot start that script, so use WSL there.
Without `GOOS=js GOARCH=wasm`, `go test ./tools/playground/` runs only `wasm_integration_test.go`.

## Lint

```bash
GOOS=js GOARCH=wasm golangci-lint run --config build/golangci-lint/golangci.yaml ./tools/playground/
```

Without `GOOS=js GOARCH=wasm`, the linter skips the files that build only for WASM.

## Hugo Integration

The playground is a page of the Hugo docs site:

- `docs/content/playground/index.md` uses the theme's `wide` layout and calls the `playground` shortcode.
- `docs/layouts/_shortcodes/playground.html` holds the markup and loads the stylesheet and the script.
  It passes the URLs of the compressed WASM module and of `wasm_exec.js` to the script in `window.ShoutrrrPlaygroundConfig`, so the page works from a version's subpath such as `/dev/`.
- The script loads `wasm_exec.js` itself, after the page's `load` event.
  The Go runtime defines a global `process`, which breaks the site's search when it loads earlier.
- The `Playground` entry of the main menu in `docs/hugo.yaml` links to the page.

## Adding Service Support

The playground supports all Shoutrrr services automatically. Special handling exists for services with unexported `*url.URL` fields (e.g., generic):

- A synthetic "WebhookURL" field is added to the config schema
- The `SetURL()` method is called via reflection to initialize the config
- The webhook URL is extracted via the `WebhookURL()` method when parsing

No service-specific code changes are needed — the playground uses Shoutrrr's public API.
