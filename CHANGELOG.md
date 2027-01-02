<!-- markdownlint-disable MD024 -->
# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Fixed

- Build URLs for Generic, Gotify, and other services by @nicholas-fedor in [#2745](https://github.com/nicholas-fedor/shoutrrr/pull/2745)
- Report a generated URL that the service rejects by @nicholas-fedor in [#2742](https://github.com/nicholas-fedor/shoutrrr/pull/2742)
- Keep implicit TLS in generated xmpps URLs by @nicholas-fedor in [#2740](https://github.com/nicholas-fedor/shoutrrr/pull/2740)
- Return a usable pushover url by @nicholas-fedor in [#2736](https://github.com/nicholas-fedor/shoutrrr/pull/2736)
- Reset settings when a config reads a new URL by @nicholas-fedor in [#2734](https://github.com/nicholas-fedor/shoutrrr/pull/2734)
- Check the webhook host and URL keys by @nicholas-fedor in [#2724](https://github.com/nicholas-fedor/shoutrrr/pull/2724)
- Accept the timestamp param in every service by @nicholas-fedor in [#2722](https://github.com/nicholas-fedor/shoutrrr/pull/2722)
- Fail at once when a reconnect is refused by @nicholas-fedor in [#2719](https://github.com/nicholas-fedor/shoutrrr/pull/2719)
- Remove every sensitive config value from provider errors by @nicholas-fedor in [#2711](https://github.com/nicholas-fedor/shoutrrr/pull/2711)
- Keep the read error when an error reply breaks off by @nicholas-fedor in [#2707](https://github.com/nicholas-fedor/shoutrrr/pull/2707)
- Keep the token provider's reply out of send errors by @nicholas-fedor in [#2689](https://github.com/nicholas-fedor/shoutrrr/pull/2689)
- Keep text from a server's JSON out of decoding errors by @nicholas-fedor in [#2687](https://github.com/nicholas-fedor/shoutrrr/pull/2687)
- Fail Lark and WeCom sends whose reply has no result code by @nicholas-fedor in [#2685](https://github.com/nicholas-fedor/shoutrrr/pull/2685)
- Limit the size of packets from the broker by @nicholas-fedor in [#2683](https://github.com/nicholas-fedor/shoutrrr/pull/2683)
- Stop a server that never stops sending by @nicholas-fedor in [#2681](https://github.com/nicholas-fedor/shoutrrr/pull/2681)
- Limit how much a mail server can send by @nicholas-fedor in [#2679](https://github.com/nicholas-fedor/shoutrrr/pull/2679)
- Stop warning about the connection after a failed login by @nicholas-fedor in [#2677](https://github.com/nicholas-fedor/shoutrrr/pull/2677)
- Name the HTTP status in every refused send's error by @nicholas-fedor in [#2675](https://github.com/nicholas-fedor/shoutrrr/pull/2675)
- Keep the service's error when a send times out by @nicholas-fedor in [#2673](https://github.com/nicholas-fedor/shoutrrr/pull/2673)
- Report every refused login and keep passwords out of errors by @nicholas-fedor in [#2662](https://github.com/nicholas-fedor/shoutrrr/pull/2662)

### Performance

- Reuse the text formatter for log records of a plain logger by @nicholas-fedor in [#2694](https://github.com/nicholas-fedor/shoutrrr/pull/2694)

### Changed

- Remove the unused WebhookURL from WebhookConfig by @nicholas-fedor in [#2751](https://github.com/nicholas-fedor/shoutrrr/pull/2751)
- Write the error of a refused request in one place by @nicholas-fedor in [#2700](https://github.com/nicholas-fedor/shoutrrr/pull/2700)
- Share the check for success replies a service does not need by @nicholas-fedor in [#2692](https://github.com/nicholas-fedor/shoutrrr/pull/2692)

### Documentation

- Keep every part of a parsed generic URL by @nicholas-fedor in [#2749](https://github.com/nicholas-fedor/shoutrrr/pull/2749)
- Correct the test and lint instructions by @nicholas-fedor in [#2730](https://github.com/nicholas-fedor/shoutrrr/pull/2730)
- Name the provider hosts and where the key goes by @nicholas-fedor in [#2728](https://github.com/nicholas-fedor/shoutrrr/pull/2728)
- Update hextra to v0.13.1 and remove the edit link workaround by @nicholas-fedor in [#2670](https://github.com/nicholas-fedor/shoutrrr/pull/2670)

### Tests

- Send every enum value in the contract checks by @nicholas-fedor in [#2755](https://github.com/nicholas-fedor/shoutrrr/pull/2755)

### Continuous Integration

- Switch to install-cosign-action by @nicholas-fedor in [#2752](https://github.com/nicholas-fedor/shoutrrr/pull/2752)

### Chores

- Update peter-evans/create-pull-request action to v8.1.7 by @renovate[bot] in [#2756](https://github.com/nicholas-fedor/shoutrrr/pull/2756)
- Restore the upstream copyright notice in the license by @nicholas-fedor in [#2747](https://github.com/nicholas-fedor/shoutrrr/pull/2747)
- Update axllent/mailpit docker tag to v1.35.2 by @renovate[bot] in [#2743](https://github.com/nicholas-fedor/shoutrrr/pull/2743)
- Update peter-evans/create-pull-request action to v8.1.6 by @renovate[bot] in [#2737](https://github.com/nicholas-fedor/shoutrrr/pull/2737)
- Cover the playground's WASM-only files by @nicholas-fedor in [#2732](https://github.com/nicholas-fedor/shoutrrr/pull/2732)
- Update dependency hugo to v0.174.0 by @renovate[bot] in [#2725](https://github.com/nicholas-fedor/shoutrrr/pull/2725)
- Update ghcr.io/fluxerapp/fluxer docker tag to v2026.1231.64307 by @renovate[bot] in [#2717](https://github.com/nicholas-fedor/shoutrrr/pull/2717)
- Update module github.com/nicholas-fedor/mqtt-client/websocket to v0.2.0 by @renovate[bot] in [#2715](https://github.com/nicholas-fedor/shoutrrr/pull/2715)
- Update module github.com/nicholas-fedor/mqtt-client to v0.3.0 by @renovate[bot] in [#2710](https://github.com/nicholas-fedor/shoutrrr/pull/2710)
- Update ghcr.io/fluxerapp/fluxer docker tag to v2026.1231.44828 by @renovate[bot] in [#2709](https://github.com/nicholas-fedor/shoutrrr/pull/2709)
- Update ghcr.io/fluxerapp/fluxer docker tag to v2026.1231.11956 by @renovate[bot] in [#2704](https://github.com/nicholas-fedor/shoutrrr/pull/2704)
- Update ghcr.io/fluxerapp/fluxer docker tag to v2026.1230.225516 by @renovate[bot] in [#2702](https://github.com/nicholas-fedor/shoutrrr/pull/2702)
- Update ghcr.io/fluxerapp/fluxer docker tag to v2026.1230.214613 by @renovate[bot] in [#2699](https://github.com/nicholas-fedor/shoutrrr/pull/2699)
- Update module mellium.im/xmpp to v0.24.0 by @renovate[bot] in [#2698](https://github.com/nicholas-fedor/shoutrrr/pull/2698)
- Update ghcr.io/fluxerapp/fluxer docker tag to v2026.1230.200029 by @renovate[bot] in [#2697](https://github.com/nicholas-fedor/shoutrrr/pull/2697)
- Update binwiederhier/ntfy:latest docker digest to 08ef0c0 by @renovate[bot] in [#2690](https://github.com/nicholas-fedor/shoutrrr/pull/2690)
- Update ghcr.io/fluxerapp/fluxer docker tag to v2026.1229.162338 by @renovate[bot] in [#2668](https://github.com/nicholas-fedor/shoutrrr/pull/2668)
- Update peter-evans/create-pull-request action to v8.1.5 by @renovate[bot] in [#2669](https://github.com/nicholas-fedor/shoutrrr/pull/2669)
- Update ghcr.io/fluxerapp/fluxer docker tag to v2026.1229.53243 by @renovate[bot] in [#2666](https://github.com/nicholas-fedor/shoutrrr/pull/2666)
- Update ghcr.io/home-assistant/home-assistant:stable docker digest to c3df304 by @renovate[bot] in [#2660](https://github.com/nicholas-fedor/shoutrrr/pull/2660)
- Update binwiederhier/ntfy:latest docker digest to d8d5029 by @renovate[bot] in [#2659](https://github.com/nicholas-fedor/shoutrrr/pull/2659)

## [0.29.0] - 2026-12-28

### Added

- Support MQTT 3.1.1 brokers and WebSocket by @nicholas-fedor in [#2651](https://github.com/nicholas-fedor/shoutrrr/pull/2651)

### Fixed

- Keep the login out of errors by @nicholas-fedor in [#2643](https://github.com/nicholas-fedor/shoutrrr/pull/2643)
- Keep credentials in provider replies out of errors by @nicholas-fedor in [#2639](https://github.com/nicholas-fedor/shoutrrr/pull/2639)
- Leave the provider's reply out of OAuth2 token errors by @nicholas-fedor in [#2637](https://github.com/nicholas-fedor/shoutrrr/pull/2637)
- Redact server text quoted from malformed replies by @nicholas-fedor in [#2635](https://github.com/nicholas-fedor/shoutrrr/pull/2635)
- Fail a Healthchecks send when the reply does not confirm the ping by @nicholas-fedor in [#2633](https://github.com/nicholas-fedor/shoutrrr/pull/2633)
- Count a send as delivered when its success reply is oversized by @nicholas-fedor in [#2631](https://github.com/nicholas-fedor/shoutrrr/pull/2631)

### Documentation

- Build the edit link without Hugo's internal metadata by @nicholas-fedor in [#2629](https://github.com/nicholas-fedor/shoutrrr/pull/2629)

### Chores

- Update nicholas-fedor/actionlint-action action to v1.0.21 by @renovate[bot] in [#2657](https://github.com/nicholas-fedor/shoutrrr/pull/2657)
- Update dependency hugo to v0.173.2 by @renovate[bot] in [#2655](https://github.com/nicholas-fedor/shoutrrr/pull/2655)
- Update nicholas-fedor/govulncheck-action action to v1.1.4 by @renovate[bot] in [#2653](https://github.com/nicholas-fedor/shoutrrr/pull/2653)
- Update emqx/emqx:latest docker digest to 3822631 by @renovate[bot] in [#2649](https://github.com/nicholas-fedor/shoutrrr/pull/2649)
- Update dependency hugo to v0.173.1 by @renovate[bot] in [#2647](https://github.com/nicholas-fedor/shoutrrr/pull/2647)
- Update ghcr.io/fluxerapp/fluxer docker tag to v2026.1223.200053 by @renovate[bot] in [#2644](https://github.com/nicholas-fedor/shoutrrr/pull/2644)
- Update codecov/codecov-action action to v7.2.0 by @renovate[bot] in [#2640](https://github.com/nicholas-fedor/shoutrrr/pull/2640)
- Update dependency hugo to v0.173.0 by @renovate[bot] in [#2623](https://github.com/nicholas-fedor/shoutrrr/pull/2623)
- Update ghcr.io/processone/ejabberd docker tag to v26.12 by @renovate[bot] in [#2626](https://github.com/nicholas-fedor/shoutrrr/pull/2626)
- Update ghcr.io/fluxerapp/fluxer docker tag to v2026.1222.183518 by @renovate[bot] in [#2625](https://github.com/nicholas-fedor/shoutrrr/pull/2625)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.53 by @renovate[bot] in [#2622](https://github.com/nicholas-fedor/shoutrrr/pull/2622)

## [0.28.0] - 2026-12-23

### Added

- Add a Fluxer webhook service by @nicholas-fedor in [#2568](https://github.com/nicholas-fedor/shoutrrr/pull/2568)
- Add a Healthchecks ping service by @nicholas-fedor in [#2566](https://github.com/nicholas-fedor/shoutrrr/pull/2566)
- Add a Watchgoose heartbeat service by @nicholas-fedor in [#2564](https://github.com/nicholas-fedor/shoutrrr/pull/2564)
- Send Markdown messages rendered through goldmark by @nicholas-fedor in [#2558](https://github.com/nicholas-fedor/shoutrrr/pull/2558)
- Send HTML messages through a format key by @nicholas-fedor in [#2554](https://github.com/nicholas-fedor/shoutrrr/pull/2554)
- Rebuild the command-line tool under cmd/shoutrrr by @nicholas-fedor in [#2533](https://github.com/nicholas-fedor/shoutrrr/pull/2533)

### Fixed

- Name the status when retries run out by @nicholas-fedor in [#2619](https://github.com/nicholas-fedor/shoutrrr/pull/2619)
- Name the status when an error reply breaks off by @nicholas-fedor in [#2617](https://github.com/nicholas-fedor/shoutrrr/pull/2617)
- Count a send as delivered when its success reply breaks off by @nicholas-fedor in [#2615](https://github.com/nicholas-fedor/shoutrrr/pull/2615)
- Report the real outcome of home assistant and signalgrid sends by @nicholas-fedor in [#2613](https://github.com/nicholas-fedor/shoutrrr/pull/2613)
- Escape all Markdown syntax when converting text by @nicholas-fedor in [#2607](https://github.com/nicholas-fedor/shoutrrr/pull/2607)
- Convert HTML to Markdown through the token walk by @nicholas-fedor in [#2600](https://github.com/nicholas-fedor/shoutrrr/pull/2600)
- Convert markdown to text through its rendered html by @nicholas-fedor in [#2582](https://github.com/nicholas-fedor/shoutrrr/pull/2582)
- Convert HTML to text as the HTML displays by @nicholas-fedor in [#2552](https://github.com/nicholas-fedor/shoutrrr/pull/2552)
- Number rejected URLs as failed sends are numbered by @nicholas-fedor in [#2549](https://github.com/nicholas-fedor/shoutrrr/pull/2549)
- Reject services a generator cannot configure by @nicholas-fedor in [#2546](https://github.com/nicholas-fedor/shoutrrr/pull/2546)
- Report missing and extra generator arguments as usage errors by @nicholas-fedor in [#2543](https://github.com/nicholas-fedor/shoutrrr/pull/2543)
- Reject unknown oauth2 providers as usage errors by @nicholas-fedor in [#2539](https://github.com/nicholas-fedor/shoutrrr/pull/2539)
- Reject properties the telegram and oauth2 generators ignore by @nicholas-fedor in [#2537](https://github.com/nicholas-fedor/shoutrrr/pull/2537)

### Performance

- Skip work the shared send helpers do not need by @nicholas-fedor in [#2580](https://github.com/nicholas-fedor/shoutrrr/pull/2580)

### Changed

- Move the wasm source to tools/playground by @nicholas-fedor in [#2586](https://github.com/nicholas-fedor/shoutrrr/pull/2586)

### Documentation

- Rework the site's footer and header and merge Examples into Guides by @nicholas-fedor in [#2598](https://github.com/nicholas-fedor/shoutrrr/pull/2598)
- Check the built site's links before publishing by @nicholas-fedor in [#2594](https://github.com/nicholas-fedor/shoutrrr/pull/2594)
- Publish the WASM module compressed by @nicholas-fedor in [#2592](https://github.com/nicholas-fedor/shoutrrr/pull/2592)
- Restore the original site's look on the Hugo site by @nicholas-fedor in [#2590](https://github.com/nicholas-fedor/shoutrrr/pull/2590)
- Migrate the documentation site from mkdocs to hugo by @nicholas-fedor in [#2588](https://github.com/nicholas-fedor/shoutrrr/pull/2588)

### Tests

- Keep default-client tests clear of other tests' server closes by @nicholas-fedor in [#2570](https://github.com/nicholas-fedor/shoutrrr/pull/2570)

### Build

- Ship third-party license notices with releases by @nicholas-fedor in [#2611](https://github.com/nicholas-fedor/shoutrrr/pull/2611)

### Chores

- Update binwiederhier/ntfy:latest docker digest to 0d94544 by @renovate[bot] in [#2620](https://github.com/nicholas-fedor/shoutrrr/pull/2620)
- Update nicholas-fedor/actionlint-action action to v1.0.20 by @renovate[bot] in [#2621](https://github.com/nicholas-fedor/shoutrrr/pull/2621)
- Update ghcr.io/fluxerapp/fluxer docker tag to v2026.1221.224243 by @renovate[bot] in [#2608](https://github.com/nicholas-fedor/shoutrrr/pull/2608)
- Update ghcr.io/fluxerapp/fluxer docker tag to v2026.1221.210116 by @renovate[bot] in [#2604](https://github.com/nicholas-fedor/shoutrrr/pull/2604)
- Update securego/gosec action to v2.31.0 by @renovate[bot] in [#2605](https://github.com/nicholas-fedor/shoutrrr/pull/2605)
- Update module github.com/yuin/goldmark/v2 to v2.2.1 by @renovate[bot] in [#2601](https://github.com/nicholas-fedor/shoutrrr/pull/2601)
- Update ghcr.io/fluxerapp/fluxer docker tag to v2026.1220.165918 by @renovate[bot] in [#2595](https://github.com/nicholas-fedor/shoutrrr/pull/2595)
- Update ghcr.io/fluxerapp/fluxer docker tag to v2026.1220.24258 by @renovate[bot] in [#2583](https://github.com/nicholas-fedor/shoutrrr/pull/2583)
- Update ghcr.io/fluxerapp/fluxer docker tag to v2026.1219.222955 by @renovate[bot] in [#2578](https://github.com/nicholas-fedor/shoutrrr/pull/2578)
- Update ghcr.io/home-assistant/home-assistant:stable docker digest to fa89e5d by @renovate[bot] in [#2574](https://github.com/nicholas-fedor/shoutrrr/pull/2574)
- Update dependency pymdown-extensions to v14.0.1 by @renovate[bot] in [#2577](https://github.com/nicholas-fedor/shoutrrr/pull/2577)
- Update dependency backrefs to v8.3.3 by @renovate[bot] in [#2576](https://github.com/nicholas-fedor/shoutrrr/pull/2576)
- Update golangci/golangci-lint-action action to v10 by @renovate[bot] in [#2571](https://github.com/nicholas-fedor/shoutrrr/pull/2571)
- Update ghcr.io/fluxerapp/fluxer docker tag to v2026.1219.160545 by @renovate[bot] in [#2572](https://github.com/nicholas-fedor/shoutrrr/pull/2572)
- Update step-security/harden-runner action to v2.24.1 by @renovate[bot] in [#2562](https://github.com/nicholas-fedor/shoutrrr/pull/2562)
- Update dependency platformdirs to v4.16.0 by @renovate[bot] in [#2560](https://github.com/nicholas-fedor/shoutrrr/pull/2560)
- Update dependency mkdocs-material to v9.8.3 by @renovate[bot] in [#2556](https://github.com/nicholas-fedor/shoutrrr/pull/2556)
- Update matrixdotorg/synapse:latest docker digest to 51cd875 by @renovate[bot] in [#2548](https://github.com/nicholas-fedor/shoutrrr/pull/2548)
- Update alpine:3.25.1 docker digest to deacde4 by @renovate[bot] in [#2540](https://github.com/nicholas-fedor/shoutrrr/pull/2540)
- Update dependency pyparsing to v3.3.4 by @renovate[bot] in [#2535](https://github.com/nicholas-fedor/shoutrrr/pull/2535)
- Update alpine docker tag to v3.25.1 by @renovate[bot] in [#2534](https://github.com/nicholas-fedor/shoutrrr/pull/2534)
- Update module golang.org/x/crypto to v0.62.0 by @renovate[bot] in [#2531](https://github.com/nicholas-fedor/shoutrrr/pull/2531)
- Update module github.com/stretchr/objx to v0.9.0 by @renovate[bot] in [#2529](https://github.com/nicholas-fedor/shoutrrr/pull/2529)

## [0.27.0] - 2026-12-15

### Fixed

- Match generate props by the field's URL keys by @nicholas-fedor in [#2506](https://github.com/nicholas-fedor/shoutrrr/pull/2506)
- Ask the basic generator's questions through the shared dialog by @nicholas-fedor in [#2496](https://github.com/nicholas-fedor/shoutrrr/pull/2496)
- Stop coloring the typed answer by @nicholas-fedor in [#2494](https://github.com/nicholas-fedor/shoutrrr/pull/2494)
- Write the answer color to the dialog's writer by @nicholas-fedor in [#2490](https://github.com/nicholas-fedor/shoutrrr/pull/2490)
- Keep the input read error when a prompt cannot be answered by @nicholas-fedor in [#2488](https://github.com/nicholas-fedor/shoutrrr/pull/2488)
- Fail the generator when reading a chat answer fails by @nicholas-fedor in [#2483](https://github.com/nicholas-fedor/shoutrrr/pull/2483)
- Move pkg/util/generator into internal/prompt by @nicholas-fedor in [#2479](https://github.com/nicholas-fedor/shoutrrr/pull/2479)
- Keep a password without a username in the config url by @nicholas-fedor in [#2473](https://github.com/nicholas-fedor/shoutrrr/pull/2473)
- Leave out blank lines and CRLF carriage returns by @nicholas-fedor in [#2467](https://github.com/nicholas-fedor/shoutrrr/pull/2467)

### Performance

- Write url hosts in one stack buffer by @nicholas-fedor in [#2475](https://github.com/nicholas-fedor/shoutrrr/pull/2475)
- Decide a plain send's content form once by @nicholas-fedor in [#2465](https://github.com/nicholas-fedor/shoutrrr/pull/2465)

### Changed

- Move pkg/util helpers to the code that uses them by @nicholas-fedor in [#2477](https://github.com/nicholas-fedor/shoutrrr/pull/2477)
- Move service URL rules into internal/serviceurl by @nicholas-fedor in [#2471](https://github.com/nicholas-fedor/shoutrrr/pull/2471)
- Move message text helpers into internal/msgtext by @nicholas-fedor in [#2469](https://github.com/nicholas-fedor/shoutrrr/pull/2469)

### Chores

- Update dependency platformdirs to v4.15.1 by @renovate[bot] in [#2528](https://github.com/nicholas-fedor/shoutrrr/pull/2528)
- Update peter-evans/create-pull-request action to v8.1.4 by @renovate[bot] in [#2527](https://github.com/nicholas-fedor/shoutrrr/pull/2527)
- Update github/codeql-action action to v4.39.7 by @renovate[bot] in [#2524](https://github.com/nicholas-fedor/shoutrrr/pull/2524)
- Update dependency urllib3 to v2.8.1 by @renovate[bot] in [#2525](https://github.com/nicholas-fedor/shoutrrr/pull/2525)
- Update nicholas-fedor/govulncheck-action action to v1.1.3 by @renovate[bot] in [#2526](https://github.com/nicholas-fedor/shoutrrr/pull/2526)
- Update dependency pyyaml to v6.0.5 by @renovate[bot] in [#2523](https://github.com/nicholas-fedor/shoutrrr/pull/2523)
- Update dependency pymdown-extensions to v14 by @renovate[bot] in [#2522](https://github.com/nicholas-fedor/shoutrrr/pull/2522)
- Update dependency backrefs to v8.3.2 by @renovate[bot] in [#2521](https://github.com/nicholas-fedor/shoutrrr/pull/2521)
- Update axllent/mailpit docker tag to v1.35.1 by @renovate[bot] in [#2520](https://github.com/nicholas-fedor/shoutrrr/pull/2520)
- Update axllent/mailpit docker tag to v1.35.0 by @renovate[bot] in [#2519](https://github.com/nicholas-fedor/shoutrrr/pull/2519)
- Update dependency idna to v3.22 by @renovate[bot] in [#2517](https://github.com/nicholas-fedor/shoutrrr/pull/2517)
- Update ghcr.io/home-assistant/home-assistant:stable docker digest to 03c0f60 by @renovate[bot] in [#2515](https://github.com/nicholas-fedor/shoutrrr/pull/2515)
- Update module golang.org/x/tools to v0.54.0 by @renovate[bot] in [#2513](https://github.com/nicholas-fedor/shoutrrr/pull/2513)
- Update module golang.org/x/net to v0.65.0 by @renovate[bot] in [#2507](https://github.com/nicholas-fedor/shoutrrr/pull/2507)
- Pass errchkjson on the error encoding by @nicholas-fedor in [#2511](https://github.com/nicholas-fedor/shoutrrr/pull/2511)
- Update module golang.org/x/mod to v0.44.0 by @renovate[bot] in [#2504](https://github.com/nicholas-fedor/shoutrrr/pull/2504)
- Update module golang.org/x/crypto to v0.61.0 by @renovate[bot] in [#2503](https://github.com/nicholas-fedor/shoutrrr/pull/2503)
- Update module golang.org/x/sys to v0.51.0 by @renovate[bot] in [#2502](https://github.com/nicholas-fedor/shoutrrr/pull/2502)
- Update github/codeql-action action to v4.39.6 by @renovate[bot] in [#2501](https://github.com/nicholas-fedor/shoutrrr/pull/2501)
- Update dependency python to v3.15.3 by @renovate[bot] in [#2499](https://github.com/nicholas-fedor/shoutrrr/pull/2499)
- Update dependency platformdirs to v4.14.10 by @renovate[bot] in [#2498](https://github.com/nicholas-fedor/shoutrrr/pull/2498)
- Update module golang.org/x/net to v0.64.0 by @renovate[bot] in [#2492](https://github.com/nicholas-fedor/shoutrrr/pull/2492)
- Update go toolchain directive to v1.27.5 by @renovate[bot] in [#2485](https://github.com/nicholas-fedor/shoutrrr/pull/2485)
- Update matrixdotorg/synapse:latest docker digest to e2fe2a5 by @renovate[bot] in [#2481](https://github.com/nicholas-fedor/shoutrrr/pull/2481)
- Update binwiederhier/ntfy:latest docker digest to 921f9ad by @renovate[bot] in [#2480](https://github.com/nicholas-fedor/shoutrrr/pull/2480)
- Annotate gosec false positives with nosec comments by @nicholas-fedor in [#2463](https://github.com/nicholas-fedor/shoutrrr/pull/2463)

## [0.26.0] - 2026-12-07

### Fixed

- Leave out the carriage return of CRLF lines by @nicholas-fedor in [#2458](https://github.com/nicholas-fedor/shoutrrr/pull/2458)
- Leave out the carriage return of a CRLF break at a split by @nicholas-fedor in [#2454](https://github.com/nicholas-fedor/shoutrrr/pull/2454)
- Split messages without unused limits or blank items by @nicholas-fedor in [#2450](https://github.com/nicholas-fedor/shoutrrr/pull/2450)
- Split long plain messages only at spaces by @nicholas-fedor in [#2444](https://github.com/nicholas-fedor/shoutrrr/pull/2444)
- Fix the templater race and remove unused failures by @nicholas-fedor in [#2441](https://github.com/nicholas-fedor/shoutrrr/pull/2441)
- Close router nil, queue, and Route gaps by @nicholas-fedor in [#2438](https://github.com/nicholas-fedor/shoutrrr/pull/2438)
- Write config URL paths with a leading slash by @nicholas-fedor in [#2424](https://github.com/nicholas-fedor/shoutrrr/pull/2424)
- Unexport the Bot API client by @nicholas-fedor in [#2415](https://github.com/nicholas-fedor/shoutrrr/pull/2415)
- Send any integer priority by @nicholas-fedor in [#2411](https://github.com/nicholas-fedor/shoutrrr/pull/2411)
- Read deprecated field pairs with each config type's keys by @nicholas-fedor in [#2408](https://github.com/nicholas-fedor/shoutrrr/pull/2408)
- Read each config type's keys once for every resolver by @nicholas-fedor in [#2403](https://github.com/nicholas-fedor/shoutrrr/pull/2403)
- Let services built without Initialize send as initialized ones by @nicholas-fedor in [#2401](https://github.com/nicholas-fedor/shoutrrr/pull/2401)
- Stop sending with a half-read config after a failed Initialize by @nicholas-fedor in [#2399](https://github.com/nicholas-fedor/shoutrrr/pull/2399)
- Report the version from build information by @nicholas-fedor in [#2391](https://github.com/nicholas-fedor/shoutrrr/pull/2391)
- Report Shoutrrr's module version to programs that import it by @nicholas-fedor in [#2389](https://github.com/nicholas-fedor/shoutrrr/pull/2389)

### Performance

- Build and count each embed once per send by @nicholas-fedor in [#2448](https://github.com/nicholas-fedor/shoutrrr/pull/2448)
- Split and shorten messages without rune conversions by @nicholas-fedor in [#2446](https://github.com/nicholas-fedor/shoutrrr/pull/2446)
- Decode JSON replies straight from the response body by @nicholas-fedor in [#2435](https://github.com/nicholas-fedor/shoutrrr/pull/2435)
- Keep send configs off the heap when syncing deprecated fields by @nicholas-fedor in [#2397](https://github.com/nicholas-fedor/shoutrrr/pull/2397)
- Copy a send's config only when it has params by @nicholas-fedor in [#2395](https://github.com/nicholas-fedor/shoutrrr/pull/2395)
- Build the User-Agent once by @nicholas-fedor in [#2387](https://github.com/nicholas-fedor/shoutrrr/pull/2387)
- Build each send's recipient batches once by @nicholas-fedor in [#2385](https://github.com/nicholas-fedor/shoutrrr/pull/2385)
- Build each send's shared request parts once for all recipients by @nicholas-fedor in [#2379](https://github.com/nicholas-fedor/shoutrrr/pull/2379)
- Build each room's message request with fewer allocations by @nicholas-fedor in [#2375](https://github.com/nicholas-fedor/shoutrrr/pull/2375)
- Build each send's request parts once for all chats by @nicholas-fedor in [#2373](https://github.com/nicholas-fedor/shoutrrr/pull/2373)
- Send JSON requests without building a client per send by @nicholas-fedor in [#2369](https://github.com/nicholas-fedor/shoutrrr/pull/2369)
- Copy headers into each request's own header map by @nicholas-fedor in [#2359](https://github.com/nicholas-fedor/shoutrrr/pull/2359)
- Build one push request per send by @nicholas-fedor in [#2357](https://github.com/nicholas-fedor/shoutrrr/pull/2357)
- Build a token's request form when the token is set by @nicholas-fedor in [#2353](https://github.com/nicholas-fedor/shoutrrr/pull/2353)

### Changed

- Remove or unexport exports nothing calls by @nicholas-fedor in [#2456](https://github.com/nicholas-fedor/shoutrrr/pull/2456)
- Remove discord.CreateItemsFromPlain and types.FieldsFromMap by @nicholas-fedor in [#2452](https://github.com/nicholas-fedor/shoutrrr/pull/2452)
- Build encoded JSON requests with jsonclient by @nicholas-fedor in [#2431](https://github.com/nicholas-fedor/shoutrrr/pull/2431)
- Build JSON requests with jsonclient.NewRequest by @nicholas-fedor in [#2426](https://github.com/nicholas-fedor/shoutrrr/pull/2426)
- Remove the unused ErrorBody function by @nicholas-fedor in [#2422](https://github.com/nicholas-fedor/shoutrrr/pull/2422)
- Unexport the generator's polling settings by @nicholas-fedor in [#2417](https://github.com/nicholas-fedor/shoutrrr/pull/2417)
- Set Basic auth with SetBasicAuth by @nicholas-fedor in [#2413](https://github.com/nicholas-fedor/shoutrrr/pull/2413)
- Derive each send's budget from its item budget by @nicholas-fedor in [#2383](https://github.com/nicholas-fedor/shoutrrr/pull/2383)
- Move the send loop into httpclient by @nicholas-fedor in [#2381](https://github.com/nicholas-fedor/shoutrrr/pull/2381)
- Use the built-in min and max by @nicholas-fedor in [#2355](https://github.com/nicholas-fedor/shoutrrr/pull/2355)
- Sync deprecated config fields in one send step by @nicholas-fedor in [#2348](https://github.com/nicholas-fedor/shoutrrr/pull/2348)
- Sync deprecated fields when reading config props by @nicholas-fedor in [#2342](https://github.com/nicholas-fedor/shoutrrr/pull/2342)

### Tests

- Check that sends honor deprecated fields set in code by @nicholas-fedor in [#2351](https://github.com/nicholas-fedor/shoutrrr/pull/2351)

### Chores

- Update dependency mkdocs-git-revision-date-localized-plugin to v1.8.0 by @renovate[bot] in [#2460](https://github.com/nicholas-fedor/shoutrrr/pull/2460)
- Update ghcr.io/home-assistant/home-assistant:stable docker digest to fabc5f8 by @renovate[bot] in [#2459](https://github.com/nicholas-fedor/shoutrrr/pull/2459)
- Update module golang.org/x/crypto to v0.60.0 by @renovate[bot] in [#2440](https://github.com/nicholas-fedor/shoutrrr/pull/2440)
- Update dependency mkdocs-git-revision-date-localized-plugin to v1.7.4 by @renovate[bot] in [#2434](https://github.com/nicholas-fedor/shoutrrr/pull/2434)
- Update alpine:3.25.0 docker digest to 6944791 by @renovate[bot] in [#2433](https://github.com/nicholas-fedor/shoutrrr/pull/2433)
- Update alpine docker tag to v3.25.0 by @renovate[bot] in [#2430](https://github.com/nicholas-fedor/shoutrrr/pull/2430)
- Update dependency idna to v3.21 by @renovate[bot] in [#2428](https://github.com/nicholas-fedor/shoutrrr/pull/2428)
- Update github.com/gorilla/websocket digest to e064f32 by @renovate[bot] in [#2420](https://github.com/nicholas-fedor/shoutrrr/pull/2420)
- Require the gorilla/websocket commit that fixes GO-2026-6278 by @nicholas-fedor in [#2419](https://github.com/nicholas-fedor/shoutrrr/pull/2419)
- Update step-security/harden-runner action to v2.24.0 by @renovate[bot] in [#2405](https://github.com/nicholas-fedor/shoutrrr/pull/2405)
- Update ghcr.io/home-assistant/home-assistant:stable docker digest to c9919da by @renovate[bot] in [#2404](https://github.com/nicholas-fedor/shoutrrr/pull/2404)
- Remove import bans forbidigo cannot match by @nicholas-fedor in [#2393](https://github.com/nicholas-fedor/shoutrrr/pull/2393)
- Update axllent/mailpit docker tag to v1.34.1 by @renovate[bot] in [#2376](https://github.com/nicholas-fedor/shoutrrr/pull/2376)
- Update dependency mkdocs-git-revision-date-localized-plugin to v1.7.3 by @renovate[bot] in [#2371](https://github.com/nicholas-fedor/shoutrrr/pull/2371)
- Update dependency platformdirs to v4.14.9 by @renovate[bot] in [#2366](https://github.com/nicholas-fedor/shoutrrr/pull/2366)
- Update binwiederhier/ntfy:latest docker digest to 874299b by @renovate[bot] in [#2365](https://github.com/nicholas-fedor/shoutrrr/pull/2365)
- Update dependency mkdocs-git-revision-date-localized-plugin to v1.7.2 by @renovate[bot] in [#2363](https://github.com/nicholas-fedor/shoutrrr/pull/2363)
- Update dependency markdown to v3.11.4 by @renovate[bot] in [#2361](https://github.com/nicholas-fedor/shoutrrr/pull/2361)
- Update dependency babel to v2.19.0 by @renovate[bot] in [#2347](https://github.com/nicholas-fedor/shoutrrr/pull/2347)
- Update dependency mkdocs-git-revision-date-localized-plugin to v1.7.1 by @renovate[bot] in [#2345](https://github.com/nicholas-fedor/shoutrrr/pull/2345)
- Update matrixdotorg/synapse:latest docker digest to b425a34 by @renovate[bot] in [#2344](https://github.com/nicholas-fedor/shoutrrr/pull/2344)
- Update sigstore/cosign-installer action to v4.1.4 by @renovate[bot] in [#2340](https://github.com/nicholas-fedor/shoutrrr/pull/2340)

## [0.25.1] - 2026-11-24

### Fixed

- Adapt to paho.golang v0.24.0 API changes by @nicholas-fedor in [#2333](https://github.com/nicholas-fedor/shoutrrr/pull/2333)
- Keep explicit level-mapped defaults in config URLs by @nicholas-fedor in [#2311](https://github.com/nicholas-fedor/shoutrrr/pull/2311)
- Keep an explicit zero priority in the config URL by @nicholas-fedor in [#2306](https://github.com/nicholas-fedor/shoutrrr/pull/2306)
- Read an icon as a URL only when it starts with an http scheme by @nicholas-fedor in [#2292](https://github.com/nicholas-fedor/shoutrrr/pull/2292)

### Performance

- Describe the message body with struct tags by @nicholas-fedor in [#2302](https://github.com/nicholas-fedor/shoutrrr/pull/2302)
- Send request bodies without copying them first by @nicholas-fedor in [#2298](https://github.com/nicholas-fedor/shoutrrr/pull/2298)
- Marshal request payloads through a pointer by @nicholas-fedor in [#2296](https://github.com/nicholas-fedor/shoutrrr/pull/2296)
- Build payloads and token strings without repeated allocations by @nicholas-fedor in [#2288](https://github.com/nicholas-fedor/shoutrrr/pull/2288)
- Check icon URLs without a regular expression by @nicholas-fedor in [#2286](https://github.com/nicholas-fedor/shoutrrr/pull/2286)
- Check email targets without a regular expression by @nicholas-fedor in [#2284](https://github.com/nicholas-fedor/shoutrrr/pull/2284)
- Check group recipients without a regular expression by @nicholas-fedor in [#2282](https://github.com/nicholas-fedor/shoutrrr/pull/2282)
- Check topic names without a regular expression by @nicholas-fedor in [#2280](https://github.com/nicholas-fedor/shoutrrr/pull/2280)
- Check URL hosts in fewer passes by @nicholas-fedor in [#2278](https://github.com/nicholas-fedor/shoutrrr/pull/2278)
- Check hostnames without parsing them as IP addresses by @nicholas-fedor in [#2276](https://github.com/nicholas-fedor/shoutrrr/pull/2276)
- Apply Join and Rocket.Chat send params through a stored resolver by @nicholas-fedor in [#2274](https://github.com/nicholas-fedor/shoutrrr/pull/2274)
- Cache the deprecated field pairs per config type by @nicholas-fedor in [#2272](https://github.com/nicholas-fedor/shoutrrr/pull/2272)
- Reach config fields by index and set defaults from the cache by @nicholas-fedor in [#2266](https://github.com/nicholas-fedor/shoutrrr/pull/2266)
- Report deprecated params without allocating on a typical send by @nicholas-fedor in [#2264](https://github.com/nicholas-fedor/shoutrrr/pull/2264)

### Changed

- Map deprecated keys onto replacement keys by @nicholas-fedor in [#2321](https://github.com/nicholas-fedor/shoutrrr/pull/2321)
- Share one icon URL check between slack and mattermost by @nicholas-fedor in [#2294](https://github.com/nicholas-fedor/shoutrrr/pull/2294)

### Documentation

- List the projects that use shoutrrr in a used by section by @nicholas-fedor in [#2262](https://github.com/nicholas-fedor/shoutrrr/pull/2262)
- Add a used by page for projects that use shoutrrr by @nicholas-fedor in [#2260](https://github.com/nicholas-fedor/shoutrrr/pull/2260)

### Tests

- Check that every request body can be sent again by @nicholas-fedor in [#2304](https://github.com/nicholas-fedor/shoutrrr/pull/2304)

### Chores

- Merge automerged updates only after every check passes by @nicholas-fedor in [#2338](https://github.com/nicholas-fedor/shoutrrr/pull/2338)
- Update github/codeql-action action to v4.39.5 by @renovate[bot] in [#2336](https://github.com/nicholas-fedor/shoutrrr/pull/2336)
- Update binwiederhier/ntfy:latest docker digest to ca35419 by @renovate[bot] in [#2335](https://github.com/nicholas-fedor/shoutrrr/pull/2335)
- Update module github.com/eclipse/paho.golang to v0.24.0 by @renovate[bot] in [#2331](https://github.com/nicholas-fedor/shoutrrr/pull/2331)
- Update dependency packaging to v26.4 by @renovate[bot] in [#2330](https://github.com/nicholas-fedor/shoutrrr/pull/2330)
- Update anchore/sbom-action action to v0.24.4 by @renovate[bot] in [#2328](https://github.com/nicholas-fedor/shoutrrr/pull/2328)
- Update ghcr.io/home-assistant/home-assistant:stable docker digest to 24e541d by @renovate[bot] in [#2327](https://github.com/nicholas-fedor/shoutrrr/pull/2327)
- Update dependency charset-normalizer to v3.5.3 by @renovate[bot] in [#2325](https://github.com/nicholas-fedor/shoutrrr/pull/2325)
- Update dependency watchdog to v7.1.1 by @renovate[bot] in [#2322](https://github.com/nicholas-fedor/shoutrrr/pull/2322)
- Update dependency certifi to v2026.11.20 by @renovate[bot] in [#2319](https://github.com/nicholas-fedor/shoutrrr/pull/2319)
- Update dependency pyyaml to v6.0.4 by @renovate[bot] in [#2317](https://github.com/nicholas-fedor/shoutrrr/pull/2317)
- Update dependency pymdown-extensions to v13.1.2 by @renovate[bot] in [#2316](https://github.com/nicholas-fedor/shoutrrr/pull/2316)
- Update dependency pymdown-extensions to v13.1.1 by @renovate[bot] in [#2314](https://github.com/nicholas-fedor/shoutrrr/pull/2314)
- Update dependency backrefs to v8.3.1 by @renovate[bot] in [#2313](https://github.com/nicholas-fedor/shoutrrr/pull/2313)
- Update github/codeql-action action to v4.39.4 by @renovate[bot] in [#2309](https://github.com/nicholas-fedor/shoutrrr/pull/2309)
- Update dependency platformdirs to v4.14.8 by @renovate[bot] in [#2308](https://github.com/nicholas-fedor/shoutrrr/pull/2308)
- Update dependency mkdocs-material to v9.8.2 by @renovate[bot] in [#2300](https://github.com/nicholas-fedor/shoutrrr/pull/2300)
- Update ossf/scorecard-action action to v2.6.0 by @renovate[bot] in [#2290](https://github.com/nicholas-fedor/shoutrrr/pull/2290)
- Add tasks that tag the next release by @nicholas-fedor in [#2270](https://github.com/nicholas-fedor/shoutrrr/pull/2270)
- Update step-security/harden-runner action to v2.23.0 by @renovate[bot] in [#2267](https://github.com/nicholas-fedor/shoutrrr/pull/2267)
- Update module golang.org/x/tools to v0.53.0 by @renovate[bot] in [#2258](https://github.com/nicholas-fedor/shoutrrr/pull/2258)
- Update dependency platformdirs to v4.14.7 by @renovate[bot] in [#2257](https://github.com/nicholas-fedor/shoutrrr/pull/2257)

## [0.25.0] - 2026-11-17

### Added

- Send with API keys and classify sender IDs correctly by @nicholas-fedor in [#2238](https://github.com/nicholas-fedor/shoutrrr/pull/2238)
- Find the server through the JID domain's SRV records by @nicholas-fedor in [#2234](https://github.com/nicholas-fedor/shoutrrr/pull/2234)
- Add thread_name to create threads in forum and media channels by @nicholas-fedor in [#2198](https://github.com/nicholas-fedor/shoutrrr/pull/2198)
- Add a mentions key that adds pings and allows only them by @nicholas-fedor in [#2196](https://github.com/nicholas-fedor/shoutrrr/pull/2196)
- Support display names in sender and recipient addresses by @nicholas-fedor in [#2170](https://github.com/nicholas-fedor/shoutrrr/pull/2170)

### Fixed

- Read generic settings in any case and limit notifiarr fields by @nicholas-fedor in [#2249](https://github.com/nicholas-fedor/shoutrrr/pull/2249)
- Join the title and message with util.TitledMessage by @nicholas-fedor in [#2244](https://github.com/nicholas-fedor/shoutrrr/pull/2244)
- Require a dedup_key to acknowledge or resolve and send the title by @nicholas-fedor in [#2236](https://github.com/nicholas-fedor/shoutrrr/pull/2236)
- Verify the server's certificate against the JID domain by @nicholas-fedor in [#2230](https://github.com/nicholas-fedor/shoutrrr/pull/2230)
- Send channel messages that every Zulip version accepts by @nicholas-fedor in [#2228](https://github.com/nicholas-fedor/shoutrrr/pull/2228)
- Send messages with the Bot API 7.0 fields by @nicholas-fedor in [#2226](https://github.com/nicholas-fedor/shoutrrr/pull/2226)
- Refuse redirects that turn a request into a bodiless GET by @nicholas-fedor in [#2224](https://github.com/nicholas-fedor/shoutrrr/pull/2224)
- Send every message through one jsonclient request by @nicholas-fedor in [#2222](https://github.com/nicholas-fedor/shoutrrr/pull/2222)
- Count a send as delivered only on a 2xx status by @nicholas-fedor in [#2220](https://github.com/nicholas-fedor/shoutrrr/pull/2220)
- Count a push as sent once Pushbullet accepts it by @nicholas-fedor in [#2218](https://github.com/nicholas-fedor/shoutrrr/pull/2218)
- Reject messages larger than the broker's maximum packet size by @nicholas-fedor in [#2216](https://github.com/nicholas-fedor/shoutrrr/pull/2216)
- Give each sender its own client ID by default by @nicholas-fedor in [#2214](https://github.com/nicholas-fedor/shoutrrr/pull/2214)
- Publish through a base path without naming a sequence ID by @nicholas-fedor in [#2212](https://github.com/nicholas-fedor/shoutrrr/pull/2212)
- Explain a homeserver that offers no password login by @nicholas-fedor in [#2208](https://github.com/nicholas-fedor/shoutrrr/pull/2208)
- Join rooms given by ID so an invite to them is accepted by @nicholas-fedor in [#2206](https://github.com/nicholas-fedor/shoutrrr/pull/2206)
- Log in again when the homeserver rejects a stored token by @nicholas-fedor in [#2204](https://github.com/nicholas-fedor/shoutrrr/pull/2204)
- Report server errors that may follow a saved message by @nicholas-fedor in [#2200](https://github.com/nicholas-fedor/shoutrrr/pull/2200)
- Retry only failed dials of a webhook POST by @nicholas-fedor in [#2194](https://github.com/nicholas-fedor/shoutrrr/pull/2194)
- Keep split lines whole up to Discord's embed limits by @nicholas-fedor in [#2192](https://github.com/nicholas-fedor/shoutrrr/pull/2192)
- Name the invalid fields in form body errors by @nicholas-fedor in [#2190](https://github.com/nicholas-fedor/shoutrrr/pull/2190)
- Confirm delivery and report Discord's error reason by @nicholas-fedor in [#2188](https://github.com/nicholas-fedor/shoutrrr/pull/2188)
- Leave token request redirects to the sending client by @nicholas-fedor in [#2186](https://github.com/nicholas-fedor/shoutrrr/pull/2186)
- Refuse token exchange redirects to another host by @nicholas-fedor in [#2184](https://github.com/nicholas-fedor/shoutrrr/pull/2184)
- Refuse generator redirects to another host by @nicholas-fedor in [#2182](https://github.com/nicholas-fedor/shoutrrr/pull/2182)
- Reject client tokens and send the token in a header by @nicholas-fedor in [#2180](https://github.com/nicholas-fedor/shoutrrr/pull/2180)
- Follow redirects only on the same host and never to HTTP by @nicholas-fedor in [#2178](https://github.com/nicholas-fedor/shoutrrr/pull/2178)
- Stop sending a badge of 0 with every push by @nicholas-fedor in [#2176](https://github.com/nicholas-fedor/shoutrrr/pull/2176)
- Fail pushes that the Join API refuses by @nicholas-fedor in [#2172](https://github.com/nicholas-fedor/shoutrrr/pull/2172)

### Performance

- Read each response body to its end before closing it by @nicholas-fedor in [#2240](https://github.com/nicholas-fedor/shoutrrr/pull/2240)

### Changed

- Apply url queries and send params through one loop by @nicholas-fedor in [#2251](https://github.com/nicholas-fedor/shoutrrr/pull/2251)
- Check URL schemes and mention kinds with strings.Cut by @nicholas-fedor in [#2247](https://github.com/nicholas-fedor/shoutrrr/pull/2247)

### Documentation

- Name v0.25.0 for the bark category deprecations by @nicholas-fedor in [#2255](https://github.com/nicholas-fedor/shoutrrr/pull/2255)

### Tests

- Stop tests from dialing a port another test can reuse by @nicholas-fedor in [#2210](https://github.com/nicholas-fedor/shoutrrr/pull/2210)

### Chores

- Update axllent/mailpit docker tag to v1.34.0 by @renovate[bot] in [#2253](https://github.com/nicholas-fedor/shoutrrr/pull/2253)
- Update actions/setup-go action to v7.1.0 by @renovate[bot] in [#2245](https://github.com/nicholas-fedor/shoutrrr/pull/2245)
- Update ghcr.io/home-assistant/home-assistant:stable docker digest to 493a07e by @renovate[bot] in [#2241](https://github.com/nicholas-fedor/shoutrrr/pull/2241)
- Update binwiederhier/ntfy:latest docker digest to 038da2b by @renovate[bot] in [#2232](https://github.com/nicholas-fedor/shoutrrr/pull/2232)
- Update binwiederhier/ntfy:latest docker digest to 771309a by @renovate[bot] in [#2202](https://github.com/nicholas-fedor/shoutrrr/pull/2202)
- Update dependency backrefs to v8.3 by @renovate[bot] in [#2174](https://github.com/nicholas-fedor/shoutrrr/pull/2174)

## [0.24.0] - 2026-11-11

### Added

- Send to jira service management for host api.atlassian.com by @nicholas-fedor in [#2165](https://github.com/nicholas-fedor/shoutrrr/pull/2165)
- Get OAuth2 access tokens with the client credentials grant by @nicholas-fedor in [#2160](https://github.com/nicholas-fedor/shoutrrr/pull/2160)
- Support emergency priority by @nicholas-fedor in [#2101](https://github.com/nicholas-fedor/shoutrrr/pull/2101)

### Fixed

- Require signed webhook URLs on current workflow hosts by @nicholas-fedor in [#2158](https://github.com/nicholas-fedor/shoutrrr/pull/2158)
- Check the webhook URL when the service URL is read by @nicholas-fedor in [#2154](https://github.com/nicholas-fedor/shoutrrr/pull/2154)
- Let the format package parse prompted answers by @nicholas-fedor in [#2143](https://github.com/nicholas-fedor/shoutrrr/pull/2143)
- Set fields by name through the format package by @nicholas-fedor in [#2141](https://github.com/nicholas-fedor/shoutrrr/pull/2141)
- Name each field's URL part in the generated config docs by @nicholas-fedor in [#2135](https://github.com/nicholas-fedor/shoutrrr/pull/2135)
- Write markdown URL parts as uppercase placeholders by @nicholas-fedor in [#2129](https://github.com/nicholas-fedor/shoutrrr/pull/2129)
- Stop config error texts pointing at the URL by @nicholas-fedor in [#2121](https://github.com/nicholas-fedor/shoutrrr/pull/2121)
- Match the shared not initialized error by @nicholas-fedor in [#2115](https://github.com/nicholas-fedor/shoutrrr/pull/2115)
- Keep one device id for an ipv6 homeserver by @nicholas-fedor in [#2113](https://github.com/nicholas-fedor/shoutrrr/pull/2113)
- Reject query keys that are not settings by @nicholas-fedor in [#2111](https://github.com/nicholas-fedor/shoutrrr/pull/2111)
- Check alert fields before sending by @nicholas-fedor in [#2106](https://github.com/nicholas-fedor/shoutrrr/pull/2106)
- Match url defaults in configs built in code by @nicholas-fedor in [#2099](https://github.com/nicholas-fedor/shoutrrr/pull/2099)
- Select tls from the disabletls setting by @nicholas-fedor in [#2094](https://github.com/nicholas-fedor/shoutrrr/pull/2094)
- Check url host syntax in every service by @nicholas-fedor in [#2066](https://github.com/nicholas-fedor/shoutrrr/pull/2066)
- Apply one URL port rule across services by @nicholas-fedor in [#2064](https://github.com/nicholas-fedor/shoutrrr/pull/2064)
- Reject undefined enum values in configs built in code by @nicholas-fedor in [#2060](https://github.com/nicholas-fedor/shoutrrr/pull/2060)
- Drop empty elements from list settings by @nicholas-fedor in [#2058](https://github.com/nicholas-fedor/shoutrrr/pull/2058)
- Keep slashes inside path values that services write one per segment by @nicholas-fedor in [#2054](https://github.com/nicholas-fedor/shoutrrr/pull/2054)
- Keep config values in their request path segments by @nicholas-fedor in [#2052](https://github.com/nicholas-fedor/shoutrrr/pull/2052)
- Keep each room in its own request path segment by @nicholas-fedor in [#2048](https://github.com/nicholas-fedor/shoutrrr/pull/2048)

### Performance

- Cache config defaults for default checks by @nicholas-fedor in [#2137](https://github.com/nicholas-fedor/shoutrrr/pull/2137)
- Reuse gzip writers for encrypted fields by @nicholas-fedor in [#2119](https://github.com/nicholas-fedor/shoutrrr/pull/2119)

### Changed

- Drop an unreachable check and assert bare-URL results by @nicholas-fedor in [#2152](https://github.com/nicholas-fedor/shoutrrr/pull/2152)
- Follow the format package's enum rule by @nicholas-fedor in [#2145](https://github.com/nicholas-fedor/shoutrrr/pull/2145)
- Use one zero-config rule for unconfigured services by @nicholas-fedor in [#2139](https://github.com/nicholas-fedor/shoutrrr/pull/2139)
- Remove the unused field name width from field info by @nicholas-fedor in [#2133](https://github.com/nicholas-fedor/shoutrrr/pull/2133)
- Apply defaults and checks in one prepare method by @nicholas-fedor in [#2062](https://github.com/nicholas-fedor/shoutrrr/pull/2062)

### Documentation

- Structure the webhook URL rules into their own section by @nicholas-fedor in [#2168](https://github.com/nicholas-fedor/shoutrrr/pull/2168)
- Document every function and test by @nicholas-fedor in [#2147](https://github.com/nicholas-fedor/shoutrrr/pull/2147)
- Document every declaration in the format package by @nicholas-fedor in [#2131](https://github.com/nicholas-fedor/shoutrrr/pull/2131)
- Use one placeholder convention for service URLs by @nicholas-fedor in [#2127](https://github.com/nicholas-fedor/shoutrrr/pull/2127)
- Rewrite test comments in short sentences by @nicholas-fedor in [#2125](https://github.com/nicholas-fedor/shoutrrr/pull/2125)
- Correct why login auth fails on an extra challenge by @nicholas-fedor in [#2123](https://github.com/nicholas-fedor/shoutrrr/pull/2123)
- Mark the v0.23.0 deprecations with their release by @nicholas-fedor in [#2046](https://github.com/nicholas-fedor/shoutrrr/pull/2046)

### Chores

- Update module golang.org/x/crypto to v0.59.0 by @renovate[bot] in [#2167](https://github.com/nicholas-fedor/shoutrrr/pull/2167)
- Update dependency pymdown-extensions to v13.1 by @renovate[bot] in [#2166](https://github.com/nicholas-fedor/shoutrrr/pull/2166)
- Update dependency backrefs to v8.2.1 by @renovate[bot] in [#2163](https://github.com/nicholas-fedor/shoutrrr/pull/2163)
- Update emqx/emqx:latest docker digest to 54778db by @renovate[bot] in [#2162](https://github.com/nicholas-fedor/shoutrrr/pull/2162)
- Update matrixdotorg/synapse:latest docker digest to c6b5dba by @renovate[bot] in [#2156](https://github.com/nicholas-fedor/shoutrrr/pull/2156)
- Update peter-evans/create-pull-request action to v8.1.3 by @renovate[bot] in [#2150](https://github.com/nicholas-fedor/shoutrrr/pull/2150)
- Update go toolchain directive to v1.27.4 by @renovate[bot] in [#2149](https://github.com/nicholas-fedor/shoutrrr/pull/2149)
- Update ghcr.io/home-assistant/home-assistant:stable docker digest to 6785d1e by @renovate[bot] in [#2117](https://github.com/nicholas-fedor/shoutrrr/pull/2117)
- Update module golang.org/x/term to v0.48.0 by @renovate[bot] in [#2109](https://github.com/nicholas-fedor/shoutrrr/pull/2109)
- Update module golang.org/x/sys to v0.50.0 by @renovate[bot] in [#2108](https://github.com/nicholas-fedor/shoutrrr/pull/2108)
- Update module golang.org/x/mod to v0.43.0 by @renovate[bot] in [#2103](https://github.com/nicholas-fedor/shoutrrr/pull/2103)
- Update module golang.org/x/text to v0.44.0 by @renovate[bot] in [#2104](https://github.com/nicholas-fedor/shoutrrr/pull/2104)
- Update module golang.org/x/oauth2 to v0.38.0 by @renovate[bot] in [#2096](https://github.com/nicholas-fedor/shoutrrr/pull/2096)
- Update module golang.org/x/sync to v0.25.0 by @renovate[bot] in [#2095](https://github.com/nicholas-fedor/shoutrrr/pull/2095)
- Update dependency mkdocs-git-revision-date-localized-plugin to v1.7.0 by @renovate[bot] in [#2093](https://github.com/nicholas-fedor/shoutrrr/pull/2093)
- Update peter-evans/create-pull-request action to v8.1.2 by @renovate[bot] in [#2092](https://github.com/nicholas-fedor/shoutrrr/pull/2092)
- Update dependency pymdown-extensions to v13 by @renovate[bot] in [#2091](https://github.com/nicholas-fedor/shoutrrr/pull/2091)
- Update alpine:3.24.4 docker digest to f59abe6 by @renovate[bot] in [#2090](https://github.com/nicholas-fedor/shoutrrr/pull/2090)
- Update axllent/mailpit docker tag to v1.33.1 by @renovate[bot] in [#2089](https://github.com/nicholas-fedor/shoutrrr/pull/2089)
- Update dependency mkdocs-material to v9.8.1 by @renovate[bot] in [#2088](https://github.com/nicholas-fedor/shoutrrr/pull/2088)
- Update step-security/harden-runner action to v2.22.4 by @renovate[bot] in [#2086](https://github.com/nicholas-fedor/shoutrrr/pull/2086)
- Update dependency click to v8.5.1 by @renovate[bot] in [#2085](https://github.com/nicholas-fedor/shoutrrr/pull/2085)
- Update module github.com/spf13/pflag to v1.1.0 by @renovate[bot] in [#2083](https://github.com/nicholas-fedor/shoutrrr/pull/2083)
- Update alpine:3.24.4 docker digest to 93b41ef by @renovate[bot] in [#2082](https://github.com/nicholas-fedor/shoutrrr/pull/2082)
- Update dependency markdown to v3.11.3 by @renovate[bot] in [#2080](https://github.com/nicholas-fedor/shoutrrr/pull/2080)
- Update alpine docker tag to v3.24.4 by @renovate[bot] in [#2079](https://github.com/nicholas-fedor/shoutrrr/pull/2079)
- Update dependency watchdog to v7.1.0 by @renovate[bot] in [#2076](https://github.com/nicholas-fedor/shoutrrr/pull/2076)
- Update docker/login-action action to v4.8.0 by @renovate[bot] in [#2077](https://github.com/nicholas-fedor/shoutrrr/pull/2077)
- Update sigstore/cosign-installer action to v4.1.3 by @renovate[bot] in [#2072](https://github.com/nicholas-fedor/shoutrrr/pull/2072)
- Update github/codeql-action action to v4.39.3 by @renovate[bot] in [#2071](https://github.com/nicholas-fedor/shoutrrr/pull/2071)
- Update dependency platformdirs to v4.14.5 by @renovate[bot] in [#2069](https://github.com/nicholas-fedor/shoutrrr/pull/2069)
- Update ghcr.io/home-assistant/home-assistant:stable docker digest to c6c1ca9 by @renovate[bot] in [#2068](https://github.com/nicholas-fedor/shoutrrr/pull/2068)
- Update dependency platformdirs to v4.14.4 by @renovate[bot] in [#2056](https://github.com/nicholas-fedor/shoutrrr/pull/2056)
- Update binwiederhier/ntfy:latest docker digest to 1875ddc by @renovate[bot] in [#2050](https://github.com/nicholas-fedor/shoutrrr/pull/2050)

## [0.23.0] - 2026-11-03

### Added

- Retry rate-limited requests after the homeserver's wait by @nicholas-fedor in [#1974](https://github.com/nicholas-fedor/shoutrrr/pull/1974)
- Add skiptlsverify and warn about http Bot API URLs by @nicholas-fedor in [#1968](https://github.com/nicholas-fedor/shoutrrr/pull/1968)
- Add skiptlsverify for servers with unverifiable certificates by @nicholas-fedor in [#1966](https://github.com/nicholas-fedor/shoutrrr/pull/1966)
- Add skiptlsverify for homeservers with unverifiable certificates by @nicholas-fedor in [#1962](https://github.com/nicholas-fedor/shoutrrr/pull/1962)
- Add skiptlsverify to Mattermost and Generic by @nicholas-fedor in [#1961](https://github.com/nicholas-fedor/shoutrrr/pull/1961)
- Add disabletls and skiptlsverify for self-hosted servers by @nicholas-fedor in [#1941](https://github.com/nicholas-fedor/shoutrrr/pull/1941)
- Add skiptlsverify for servers with unverifiable certificates by @nicholas-fedor in [#1937](https://github.com/nicholas-fedor/shoutrrr/pull/1937)
- Log every service message at a level by @nicholas-fedor in [#1923](https://github.com/nicholas-fedor/shoutrrr/pull/1923)
- Log leveled records through log/slog by @nicholas-fedor in [#1921](https://github.com/nicholas-fedor/shoutrrr/pull/1921)
- Bring the remaining services under the service rules by @nicholas-fedor in [#1863](https://github.com/nicholas-fedor/shoutrrr/pull/1863)
- Bring the chat services under the service rules by @nicholas-fedor in [#1861](https://github.com/nicholas-fedor/shoutrrr/pull/1861)
- Bring Twilio and Telegram under the service rules by @nicholas-fedor in [#1859](https://github.com/nicholas-fedor/shoutrrr/pull/1859)
- Bring Rocket.Chat and Pushover under the service rules by @nicholas-fedor in [#1857](https://github.com/nicholas-fedor/shoutrrr/pull/1857)
- Bring Bark under the service rules by @nicholas-fedor in [#1853](https://github.com/nicholas-fedor/shoutrrr/pull/1853)
- Bring Discord and Zulip under the service rules by @nicholas-fedor in [#1851](https://github.com/nicholas-fedor/shoutrrr/pull/1851)
- Bring SMTP and XMPP under the service rules by @nicholas-fedor in [#1843](https://github.com/nicholas-fedor/shoutrrr/pull/1843)
- Bring Signal and Home Assistant under the service rules by @nicholas-fedor in [#1841](https://github.com/nicholas-fedor/shoutrrr/pull/1841)
- Add SendContext and follow the service rules by @nicholas-fedor in [#1837](https://github.com/nicholas-fedor/shoutrrr/pull/1837)
- Add the skiptlsverify key and follow the service rules by @nicholas-fedor in [#1835](https://github.com/nicholas-fedor/shoutrrr/pull/1835)
- Add the skiptlsverify key and follow the service rules by @nicholas-fedor in [#1833](https://github.com/nicholas-fedor/shoutrrr/pull/1833)
- Support deprecated config keys and fields by @nicholas-fedor in [#1827](https://github.com/nicholas-fedor/shoutrrr/pull/1827)
- Refresh OAuth2 access tokens from a refresh token by @nicholas-fedor in [#1809](https://github.com/nicholas-fedor/shoutrrr/pull/1809)
- Send a message timestamp by @nicholas-fedor in [#1803](https://github.com/nicholas-fedor/shoutrrr/pull/1803)
- Send through a configurable Bot API server by @nicholas-fedor in [#1801](https://github.com/nicholas-fedor/shoutrrr/pull/1801)
- Map the message level to Gotify, Signalgrid, Opsgenie, and PagerDuty severity by @nicholas-fedor in [#1799](https://github.com/nicholas-fedor/shoutrrr/pull/1799)
- Map the message level to ntfy, Pushover, and Discord severity by @nicholas-fedor in [#1795](https://github.com/nicholas-fedor/shoutrrr/pull/1795)
- Mask secrets in the URLs that send and generate print by @nicholas-fedor in [#1787](https://github.com/nicholas-fedor/shoutrrr/pull/1787)
- Mask sensitive values in verify output by @nicholas-fedor in [#1783](https://github.com/nicholas-fedor/shoutrrr/pull/1783)

### Fixed

- Keep Twilio and Lark requests on their webhook path by @nicholas-fedor in [#2041](https://github.com/nicholas-fedor/shoutrrr/pull/2041)
- Check every config field before a send by @nicholas-fedor in [#2035](https://github.com/nicholas-fedor/shoutrrr/pull/2035)
- Fail IFTTT and Discord sends that deliver nothing by @nicholas-fedor in [#2031](https://github.com/nicholas-fedor/shoutrrr/pull/2031)
- Fail a send that reaches no joined room by @nicholas-fedor in [#2029](https://github.com/nicholas-fedor/shoutrrr/pull/2029)
- Reject a login reply without an access token by @nicholas-fedor in [#2027](https://github.com/nicholas-fedor/shoutrrr/pull/2027)
- Send an access token only to the account that owns it by @nicholas-fedor in [#2023](https://github.com/nicholas-fedor/shoutrrr/pull/2023)
- Check MQTT and SMTP configs before dialing by @nicholas-fedor in [#2021](https://github.com/nicholas-fedor/shoutrrr/pull/2021)
- Check HTTP service configs before any request by @nicholas-fedor in [#2019](https://github.com/nicholas-fedor/shoutrrr/pull/2019)
- Check chat service configs before any request by @nicholas-fedor in [#2017](https://github.com/nicholas-fedor/shoutrrr/pull/2017)
- Check each send's config before any request by @nicholas-fedor in [#2013](https://github.com/nicholas-fedor/shoutrrr/pull/2013)
- Reject unknown send params in Google Chat and check every service by @nicholas-fedor in [#2011](https://github.com/nicholas-fedor/shoutrrr/pull/2011)
- Resolve and check each send's config once by @nicholas-fedor in [#1994](https://github.com/nicholas-fedor/shoutrrr/pull/1994)
- Validate the docs placeholder URL like any other service URL by @nicholas-fedor in [#1992](https://github.com/nicholas-fedor/shoutrrr/pull/1992)
- Check the webhook ID and token when the URL is read by @nicholas-fedor in [#1988](https://github.com/nicholas-fedor/shoutrrr/pull/1988)
- Fall back to the 429 body's retry_after by @nicholas-fedor in [#1984](https://github.com/nicholas-fedor/shoutrrr/pull/1984)
- Send webhooks to Discord API v10 by @nicholas-fedor in [#1982](https://github.com/nicholas-fedor/shoutrrr/pull/1982)
- Read Retry-After the same way in Discord and Matrix by @nicholas-fedor in [#1976](https://github.com/nicholas-fedor/shoutrrr/pull/1976)
- Reject send params that are neither config keys nor payload params by @nicholas-fedor in [#1955](https://github.com/nicholas-fedor/shoutrrr/pull/1955)
- Build Lark, IFTTT, and Join payloads from the send's config by @nicholas-fedor in [#1949](https://github.com/nicholas-fedor/shoutrrr/pull/1949)
- Reject a config key given in two spellings by @nicholas-fedor in [#1943](https://github.com/nicholas-fedor/shoutrrr/pull/1943)
- Report a service timeout only when its budget runs out by @nicholas-fedor in [#1931](https://github.com/nicholas-fedor/shoutrrr/pull/1931)
- Give each target of a send its share of the time by @nicholas-fedor in [#1929](https://github.com/nicholas-fedor/shoutrrr/pull/1929)
- Stop a send when its context is canceled by @nicholas-fedor in [#1927](https://github.com/nicholas-fedor/shoutrrr/pull/1927)
- Authorize through a loopback redirect with PKCE by @nicholas-fedor in [#1905](https://github.com/nicholas-fedor/shoutrrr/pull/1905)
- Reject service URLs that end in an empty fragment by @nicholas-fedor in [#1899](https://github.com/nicholas-fedor/shoutrrr/pull/1899)
- Fail requests through a nil injected client instead of panicking by @nicholas-fedor in [#1895](https://github.com/nicholas-fedor/shoutrrr/pull/1895)
- Treat fields without a default as defaulting to their zero value by @nicholas-fedor in [#1893](https://github.com/nicholas-fedor/shoutrrr/pull/1893)
- Let EnableColor and DisableColor decide every method's output by @nicholas-fedor in [#1891](https://github.com/nicholas-fedor/shoutrrr/pull/1891)
- Write to standard output when the config or its writer is nil by @nicholas-fedor in [#1889](https://github.com/nicholas-fedor/shoutrrr/pull/1889)
- Join and leave rooms without mellium's muc client by @nicholas-fedor in [#1883](https://github.com/nicholas-fedor/shoutrrr/pull/1883)
- Stop logging unknown URL parts to the global logger by @nicholas-fedor in [#1877](https://github.com/nicholas-fedor/shoutrrr/pull/1877)
- Check Lark and WeCom messages against the documented size limits by @nicholas-fedor in [#1875](https://github.com/nicholas-fedor/shoutrrr/pull/1875)
- Apply the disabletls send param to each send by @nicholas-fedor in [#1873](https://github.com/nicholas-fedor/shoutrrr/pull/1873)
- Apply only config keys from send params by @nicholas-fedor in [#1871](https://github.com/nicholas-fedor/shoutrrr/pull/1871)
- Return an error instead of panicking before Initialize by @nicholas-fedor in [#1865](https://github.com/nicholas-fedor/shoutrrr/pull/1865)
- Let a scheme param override the stored scheme by @nicholas-fedor in [#1855](https://github.com/nicholas-fedor/shoutrrr/pull/1855)
- Harden scheme lookup, channel ID parsing, and message partitioning by @nicholas-fedor in [#1791](https://github.com/nicholas-fedor/shoutrrr/pull/1791)
- Cap response body reads at 1 MiB by @nicholas-fedor in [#1781](https://github.com/nicholas-fedor/shoutrrr/pull/1781)
- Reject topics with wildcards or a null character by @nicholas-fedor in [#1755](https://github.com/nicholas-fedor/shoutrrr/pull/1755)
- Reject service urls with a malformed query by @nicholas-fedor in [#1741](https://github.com/nicholas-fedor/shoutrrr/pull/1741)
- Clear slice and map keys set from an empty value by @nicholas-fedor in [#1735](https://github.com/nicholas-fedor/shoutrrr/pull/1735)
- Keep host credentials exact in ifttt, signalgrid, and pushbullet by @nicholas-fedor in [#1733](https://github.com/nicholas-fedor/shoutrrr/pull/1733)

### Performance

- Derive each send's budget from its resolved config by @nicholas-fedor in [#2004](https://github.com/nicholas-fedor/shoutrrr/pull/2004)
- Compile the patterns that compiled on every call once by @nicholas-fedor in [#2000](https://github.com/nicholas-fedor/shoutrrr/pull/2000)
- Build each webhook request once per send by @nicholas-fedor in [#1996](https://github.com/nicholas-fedor/shoutrrr/pull/1996)
- Send a pre-encoded body for room joins by @nicholas-fedor in [#1978](https://github.com/nicholas-fedor/shoutrrr/pull/1978)
- Check repeated connection warnings with atomic flags by @nicholas-fedor in [#1970](https://github.com/nicholas-fedor/shoutrrr/pull/1970)
- Log attributes without boxing them by @nicholas-fedor in [#1959](https://github.com/nicholas-fedor/shoutrrr/pull/1959)
- Skip the caller lookup when nothing will be logged by @nicholas-fedor in [#1953](https://github.com/nicholas-fedor/shoutrrr/pull/1953)

### Changed

- Remove the unused UserDialog.QueryInt by @nicholas-fedor in [#2002](https://github.com/nicholas-fedor/shoutrrr/pull/2002)
- Render service docs without initializing the service by @nicholas-fedor in [#1986](https://github.com/nicholas-fedor/shoutrrr/pull/1986)
- Send every API request through one method by @nicholas-fedor in [#1972](https://github.com/nicholas-fedor/shoutrrr/pull/1972)
- Decide whether a priority was set through the config resolver by @nicholas-fedor in [#1951](https://github.com/nicholas-fedor/shoutrrr/pull/1951)
- Let the config resolver decide which send params set the config by @nicholas-fedor in [#1947](https://github.com/nicholas-fedor/shoutrrr/pull/1947)
- Check skiptlsverify in the positive form when choosing a client by @nicholas-fedor in [#1939](https://github.com/nicholas-fedor/shoutrrr/pull/1939)
- Keep only the JSON options the services need by @nicholas-fedor in [#1935](https://github.com/nicholas-fedor/shoutrrr/pull/1935)
- Read flag environment variables without Viper by @nicholas-fedor in [#1933](https://github.com/nicholas-fedor/shoutrrr/pull/1933)
- Share one loop for the requests of a send by @nicholas-fedor in [#1925](https://github.com/nicholas-fedor/shoutrrr/pull/1925)
- Share one color config across the colorizers by @nicholas-fedor in [#1919](https://github.com/nicholas-fedor/shoutrrr/pull/1919)
- Add shared TLS, insecure client, and send budget helpers by @nicholas-fedor in [#1829](https://github.com/nicholas-fedor/shoutrrr/pull/1829)
- Hold the HTTP clients of four services in the shared holder by @nicholas-fedor in [#1825](https://github.com/nicholas-fedor/shoutrrr/pull/1825)
- Hold the HTTP clients of five services in the shared holder by @nicholas-fedor in [#1821](https://github.com/nicholas-fedor/shoutrrr/pull/1821)
- Hold HTTP clients in a shared holder by @nicholas-fedor in [#1815](https://github.com/nicholas-fedor/shoutrrr/pull/1815)
- Move json encoding to encoding/json/v2 by @nicholas-fedor in [#1777](https://github.com/nicholas-fedor/shoutrrr/pull/1777)
- Replace any with concrete types in slack and lark by @nicholas-fedor in [#1775](https://github.com/nicholas-fedor/shoutrrr/pull/1775)

### Documentation

- Name SMTP's recipient loop as an exception to sequential.Send by @nicholas-fedor in [#1957](https://github.com/nicholas-fedor/shoutrrr/pull/1957)
- Document every declaration in pkg/types, MQTT, XMPP, and Logger by @nicholas-fedor in [#1867](https://github.com/nicholas-fedor/shoutrrr/pull/1867)
- Document every declaration in five HTTP services by @nicholas-fedor in [#1847](https://github.com/nicholas-fedor/shoutrrr/pull/1847)
- Document every declaration in five HTTP services by @nicholas-fedor in [#1823](https://github.com/nicholas-fedor/shoutrrr/pull/1823)
- Document every declaration in six HTTP services by @nicholas-fedor in [#1817](https://github.com/nicholas-fedor/shoutrrr/pull/1817)
- Document every declaration in nine HTTP services by @nicholas-fedor in [#1813](https://github.com/nicholas-fedor/shoutrrr/pull/1813)

### Tests

- Run the skip-verify checks on every service with skiptlsverify by @nicholas-fedor in [#1945](https://github.com/nicholas-fedor/shoutrrr/pull/1945)
- Publish the e2e server on the port NTFY_PORT names by @nicholas-fedor in [#1917](https://github.com/nicholas-fedor/shoutrrr/pull/1917)
- Exempt the e2e stack's gateway from ntfy's request limits by @nicholas-fedor in [#1915](https://github.com/nicholas-fedor/shoutrrr/pull/1915)
- Wait for the e2e stack's accounts and rooms before running tests by @nicholas-fedor in [#1911](https://github.com/nicholas-fedor/shoutrrr/pull/1911)
- Compare TLS settings instead of deep-comparing the default config by @nicholas-fedor in [#1879](https://github.com/nicholas-fedor/shoutrrr/pull/1879)
- Check services against a shared service standard by @nicholas-fedor in [#1831](https://github.com/nicholas-fedor/shoutrrr/pull/1831)
- Fix the js and wasm tests and run them in ci by @nicholas-fedor in [#1773](https://github.com/nicholas-fedor/shoutrrr/pull/1773)
- Add an smtp suite against mailpit by @nicholas-fedor in [#1763](https://github.com/nicholas-fedor/shoutrrr/pull/1763)
- Fix the xmpp stack setup and check the room password by @nicholas-fedor in [#1759](https://github.com/nicholas-fedor/shoutrrr/pull/1759)
- Migrate the remaining e2e suites to testify and drop ginkgo by @nicholas-fedor in [#1751](https://github.com/nicholas-fedor/shoutrrr/pull/1751)
- Migrate the mqtt and matrix suites to testify by @nicholas-fedor in [#1749](https://github.com/nicholas-fedor/shoutrrr/pull/1749)
- Migrate the ntfy, home assistant, and xmpp suites to testify by @nicholas-fedor in [#1745](https://github.com/nicholas-fedor/shoutrrr/pull/1745)
- Add benchmarks for the router, message splitting, config formatting, and redaction by @nicholas-fedor in [#1743](https://github.com/nicholas-fedor/shoutrrr/pull/1743)

### Chores

- Update dependency backrefs to v8.2 by @renovate[bot] in [#2043](https://github.com/nicholas-fedor/shoutrrr/pull/2043)
- Update github/codeql-action action to v4.39.2 by @renovate[bot] in [#2042](https://github.com/nicholas-fedor/shoutrrr/pull/2042)
- Update matrixdotorg/synapse:latest docker digest to 1909bcc by @renovate[bot] in [#2038](https://github.com/nicholas-fedor/shoutrrr/pull/2038)
- Update binwiederhier/ntfy:latest docker digest to a1dde1f by @renovate[bot] in [#2037](https://github.com/nicholas-fedor/shoutrrr/pull/2037)
- Update binwiederhier/ntfy:latest docker digest to 3176f6f by @renovate[bot] in [#2033](https://github.com/nicholas-fedor/shoutrrr/pull/2033)
- Update dependency mkdocs-git-revision-date-localized-plugin to v1.6.3 by @renovate[bot] in [#2025](https://github.com/nicholas-fedor/shoutrrr/pull/2025)
- Update dependency platformdirs to v4.14.3 by @renovate[bot] in [#2015](https://github.com/nicholas-fedor/shoutrrr/pull/2015)
- Update dependency python-dateutil to v4 by @renovate[bot] in [#2009](https://github.com/nicholas-fedor/shoutrrr/pull/2009)
- Update module go.yaml.in/yaml/v3 to v3.0.6 by @renovate[bot] in [#2006](https://github.com/nicholas-fedor/shoutrrr/pull/2006)
- Update binwiederhier/ntfy:latest docker digest to fb48c41 by @renovate[bot] in [#2005](https://github.com/nicholas-fedor/shoutrrr/pull/2005)
- Update dependency platformdirs to v4.14.2 by @renovate[bot] in [#1998](https://github.com/nicholas-fedor/shoutrrr/pull/1998)
- Update dependency watchdog to v7 by @renovate[bot] in [#1990](https://github.com/nicholas-fedor/shoutrrr/pull/1990)
- Update axllent/mailpit docker tag to v1.33.0 by @renovate[bot] in [#1980](https://github.com/nicholas-fedor/shoutrrr/pull/1980)
- Update binwiederhier/ntfy:latest docker digest to 6f0c9ab by @renovate[bot] in [#1963](https://github.com/nicholas-fedor/shoutrrr/pull/1963)
- Update matrixdotorg/synapse:latest docker digest to 3c29007 by @renovate[bot] in [#1912](https://github.com/nicholas-fedor/shoutrrr/pull/1912)
- Update dependency platformdirs to v4.14.0 by @renovate[bot] in [#1913](https://github.com/nicholas-fedor/shoutrrr/pull/1913)
- Update dependency tzdata to v2026.6 by @renovate[bot] in [#1908](https://github.com/nicholas-fedor/shoutrrr/pull/1908)
- Update dependency platformdirs to v4.13.7 by @renovate[bot] in [#1907](https://github.com/nicholas-fedor/shoutrrr/pull/1907)
- Update module golang.org/x/net to v0.62.0 by @renovate[bot] in [#1902](https://github.com/nicholas-fedor/shoutrrr/pull/1902)
- Update step-security/harden-runner action to v2.22.3 by @renovate[bot] in [#1901](https://github.com/nicholas-fedor/shoutrrr/pull/1901)
- Update matrixdotorg/synapse:latest docker digest to beaa16f by @renovate[bot] in [#1897](https://github.com/nicholas-fedor/shoutrrr/pull/1897)
- Update dependency platformdirs to v4.13.6 by @renovate[bot] in [#1887](https://github.com/nicholas-fedor/shoutrrr/pull/1887)
- Update dependency python to v3.15.2 by @renovate[bot] in [#1884](https://github.com/nicholas-fedor/shoutrrr/pull/1884)
- Update dependency mkdocs-git-revision-date-localized-plugin to v1.6.2 by @renovate[bot] in [#1881](https://github.com/nicholas-fedor/shoutrrr/pull/1881)
- Update dependency mkdocs-git-revision-date-localized-plugin to v1.6.1 by @renovate[bot] in [#1868](https://github.com/nicholas-fedor/shoutrrr/pull/1868)
- Update ghcr.io/home-assistant/home-assistant:stable docker digest to 23f4dfb by @renovate[bot] in [#1848](https://github.com/nicholas-fedor/shoutrrr/pull/1848)
- Update binwiederhier/ntfy:latest docker digest to 901e145 by @renovate[bot] in [#1845](https://github.com/nicholas-fedor/shoutrrr/pull/1845)
- Update dependency mkdocs-material to v9.8.0 by @renovate[bot] in [#1839](https://github.com/nicholas-fedor/shoutrrr/pull/1839)
- Update matrixdotorg/synapse:latest docker digest to 390f5e6 by @renovate[bot] in [#1819](https://github.com/nicholas-fedor/shoutrrr/pull/1819)
- Update securego/gosec action to v2.30.0 by @renovate[bot] in [#1811](https://github.com/nicholas-fedor/shoutrrr/pull/1811)
- Update ghcr.io/home-assistant/home-assistant:stable docker digest to 407b89c by @renovate[bot] in [#1810](https://github.com/nicholas-fedor/shoutrrr/pull/1810)
- Update dependency certifi to v2026.10.23 by @renovate[bot] in [#1805](https://github.com/nicholas-fedor/shoutrrr/pull/1805)
- Update docker/login-action action to v4.7.0 by @renovate[bot] in [#1806](https://github.com/nicholas-fedor/shoutrrr/pull/1806)
- Update alpine:3.24.3 docker digest to be26560 by @renovate[bot] in [#1797](https://github.com/nicholas-fedor/shoutrrr/pull/1797)
- Regenerate mocks with mockery 3.8.1 by @nicholas-fedor in [#1793](https://github.com/nicholas-fedor/shoutrrr/pull/1793)
- Update binwiederhier/ntfy:latest docker digest to 29bc952 by @renovate[bot] in [#1789](https://github.com/nicholas-fedor/shoutrrr/pull/1789)
- Update binwiederhier/ntfy:latest docker digest to 98e6ba3 by @renovate[bot] in [#1785](https://github.com/nicholas-fedor/shoutrrr/pull/1785)
- Update axllent/mailpit docker tag to v1.32.0 by @renovate[bot] in [#1779](https://github.com/nicholas-fedor/shoutrrr/pull/1779)
- Clear the existing lint findings by @nicholas-fedor in [#1771](https://github.com/nicholas-fedor/shoutrrr/pull/1771)
- Update matrixdotorg/synapse:latest docker digest to dd7d1d1 by @renovate[bot] in [#1769](https://github.com/nicholas-fedor/shoutrrr/pull/1769)
- Order struct fields with betteralign by @nicholas-fedor in [#1767](https://github.com/nicholas-fedor/shoutrrr/pull/1767)
- Update emqx/emqx:latest docker digest to 1351164 by @renovate[bot] in [#1764](https://github.com/nicholas-fedor/shoutrrr/pull/1764)
- Update alpine:3.24.3 docker digest to b341357 by @renovate[bot] in [#1761](https://github.com/nicholas-fedor/shoutrrr/pull/1761)
- Regenerate the docs lock file for python-dateutil 3 by @nicholas-fedor in [#1757](https://github.com/nicholas-fedor/shoutrrr/pull/1757)
- Update module github.com/rogpeppe/go-internal to v1.16.0 by @renovate[bot] in [#1753](https://github.com/nicholas-fedor/shoutrrr/pull/1753)
- Update actions/setup-python action to v7.1.0 by @renovate[bot] in [#1747](https://github.com/nicholas-fedor/shoutrrr/pull/1747)
- Update dependency python-dateutil to v3 by @renovate[bot] in [#1738](https://github.com/nicholas-fedor/shoutrrr/pull/1738)
- Update alpine docker tag to v3.24.3 by @renovate[bot] in [#1737](https://github.com/nicholas-fedor/shoutrrr/pull/1737)

## [0.22.1] - 2026-10-21

### Fixed

- Match the docs dummy url exactly in xmpp and mqtt by @nicholas-fedor in [#1731](https://github.com/nicholas-fedor/shoutrrr/pull/1731)
- Keep host escapes in redacted request urls by @nicholas-fedor in [#1729](https://github.com/nicholas-fedor/shoutrrr/pull/1729)
- Keep the username and channel in the config url by @nicholas-fedor in [#1727](https://github.com/nicholas-fedor/shoutrrr/pull/1727)
- Validate source and recipients from the url query by @nicholas-fedor in [#1723](https://github.com/nicholas-fedor/shoutrrr/pull/1723)
- Validate the token when reading the service url by @nicholas-fedor in [#1717](https://github.com/nicholas-fedor/shoutrrr/pull/1717)
- Reject empty webhook tokens in the service url by @nicholas-fedor in [#1715](https://github.com/nicholas-fedor/shoutrrr/pull/1715)
- Default or reject a missing host in service urls by @nicholas-fedor in [#1713](https://github.com/nicholas-fedor/shoutrrr/pull/1713)
- Validate topic names and reject empty path segments by @nicholas-fedor in [#1711](https://github.com/nicholas-fedor/shoutrrr/pull/1711)
- Support ipv6 hosts in services that connect to their host by @nicholas-fedor in [#1709](https://github.com/nicholas-fedor/shoutrrr/pull/1709)
- Skip validation only for the docs dummy url by @nicholas-fedor in [#1707](https://github.com/nicholas-fedor/shoutrrr/pull/1707)
- Validate the api key and port and default the host by @nicholas-fedor in [#1705](https://github.com/nicholas-fedor/shoutrrr/pull/1705)
- Reject entities without an identifier by @nicholas-fedor in [#1703](https://github.com/nicholas-fedor/shoutrrr/pull/1703)
- Require the key and token and default the host by @nicholas-fedor in [#1701](https://github.com/nicholas-fedor/shoutrrr/pull/1701)
- Keep acronyms and digits in custom header keys by @nicholas-fedor in [#1699](https://github.com/nicholas-fedor/shoutrrr/pull/1699)
- Send each mention as its own list entry by @nicholas-fedor in [#1697](https://github.com/nicholas-fedor/shoutrrr/pull/1697)
- Validate the webhook key from every source by @nicholas-fedor in [#1694](https://github.com/nicholas-fedor/shoutrrr/pull/1694)
- Keep a topic's leading slash in the config url by @nicholas-fedor in [#1692](https://github.com/nicholas-fedor/shoutrrr/pull/1692)
- Accept a password without a username by @nicholas-fedor in [#1690](https://github.com/nicholas-fedor/shoutrrr/pull/1690)
- Keep rich sends within discord's embed limits by @nicholas-fedor in [#1683](https://github.com/nicholas-fedor/shoutrrr/pull/1683)
- Report rejected qos 1 publishes as PublishError by @nicholas-fedor in [#1681](https://github.com/nicholas-fedor/shoutrrr/pull/1681)
- Send every rich item and stop waiting after the last retry by @nicholas-fedor in [#1679](https://github.com/nicholas-fedor/shoutrrr/pull/1679)
- Stop adding a slash after the path in markdown url examples by @nicholas-fedor in [#1668](https://github.com/nicholas-fedor/shoutrrr/pull/1668)
- Read hex prefixes, colons in map values, and enum aliases in any case by @nicholas-fedor in [#1667](https://github.com/nicholas-fedor/shoutrrr/pull/1667)
- Correct the failure messages for details and test setup by @nicholas-fedor in [#1656](https://github.com/nicholas-fedor/shoutrrr/pull/1656)
- Fold header lines at whitespace within rfc line limits by @nicholas-fedor in [#1650](https://github.com/nicholas-fedor/shoutrrr/pull/1650)
- Trim spaces around each address before restoring plus tags by @nicholas-fedor in [#1648](https://github.com/nicholas-fedor/shoutrrr/pull/1648)
- Apply the tls send params to the send by @nicholas-fedor in [#1640](https://github.com/nicholas-fedor/shoutrrr/pull/1640)
- Leave defaults out of service URLs however their tags are spelled by @nicholas-fedor in [#1638](https://github.com/nicholas-fedor/shoutrrr/pull/1638)
- Send priority only when set and stop sending the date by @nicholas-fedor in [#1632](https://github.com/nicholas-fedor/shoutrrr/pull/1632)
- Send direct message user ids as numbers and count characters by @nicholas-fedor in [#1627](https://github.com/nicholas-fedor/shoutrrr/pull/1627)
- Read send results and report failed recipients by @nicholas-fedor in [#1619](https://github.com/nicholas-fedor/shoutrrr/pull/1619)
- Accept named escalation and schedule responders by @nicholas-fedor in [#1603](https://github.com/nicholas-fedor/shoutrrr/pull/1603)
- Send details and contexts in the events api v2 format by @nicholas-fedor in [#1601](https://github.com/nicholas-fedor/shoutrrr/pull/1601)
- Apply the default host and port from the url by @nicholas-fedor in [#1599](https://github.com/nicholas-fedor/shoutrrr/pull/1599)
- Send the title in the titlevalue field by @nicholas-fedor in [#1588](https://github.com/nicholas-fedor/shoutrrr/pull/1588)
- Omit empty notify targets by @nicholas-fedor in [#1586](https://github.com/nicholas-fedor/shoutrrr/pull/1586)
- Accept username and channel send params by @nicholas-fedor in [#1577](https://github.com/nicholas-fedor/shoutrrr/pull/1577)
- Redact service urls from request building errors by @nicholas-fedor in [#1571](https://github.com/nicholas-fedor/shoutrrr/pull/1571)

### Tests

- Add fuzz targets for parsing, redaction, and config round trips by @nicholas-fedor in [#1685](https://github.com/nicholas-fedor/shoutrrr/pull/1685)
- Move all integration tests into their packages by @nicholas-fedor in [#1675](https://github.com/nicholas-fedor/shoutrrr/pull/1675)
- Move the e2e logger into testing/e2e and remove the unused test helpers by @nicholas-fedor in [#1670](https://github.com/nicholas-fedor/shoutrrr/pull/1670)
- Migrate the format renderer tests from ginkgo to testify by @nicholas-fedor in [#1664](https://github.com/nicholas-fedor/shoutrrr/pull/1664)
- Migrate the format core tests from ginkgo to testify by @nicholas-fedor in [#1658](https://github.com/nicholas-fedor/shoutrrr/pull/1658)
- Migrate the slack tests from ginkgo to testify by @nicholas-fedor in [#1654](https://github.com/nicholas-fedor/shoutrrr/pull/1654)
- Migrate the services and standard tests from ginkgo to testify by @nicholas-fedor in [#1652](https://github.com/nicholas-fedor/shoutrrr/pull/1652)
- Migrate the smtp protocol tests from ginkgo to testify by @nicholas-fedor in [#1644](https://github.com/nicholas-fedor/shoutrrr/pull/1644)
- Migrate the smtp config and auth tests from ginkgo to testify by @nicholas-fedor in [#1642](https://github.com/nicholas-fedor/shoutrrr/pull/1642)
- Migrate the ntfy tests from ginkgo to testify by @nicholas-fedor in [#1634](https://github.com/nicholas-fedor/shoutrrr/pull/1634)
- Migrate the gotify tests from ginkgo to testify by @nicholas-fedor in [#1630](https://github.com/nicholas-fedor/shoutrrr/pull/1630)
- Migrate the zulip tests from ginkgo to testify by @nicholas-fedor in [#1623](https://github.com/nicholas-fedor/shoutrrr/pull/1623)
- Migrate the signal tests from ginkgo to testify by @nicholas-fedor in [#1617](https://github.com/nicholas-fedor/shoutrrr/pull/1617)
- Migrate the notifiarr tests from ginkgo to testify by @nicholas-fedor in [#1615](https://github.com/nicholas-fedor/shoutrrr/pull/1615)
- Migrate the xmpp tests from ginkgo to testify by @nicholas-fedor in [#1613](https://github.com/nicholas-fedor/shoutrrr/pull/1613)
- Migrate the twilio tests from ginkgo to testify by @nicholas-fedor in [#1607](https://github.com/nicholas-fedor/shoutrrr/pull/1607)
- Migrate the incident and specialized service tests to testify by @nicholas-fedor in [#1596](https://github.com/nicholas-fedor/shoutrrr/pull/1596)
- Migrate the push service tests from ginkgo to testify by @nicholas-fedor in [#1578](https://github.com/nicholas-fedor/shoutrrr/pull/1578)
- Migrate the chat webhook service tests from ginkgo to testify by @nicholas-fedor in [#1566](https://github.com/nicholas-fedor/shoutrrr/pull/1566)
- Migrate the discord tests from ginkgo to testify by @nicholas-fedor in [#1564](https://github.com/nicholas-fedor/shoutrrr/pull/1564)
- Migrate the matrix tests from ginkgo to testify by @nicholas-fedor in [#1562](https://github.com/nicholas-fedor/shoutrrr/pull/1562)
- Migrate the mqtt tests from ginkgo to testify by @nicholas-fedor in [#1558](https://github.com/nicholas-fedor/shoutrrr/pull/1558)
- Migrate the telegram tests from ginkgo to testify by @nicholas-fedor in [#1556](https://github.com/nicholas-fedor/shoutrrr/pull/1556)
- Migrate the failure tests from ginkgo to testify by @nicholas-fedor in [#1554](https://github.com/nicholas-fedor/shoutrrr/pull/1554)
- Migrate the router suite from ginkgo to testify by @nicholas-fedor in [#1552](https://github.com/nicholas-fedor/shoutrrr/pull/1552)

### Build

- Pin verspec's inversion dependency in the docs lock file by @nicholas-fedor in [#1550](https://github.com/nicholas-fedor/shoutrrr/pull/1550)

### Continuous Integration

- Remove the commit lint workflow by @nicholas-fedor in [#1580](https://github.com/nicholas-fedor/shoutrrr/pull/1580)

### Chores

- Update nicholas-fedor/govulncheck-action action to v1.1.2 by @renovate[bot] in [#1725](https://github.com/nicholas-fedor/shoutrrr/pull/1725)
- Update github/codeql-action action to v4.39.1 by @renovate[bot] in [#1720](https://github.com/nicholas-fedor/shoutrrr/pull/1720)
- Update dependency python to v3.15.1 by @renovate[bot] in [#1719](https://github.com/nicholas-fedor/shoutrrr/pull/1719)
- Update go toolchain directive to v1.27.3 by @renovate[bot] in [#1688](https://github.com/nicholas-fedor/shoutrrr/pull/1688)
- Update dependency certifi to v2026.10.19 by @renovate[bot] in [#1687](https://github.com/nicholas-fedor/shoutrrr/pull/1687)
- Update dependency markdown to v3.11.2 by @renovate[bot] in [#1677](https://github.com/nicholas-fedor/shoutrrr/pull/1677)
- Update emqx/emqx:latest docker digest to 96dd9ea by @renovate[bot] in [#1671](https://github.com/nicholas-fedor/shoutrrr/pull/1671)
- Update step-security/harden-runner action to v2.22.2 by @renovate[bot] in [#1672](https://github.com/nicholas-fedor/shoutrrr/pull/1672)
- Update dependency platformdirs to v4.13.5 by @renovate[bot] in [#1665](https://github.com/nicholas-fedor/shoutrrr/pull/1665)
- Update dependency certifi to v2026.10.18 by @renovate[bot] in [#1661](https://github.com/nicholas-fedor/shoutrrr/pull/1661)
- Update binwiederhier/ntfy:latest docker digest to 59250e1 by @renovate[bot] in [#1660](https://github.com/nicholas-fedor/shoutrrr/pull/1660)
- Update dependency platformdirs to v4.13.4 by @renovate[bot] in [#1646](https://github.com/nicholas-fedor/shoutrrr/pull/1646)
- Update binwiederhier/ntfy:latest docker digest to 91bb7fa by @renovate[bot] in [#1636](https://github.com/nicholas-fedor/shoutrrr/pull/1636)
- Update ghcr.io/home-assistant/home-assistant:stable docker digest to 33afb06 by @renovate[bot] in [#1628](https://github.com/nicholas-fedor/shoutrrr/pull/1628)
- Update github.com/google/pprof digest to 1facf8f by @renovate[bot] in [#1624](https://github.com/nicholas-fedor/shoutrrr/pull/1624)
- Update emqx/emqx:latest docker digest to a2dc773 by @renovate[bot] in [#1621](https://github.com/nicholas-fedor/shoutrrr/pull/1621)
- Update dependency platformdirs to v4.13.3 by @renovate[bot] in [#1611](https://github.com/nicholas-fedor/shoutrrr/pull/1611)
- Update dependency platformdirs to v4.13.2 by @renovate[bot] in [#1609](https://github.com/nicholas-fedor/shoutrrr/pull/1609)
- Update dependency platformdirs to v4.13.1 by @renovate[bot] in [#1605](https://github.com/nicholas-fedor/shoutrrr/pull/1605)
- Update binwiederhier/ntfy:latest docker digest to 803b2aa by @renovate[bot] in [#1597](https://github.com/nicholas-fedor/shoutrrr/pull/1597)
- Update dependency inversion to v1.0.1 by @renovate[bot] in [#1592](https://github.com/nicholas-fedor/shoutrrr/pull/1592)
- Update dependency verspec to v0.2.1 by @renovate[bot] in [#1593](https://github.com/nicholas-fedor/shoutrrr/pull/1593)
- Update github/codeql-action action to v4.39.0 by @renovate[bot] in [#1590](https://github.com/nicholas-fedor/shoutrrr/pull/1590)
- Migrate from make to task by @nicholas-fedor in [#1582](https://github.com/nicholas-fedor/shoutrrr/pull/1582)
- Update dependency pymdown-extensions to v12.3 by @renovate[bot] in [#1583](https://github.com/nicholas-fedor/shoutrrr/pull/1583)
- Update module github.com/stretchr/objx to v0.8.0 by @renovate[bot] in [#1574](https://github.com/nicholas-fedor/shoutrrr/pull/1574)
- Update dependency gitpython to v3.2.1 by @renovate[bot] in [#1573](https://github.com/nicholas-fedor/shoutrrr/pull/1573)
- Update matrixdotorg/synapse:latest docker digest to 97665cd by @renovate[bot] in [#1569](https://github.com/nicholas-fedor/shoutrrr/pull/1569)
- Update github.com/google/pprof digest to c3b4e57 by @renovate[bot] in [#1568](https://github.com/nicholas-fedor/shoutrrr/pull/1568)
- Update dependency markdown to v3.11.1 by @renovate[bot] in [#1560](https://github.com/nicholas-fedor/shoutrrr/pull/1560)

## [0.22.0] - 2026-10-13

### Added

- Add context-aware sends to the remaining services by @nicholas-fedor in [#1516](https://github.com/nicholas-fedor/shoutrrr/pull/1516)
- Add context-aware sends to the chat webhook services by @nicholas-fedor in [#1512](https://github.com/nicholas-fedor/shoutrrr/pull/1512)
- Add context-aware sends to the push services by @nicholas-fedor in [#1510](https://github.com/nicholas-fedor/shoutrrr/pull/1510)
- Add context-aware sends to json client services by @nicholas-fedor in [#1469](https://github.com/nicholas-fedor/shoutrrr/pull/1469)
- Add context-aware sends and closing to the router and root API by @nicholas-fedor in [#1464](https://github.com/nicholas-fedor/shoutrrr/pull/1464)

### Fixed

- Send the icon without requiring a title by @nicholas-fedor in [#1525](https://github.com/nicholas-fedor/shoutrrr/pull/1525)
- Restore the default client when a nil *http.Client is set by @nicholas-fedor in [#1518](https://github.com/nicholas-fedor/shoutrrr/pull/1518)
- Close services after sending so MQTT disconnects cleanly by @nicholas-fedor in [#1508](https://github.com/nicholas-fedor/shoutrrr/pull/1508)
- Read every flag from the environment and stop prompts at end of input by @nicholas-fedor in [#1481](https://github.com/nicholas-fedor/shoutrrr/pull/1481)
- Honor proxy environment variables in default http clients by @nicholas-fedor in [#1479](https://github.com/nicholas-fedor/shoutrrr/pull/1479)
- Match the capability interfaces the router dispatches on by @nicholas-fedor in [#1459](https://github.com/nicholas-fedor/shoutrrr/pull/1459)
- Apply send params to a per-send config copy by @nicholas-fedor in [#1455](https://github.com/nicholas-fedor/shoutrrr/pull/1455)
- Keep connections open between sends and close them when idle by @nicholas-fedor in [#1451](https://github.com/nicholas-fedor/shoutrrr/pull/1451)
- Log in on first send instead of during initialize by @nicholas-fedor in [#1447](https://github.com/nicholas-fedor/shoutrrr/pull/1447)
- Report failed requests instead of success by @nicholas-fedor in [#1445](https://github.com/nicholas-fedor/shoutrrr/pull/1445)
- Keep http client injection safe and authenticated by @nicholas-fedor in [#1443](https://github.com/nicholas-fedor/shoutrrr/pull/1443)
- Redact credentials from service errors and logs by @nicholas-fedor in [#1441](https://github.com/nicholas-fedor/shoutrrr/pull/1441)
- Redact service urls from errors by @nicholas-fedor in [#1432](https://github.com/nicholas-fedor/shoutrrr/pull/1432)
- Accept reserved params that a service does not declare by @nicholas-fedor in [#1430](https://github.com/nicholas-fedor/shoutrrr/pull/1430)
- Count the title toward each batch's embed limit by @nicholas-fedor in [#1428](https://github.com/nicholas-fedor/shoutrrr/pull/1428)
- Keep lines intact when batching messages by @nicholas-fedor in [#1426](https://github.com/nicholas-fedor/shoutrrr/pull/1426)
- Return send errors in url order by @nicholas-fedor in [#1424](https://github.com/nicholas-fedor/shoutrrr/pull/1424)
- Stop custom url panic and url leaks by @nicholas-fedor in [#1422](https://github.com/nicholas-fedor/shoutrrr/pull/1422)

### Documentation

- Fix drift in the readme, docker, service, and package docs by @nicholas-fedor in [#1520](https://github.com/nicholas-fedor/shoutrrr/pull/1520)
- Document SendContext for per-send params by @nicholas-fedor in [#1487](https://github.com/nicholas-fedor/shoutrrr/pull/1487)

### Tests

- Stop unit tests from sending dns queries by @nicholas-fedor in [#1466](https://github.com/nicholas-fedor/shoutrrr/pull/1466)
- Type generator input before starting generate by @nicholas-fedor in [#1457](https://github.com/nicholas-fedor/shoutrrr/pull/1457)
- Add cross-service contract suite by @nicholas-fedor in [#1418](https://github.com/nicholas-fedor/shoutrrr/pull/1418)
- Fix data races and run tests with the race detector by @nicholas-fedor in [#1416](https://github.com/nicholas-fedor/shoutrrr/pull/1416)

### Continuous Integration

- Skip commit lint on changelog-only pull requests by @nicholas-fedor in [#1514](https://github.com/nicholas-fedor/shoutrrr/pull/1514)
- Add timeouts, PR concurrency, and module and release config checks by @nicholas-fedor in [#1501](https://github.com/nicholas-fedor/shoutrrr/pull/1501)
- Keep the write token out of the docs build by @nicholas-fedor in [#1489](https://github.com/nicholas-fedor/shoutrrr/pull/1489)
- Fix bot merges and group entries by commit type by @nicholas-fedor in [#1468](https://github.com/nicholas-fedor/shoutrrr/pull/1468)

### Chores

- Update module github.com/stretchr/objx to v0.7.0 by @renovate[bot] in [#1547](https://github.com/nicholas-fedor/shoutrrr/pull/1547)
- Update goreleaser/goreleaser-action action to v7.3.0 by @renovate[bot] in [#1546](https://github.com/nicholas-fedor/shoutrrr/pull/1546)
- Update dependency verspec to v0.2.0 by @renovate[bot] in [#1545](https://github.com/nicholas-fedor/shoutrrr/pull/1545)
- Update nicholas-fedor/govulncheck-action action to v1.1.1 by @renovate[bot] in [#1544](https://github.com/nicholas-fedor/shoutrrr/pull/1544)
- Update github.com/google/pprof digest to 2af12c3 by @renovate[bot] in [#1541](https://github.com/nicholas-fedor/shoutrrr/pull/1541)
- Update binwiederhier/ntfy:latest docker digest to 8563a39 by @renovate[bot] in [#1540](https://github.com/nicholas-fedor/shoutrrr/pull/1540)
- Lock file maintenance by @renovate[bot] in [#1536](https://github.com/nicholas-fedor/shoutrrr/pull/1536)
- Update ossf/scorecard-action action to v2.5.0 by @renovate[bot] in [#1537](https://github.com/nicholas-fedor/shoutrrr/pull/1537)
- Update module golang.org/x/tools to v0.52.0 by @renovate[bot] in [#1534](https://github.com/nicholas-fedor/shoutrrr/pull/1534)
- Update dependency python to v3.15.0 by @renovate[bot] in [#1532](https://github.com/nicholas-fedor/shoutrrr/pull/1532)
- Update dependency platformdirs to v4.13.0 by @renovate[bot] in [#1531](https://github.com/nicholas-fedor/shoutrrr/pull/1531)
- Update ghcr.io/home-assistant/home-assistant:stable docker digest to 130241f by @renovate[bot] in [#1529](https://github.com/nicholas-fedor/shoutrrr/pull/1529)
- Let go fix migrate the remaining deprecated constructors by @nicholas-fedor in [#1527](https://github.com/nicholas-fedor/shoutrrr/pull/1527)
- Update dependency pymdown-extensions to v12.2 by @renovate[bot] in [#1523](https://github.com/nicholas-fedor/shoutrrr/pull/1523)
- Update dependency backrefs to v8.1 by @renovate[bot] in [#1522](https://github.com/nicholas-fedor/shoutrrr/pull/1522)
- Update module github.com/onsi/ginkgo/v2 to v2.33.1 by @renovate[bot] in [#1505](https://github.com/nicholas-fedor/shoutrrr/pull/1505)
- Update module golang.org/x/mod to v0.42.0 by @renovate[bot] in [#1506](https://github.com/nicholas-fedor/shoutrrr/pull/1506)
- Update module golang.org/x/net to v0.61.0 by @renovate[bot] in [#1502](https://github.com/nicholas-fedor/shoutrrr/pull/1502)
- Update module golang.org/x/crypto to v0.58.0 by @renovate[bot] in [#1499](https://github.com/nicholas-fedor/shoutrrr/pull/1499)
- Fail on fixable issues and resolve the tag formatter conflict by @nicholas-fedor in [#1495](https://github.com/nicholas-fedor/shoutrrr/pull/1495)
- Update actions/download-artifact action to v8.0.2 by @renovate[bot] in [#1496](https://github.com/nicholas-fedor/shoutrrr/pull/1496)
- Update module golang.org/x/term to v0.47.0 by @renovate[bot] in [#1491](https://github.com/nicholas-fedor/shoutrrr/pull/1491)
- Update module golang.org/x/text to v0.43.0 by @renovate[bot] in [#1490](https://github.com/nicholas-fedor/shoutrrr/pull/1490)
- Update module golang.org/x/sys to v0.49.0 by @renovate[bot] in [#1483](https://github.com/nicholas-fedor/shoutrrr/pull/1483)
- Update module golang.org/x/sync to v0.24.0 by @renovate[bot] in [#1482](https://github.com/nicholas-fedor/shoutrrr/pull/1482)
- Update nicholas-fedor/actionlint-action action to v1.0.19 by @renovate[bot] in [#1477](https://github.com/nicholas-fedor/shoutrrr/pull/1477)
- Remove the codacy and circleci integrations by @nicholas-fedor in [#1475](https://github.com/nicholas-fedor/shoutrrr/pull/1475)
- Update nicholas-fedor/govulncheck-action action to v1.1.0 by @renovate[bot] in [#1472](https://github.com/nicholas-fedor/shoutrrr/pull/1472)
- Update nicholas-fedor/govulncheck-action action to v1.0.6 by @renovate[bot] in [#1470](https://github.com/nicholas-fedor/shoutrrr/pull/1470)
- Add go.sum checksums for golang.org/x/net v0.60.0 by @nicholas-fedor in [#1462](https://github.com/nicholas-fedor/shoutrrr/pull/1462)
- Update module golang.org/x/net to v0.60.0 by @renovate[bot] in [#1460](https://github.com/nicholas-fedor/shoutrrr/pull/1460)
- Update go toolchain directive to v1.27.2 by @renovate[bot] in [#1453](https://github.com/nicholas-fedor/shoutrrr/pull/1453)
- Update github/codeql-action action to v4.38.3 by @renovate[bot] in [#1449](https://github.com/nicholas-fedor/shoutrrr/pull/1449)
- Update step-security/harden-runner action to v2.22.1 by @renovate[bot] in [#1439](https://github.com/nicholas-fedor/shoutrrr/pull/1439)
- Update github.com/google/pprof digest to 7bae8d8 by @renovate[bot] in [#1438](https://github.com/nicholas-fedor/shoutrrr/pull/1438)
- Update ghcr.io/home-assistant/home-assistant:stable docker digest to 1b64d38 by @renovate[bot] in [#1435](https://github.com/nicholas-fedor/shoutrrr/pull/1435)
- Update actions/upload-artifact action to v7.0.2 by @renovate[bot] in [#1434](https://github.com/nicholas-fedor/shoutrrr/pull/1434)
- Update binwiederhier/ntfy:latest docker digest to 4c599cf by @renovate[bot] in [#1433](https://github.com/nicholas-fedor/shoutrrr/pull/1433)
- Update github.com/google/pprof digest to d99a617 by @renovate[bot] in [#1420](https://github.com/nicholas-fedor/shoutrrr/pull/1420)
- Update module github.com/mattn/go-colorable to v0.1.16 by @renovate[bot] in [#1414](https://github.com/nicholas-fedor/shoutrrr/pull/1414)

## [0.21.2] - 2026-10-06

### Added

- Add auth token parameter by @acul021 in [#1387](https://github.com/nicholas-fedor/shoutrrr/pull/1387)

### Fixed

- Use each service's send budget when Timeout is unset by @nicholas-fedor in [#1374](https://github.com/nicholas-fedor/shoutrrr/pull/1374)

### Build

- Use the commit date for archive mtime by @nicholas-fedor in [#1378](https://github.com/nicholas-fedor/shoutrrr/pull/1378)

### Chores

- Lock file maintenance by @renovate[bot] in [#1408](https://github.com/nicholas-fedor/shoutrrr/pull/1408)
- Update step-security/harden-runner action to v2.22.0 by @renovate[bot] in [#1410](https://github.com/nicholas-fedor/shoutrrr/pull/1410)
- Update github.com/google/pprof digest to 639476b by @renovate[bot] in [#1409](https://github.com/nicholas-fedor/shoutrrr/pull/1409)
- Update github.com/google/pprof digest to ebaad5f by @renovate[bot] in [#1406](https://github.com/nicholas-fedor/shoutrrr/pull/1406)
- Update module golang.org/x/tools to v0.51.0 by @renovate[bot] in [#1405](https://github.com/nicholas-fedor/shoutrrr/pull/1405)
- Update anchore/sbom-action action to v0.24.3 by @renovate[bot] in [#1403](https://github.com/nicholas-fedor/shoutrrr/pull/1403)
- Update github.com/google/pprof digest to 77d3b59 by @renovate[bot] in [#1401](https://github.com/nicholas-fedor/shoutrrr/pull/1401)
- Update dependency python to v3.14.8 by @renovate[bot] in [#1399](https://github.com/nicholas-fedor/shoutrrr/pull/1399)
- Update github.com/google/pprof digest to 60bf690 by @renovate[bot] in [#1398](https://github.com/nicholas-fedor/shoutrrr/pull/1398)
- Update matrixdotorg/synapse:latest docker digest to abeb932 by @renovate[bot] in [#1396](https://github.com/nicholas-fedor/shoutrrr/pull/1396)
- Update ghcr.io/processone/ejabberd docker tag to v26.09 by @renovate[bot] in [#1395](https://github.com/nicholas-fedor/shoutrrr/pull/1395)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.52 by @renovate[bot] in [#1393](https://github.com/nicholas-fedor/shoutrrr/pull/1393)
- Lock file maintenance by @renovate[bot] in [#1391](https://github.com/nicholas-fedor/shoutrrr/pull/1391)
- Update ghcr.io/home-assistant/home-assistant:stable docker digest to 3e6710a by @renovate[bot] in [#1389](https://github.com/nicholas-fedor/shoutrrr/pull/1389)
- Update github.com/google/pprof digest to aaccee0 by @renovate[bot] in [#1385](https://github.com/nicholas-fedor/shoutrrr/pull/1385)
- Update module github.com/onsi/gomega to v1.44.0 by @renovate[bot] in [#1384](https://github.com/nicholas-fedor/shoutrrr/pull/1384)
- Update module cloud.google.com/go/compute/metadata to v0.10.0 by @renovate[bot] in [#1381](https://github.com/nicholas-fedor/shoutrrr/pull/1381)
- Update github/codeql-action action to v4.38.2 by @renovate[bot] in [#1380](https://github.com/nicholas-fedor/shoutrrr/pull/1380)
- Update commitlint monorepo to v21.2.3 by @renovate[bot] in [#1376](https://github.com/nicholas-fedor/shoutrrr/pull/1376)
- Lock file maintenance by @renovate[bot] in [#1345](https://github.com/nicholas-fedor/shoutrrr/pull/1345)
- Update orhun/git-cliff-action action to v4.9.1 by @renovate[bot] in [#1373](https://github.com/nicholas-fedor/shoutrrr/pull/1373)
- Update github/codeql-action action to v4.38.1 by @renovate[bot] in [#1372](https://github.com/nicholas-fedor/shoutrrr/pull/1372)
- Update ghcr.io/home-assistant/home-assistant:stable docker digest to d892268 by @renovate[bot] in [#1370](https://github.com/nicholas-fedor/shoutrrr/pull/1370)
- Update alpine:3.24.2 docker digest to 294b683 by @renovate[bot] in [#1369](https://github.com/nicholas-fedor/shoutrrr/pull/1369)
- Update module github.com/onsi/ginkgo/v2 to v2.33.0 by @renovate[bot] in [#1367](https://github.com/nicholas-fedor/shoutrrr/pull/1367)
- Update alpine:3.24.2 docker digest to 31b6477 by @renovate[bot] in [#1366](https://github.com/nicholas-fedor/shoutrrr/pull/1366)
- Update module github.com/onsi/gomega to v1.43.1 by @renovate[bot] in [#1363](https://github.com/nicholas-fedor/shoutrrr/pull/1363)
- Update alpine docker tag to v3.24.2 by @renovate[bot] in [#1362](https://github.com/nicholas-fedor/shoutrrr/pull/1362)
- Update module cloud.google.com/go/compute/metadata to v0.9.1 by @renovate[bot] in [#1359](https://github.com/nicholas-fedor/shoutrrr/pull/1359)
- Update emqx/emqx:latest docker digest to 5ecbf93 by @renovate[bot] in [#1358](https://github.com/nicholas-fedor/shoutrrr/pull/1358)
- Update codecov/codecov-action action to v7.1.1 by @renovate[bot] in [#1356](https://github.com/nicholas-fedor/shoutrrr/pull/1356)
- Update docker/setup-buildx-action action to v4.4.1 by @renovate[bot] in [#1354](https://github.com/nicholas-fedor/shoutrrr/pull/1354)
- Update matrixdotorg/synapse:latest docker digest to 7155ddc by @renovate[bot] in [#1353](https://github.com/nicholas-fedor/shoutrrr/pull/1353)
- Update docker/setup-qemu-action action to v4.4.0 by @renovate[bot] in [#1351](https://github.com/nicholas-fedor/shoutrrr/pull/1351)
- Update docker/setup-buildx-action action to v4.4.0 by @renovate[bot] in [#1350](https://github.com/nicholas-fedor/shoutrrr/pull/1350)

### New Contributors

- @acul021 made their first contribution in [#1387](https://github.com/nicholas-fedor/shoutrrr/pull/1387)

## [0.21.0] - 2026-09-15

### Added

- Add XMPP notification support by @nicholas-fedor in [#1346](https://github.com/nicholas-fedor/shoutrrr/pull/1346)
- Overhaul Signal notification service by @nicholas-fedor in [#1344](https://github.com/nicholas-fedor/shoutrrr/pull/1344)

### Chores

- Update codecov/codecov-action action to v7.1.0 by @renovate[bot] in [#1348](https://github.com/nicholas-fedor/shoutrrr/pull/1348)
- Update ghcr.io/home-assistant/home-assistant:stable docker digest to a1bc133 by @renovate[bot] in [#1342](https://github.com/nicholas-fedor/shoutrrr/pull/1342)
- Update github/codeql-action action to v4.38.0 by @renovate[bot] in [#1340](https://github.com/nicholas-fedor/shoutrrr/pull/1340)
- Update module github.com/onsi/ginkgo/v2 to v2.32.2 by @renovate[bot] in [#1338](https://github.com/nicholas-fedor/shoutrrr/pull/1338)
- Update module golang.org/x/tools to v0.50.0 by @renovate[bot] in [#1337](https://github.com/nicholas-fedor/shoutrrr/pull/1337)
- Update module golang.org/x/net to v0.59.0 by @renovate[bot] in [#1336](https://github.com/nicholas-fedor/shoutrrr/pull/1336)
- Update module golang.org/x/oauth2 to v0.37.0 by @renovate[bot] in [#1334](https://github.com/nicholas-fedor/shoutrrr/pull/1334)
- Update module golang.org/x/text to v0.42.0 by @renovate[bot] in [#1333](https://github.com/nicholas-fedor/shoutrrr/pull/1333)
- Update module golang.org/x/sync to v0.23.0 by @renovate[bot] in [#1330](https://github.com/nicholas-fedor/shoutrrr/pull/1330)
- Update module golang.org/x/mod to v0.41.0 by @renovate[bot] in [#1329](https://github.com/nicholas-fedor/shoutrrr/pull/1329)

## [0.20.0] - 2026-09-08

### Added

- Add Home Assistant notification service by @nicholas-fedor in [#1328](https://github.com/nicholas-fedor/shoutrrr/pull/1328)
- Add support for injecting custom DialContext by @nicholas-fedor in [#1321](https://github.com/nicholas-fedor/shoutrrr/pull/1321)

### Chores

- Update nicholas-fedor/go-proxy-pull-action action to v1.1.51 by @renovate[bot] in [#1326](https://github.com/nicholas-fedor/shoutrrr/pull/1326)
- Lock file maintenance by @renovate[bot] in [#1323](https://github.com/nicholas-fedor/shoutrrr/pull/1323)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.50 by @renovate[bot] in [#1322](https://github.com/nicholas-fedor/shoutrrr/pull/1322)
- Update github.com/google/pprof digest to 6331bc6 by @renovate[bot] in [#1320](https://github.com/nicholas-fedor/shoutrrr/pull/1320)
- Update github.com/google/pprof digest to d6c3cb2 by @renovate[bot] in [#1318](https://github.com/nicholas-fedor/shoutrrr/pull/1318)
- Update emqx/emqx:latest docker digest to 3b6d9c0 by @renovate[bot] in [#1316](https://github.com/nicholas-fedor/shoutrrr/pull/1316)
- Update matrixdotorg/synapse:latest docker digest to 1231c84 by @renovate[bot] in [#1314](https://github.com/nicholas-fedor/shoutrrr/pull/1314)
- Update cimg/go docker tag to v1.27.1 by @renovate[bot] in [#1312](https://github.com/nicholas-fedor/shoutrrr/pull/1312)

## [0.19.0] - 2026-09-02

### Fixed

- Treat successful QUIT as already closed by @nicholas-fedor in [#1301](https://github.com/nicholas-fedor/shoutrrr/pull/1301)
- Apply send params to connection and headers by @JosephKav in [#1295](https://github.com/nicholas-fedor/shoutrrr/pull/1295)
- Parse and render time.Duration fields as durations by @JosephKav in [#1292](https://github.com/nicholas-fedor/shoutrrr/pull/1292)
- Stop wrapping raw html bodies in <pre> tags by @nicholas-fedor in [#1278](https://github.com/nicholas-fedor/shoutrrr/pull/1278)

### Changed

- Extract session and harden SMTP sends by @nicholas-fedor in [#1296](https://github.com/nicholas-fedor/shoutrrr/pull/1296)

### Documentation

- Add JosephKav as a contributor for code, and test by @allcontributors[bot] in [#1294](https://github.com/nicholas-fedor/shoutrrr/pull/1294)
- Document configuration options and examples by @nicholas-fedor in [#1282](https://github.com/nicholas-fedor/shoutrrr/pull/1282)

### Chores

- Lock file maintenance by @renovate[bot] in [#1290](https://github.com/nicholas-fedor/shoutrrr/pull/1290)
- Update minimum supported Go version to 1.27 by @nicholas-fedor in [#1309](https://github.com/nicholas-fedor/shoutrrr/pull/1309)
- Update github.com/google/pprof digest to ca85771 by @renovate[bot] in [#1306](https://github.com/nicholas-fedor/shoutrrr/pull/1306)
- Update cimg/go:1.27.0 docker digest to 6026c28 by @renovate[bot] in [#1305](https://github.com/nicholas-fedor/shoutrrr/pull/1305)
- Update go toolchain directive to v1.27.1 by @renovate[bot] in [#1303](https://github.com/nicholas-fedor/shoutrrr/pull/1303)
- Update docker/setup-qemu-action action to v4.3.0 by @renovate[bot] in [#1298](https://github.com/nicholas-fedor/shoutrrr/pull/1298)
- Update orhun/git-cliff-action action to v4.9.0 by @renovate[bot] in [#1299](https://github.com/nicholas-fedor/shoutrrr/pull/1299)
- Update step-security/harden-runner action to v2.21.1 by @renovate[bot] in [#1289](https://github.com/nicholas-fedor/shoutrrr/pull/1289)
- Update github.com/google/pprof digest to 4932ad3 by @renovate[bot] in [#1287](https://github.com/nicholas-fedor/shoutrrr/pull/1287)
- Update anchore/sbom-action action to v0.24.2 by @renovate[bot] in [#1286](https://github.com/nicholas-fedor/shoutrrr/pull/1286)
- Update anchore/sbom-action action to v0.24.1 by @renovate[bot] in [#1284](https://github.com/nicholas-fedor/shoutrrr/pull/1284)
- Update binwiederhier/ntfy:latest docker digest to 6ef4b81 by @renovate[bot] in [#1283](https://github.com/nicholas-fedor/shoutrrr/pull/1283)
- Update module github.com/onsi/gomega to v1.43.0 by @renovate[bot] in [#1280](https://github.com/nicholas-fedor/shoutrrr/pull/1280)
- Update github/codeql-action action to v4.37.9 by @renovate[bot] in [#1274](https://github.com/nicholas-fedor/shoutrrr/pull/1274)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.49 by @renovate[bot] in [#1275](https://github.com/nicholas-fedor/shoutrrr/pull/1275)
- Update securego/gosec action to v2.29.0 by @renovate[bot] in [#1272](https://github.com/nicholas-fedor/shoutrrr/pull/1272)

## [0.18.0] - 2026-08-26

### Added

- Add Signalgrid notification service by @signalgridco in [#1266](https://github.com/nicholas-fedor/shoutrrr/pull/1266)

### Documentation

- Add signalgridco as a contributor for code, and test by @allcontributors[bot] in [#1271](https://github.com/nicholas-fedor/shoutrrr/pull/1271)
- Add schnoellm as a contributor for code by @allcontributors[bot] in [#1265](https://github.com/nicholas-fedor/shoutrrr/pull/1265)

### Chores

- Update nicholas-fedor/go-proxy-pull-action action to v1.1.48 by @renovate[bot] in [#1268](https://github.com/nicholas-fedor/shoutrrr/pull/1268)
- Update github.com/google/pprof digest to 4d45320 by @renovate[bot] in [#1267](https://github.com/nicholas-fedor/shoutrrr/pull/1267)

### New Contributors

- @signalgridco made their first contribution in [#1266](https://github.com/nicholas-fedor/shoutrrr/pull/1266)

## [0.17.2] - 2026-08-25

### Fixed

- Encode non-ASCII Subject and From headers per RFC 2047 by @andig in [#1253](https://github.com/nicholas-fedor/shoutrrr/pull/1253)

### Documentation

- Add andig as a contributor for bug, and code by @allcontributors[bot] in [#1255](https://github.com/nicholas-fedor/shoutrrr/pull/1255)

### Chores

- Update cimg/go:1.27.0 docker digest to 4da2d4b by @renovate[bot] in [#1263](https://github.com/nicholas-fedor/shoutrrr/pull/1263)
- Lock file maintenance by @renovate[bot] in [#1259](https://github.com/nicholas-fedor/shoutrrr/pull/1259)
- Update github.com/google/pprof digest to 8a17677 by @renovate[bot] in [#1261](https://github.com/nicholas-fedor/shoutrrr/pull/1261)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.47 by @renovate[bot] in [#1258](https://github.com/nicholas-fedor/shoutrrr/pull/1258)
- Update golangci-lint configuration by @nicholas-fedor in [#1256](https://github.com/nicholas-fedor/shoutrrr/pull/1256)
- Update github/codeql-action action to v4.37.8 by @renovate[bot] in [#1250](https://github.com/nicholas-fedor/shoutrrr/pull/1250)
- Update emqx/emqx:latest docker digest to 4ba2e45 by @renovate[bot] in [#1249](https://github.com/nicholas-fedor/shoutrrr/pull/1249)
- Update cimg/go:1.27.0 docker digest to 91e576b by @renovate[bot] in [#1247](https://github.com/nicholas-fedor/shoutrrr/pull/1247)
- Update cimg/go docker tag to v1.27.0 by @renovate[bot] in [#1246](https://github.com/nicholas-fedor/shoutrrr/pull/1246)
- Update go toolchain directive to v1.27.0 by @renovate[bot] in [#1243](https://github.com/nicholas-fedor/shoutrrr/pull/1243)
- Update cimg/go docker tag to v1.26.7 by @renovate[bot] in [#1242](https://github.com/nicholas-fedor/shoutrrr/pull/1242)
- Update docker/setup-buildx-action action to v4.3.0 by @renovate[bot] in [#1240](https://github.com/nicholas-fedor/shoutrrr/pull/1240)
- Update module github.com/stretchr/testify to v1.12.1 by @renovate[bot] in [#1239](https://github.com/nicholas-fedor/shoutrrr/pull/1239)

### New Contributors

- @andig made their first contribution in [#1253](https://github.com/nicholas-fedor/shoutrrr/pull/1253)

## [0.17.1] - 2026-08-18

### Added

- Add end-to-end encryption support by @nicholas-fedor in [#1234](https://github.com/nicholas-fedor/shoutrrr/pull/1234)
- Add smtp AUTH LOGIN authentication method by @schnoellm in [#1185](https://github.com/nicholas-fedor/shoutrrr/pull/1185)

### Chores

- Lock file maintenance by @renovate[bot] in [#1230](https://github.com/nicholas-fedor/shoutrrr/pull/1230)
- Update matrixdotorg/synapse:latest docker digest to 18db676 by @renovate[bot] in [#1236](https://github.com/nicholas-fedor/shoutrrr/pull/1236)
- Update module github.com/stretchr/testify to v1.12.0 by @renovate[bot] in [#1233](https://github.com/nicholas-fedor/shoutrrr/pull/1233)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.46 by @renovate[bot] in [#1231](https://github.com/nicholas-fedor/shoutrrr/pull/1231)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.45 by @renovate[bot] in [#1228](https://github.com/nicholas-fedor/shoutrrr/pull/1228)
- Update commitlint monorepo to v21.2.2 by @renovate[bot] in [#1227](https://github.com/nicholas-fedor/shoutrrr/pull/1227)
- Update step-security/harden-runner action to v2.21.0 by @renovate[bot] in [#1225](https://github.com/nicholas-fedor/shoutrrr/pull/1225)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.44 by @renovate[bot] in [#1224](https://github.com/nicholas-fedor/shoutrrr/pull/1224)
- Update cimg/go docker tag to v1.26.6 by @renovate[bot] in [#1222](https://github.com/nicholas-fedor/shoutrrr/pull/1222)
- Update module golang.org/x/mod to v0.40.0 by @renovate[bot] in [#1220](https://github.com/nicholas-fedor/shoutrrr/pull/1220)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.43 by @renovate[bot] in [#1218](https://github.com/nicholas-fedor/shoutrrr/pull/1218)
- Update go toolchain directive to v1.26.6 by @renovate[bot] in [#1217](https://github.com/nicholas-fedor/shoutrrr/pull/1217)
- Update module golang.org/x/tools to v0.49.0 by @renovate[bot] in [#1216](https://github.com/nicholas-fedor/shoutrrr/pull/1216)
- Update github/codeql-action action to v4.37.7 by @renovate[bot] in [#1215](https://github.com/nicholas-fedor/shoutrrr/pull/1215)
- Update module golang.org/x/net to v0.58.0 by @renovate[bot] in [#1213](https://github.com/nicholas-fedor/shoutrrr/pull/1213)
- Lock file maintenance by @renovate[bot] in [#1200](https://github.com/nicholas-fedor/shoutrrr/pull/1200)
- Update module golang.org/x/text to v0.41.0 by @renovate[bot] in [#1211](https://github.com/nicholas-fedor/shoutrrr/pull/1211)
- Update module github.com/onsi/ginkgo/v2 to v2.32.1 by @renovate[bot] in [#1209](https://github.com/nicholas-fedor/shoutrrr/pull/1209)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.42 by @renovate[bot] in [#1208](https://github.com/nicholas-fedor/shoutrrr/pull/1208)
- Update module golang.org/x/mod to v0.39.0 by @renovate[bot] in [#1205](https://github.com/nicholas-fedor/shoutrrr/pull/1205)
- Update module google.golang.org/protobuf to v1.36.12 by @renovate[bot] in [#1204](https://github.com/nicholas-fedor/shoutrrr/pull/1204)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.41 by @renovate[bot] in [#1201](https://github.com/nicholas-fedor/shoutrrr/pull/1201)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.40 by @renovate[bot] in [#1198](https://github.com/nicholas-fedor/shoutrrr/pull/1198)
- Update actions/attest-build-provenance action to v4.2.2 by @renovate[bot] in [#1197](https://github.com/nicholas-fedor/shoutrrr/pull/1197)
- Update dependency python to v3.14.7 by @renovate[bot] in [#1195](https://github.com/nicholas-fedor/shoutrrr/pull/1195)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.39 by @renovate[bot] in [#1193](https://github.com/nicholas-fedor/shoutrrr/pull/1193)
- Update step-security/harden-runner action to v2.20.1 by @renovate[bot] in [#1191](https://github.com/nicholas-fedor/shoutrrr/pull/1191)
- Lock file maintenance by @renovate[bot] in [#1178](https://github.com/nicholas-fedor/shoutrrr/pull/1178)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.38 by @renovate[bot] in [#1188](https://github.com/nicholas-fedor/shoutrrr/pull/1188)

### New Contributors

- @schnoellm made their first contribution in [#1185](https://github.com/nicholas-fedor/shoutrrr/pull/1185)

## [0.17.0] - 2026-08-04

### Added

- Add markdown support by @nicholas-fedor in [#1172](https://github.com/nicholas-fedor/shoutrrr/pull/1172)
- Enhance router dispatch, error handling, and format conversion by @nicholas-fedor in [#1168](https://github.com/nicholas-fedor/shoutrrr/pull/1168)

### Fixed

- Preserve original service initialization error by @nicholas-fedor in [#1166](https://github.com/nicholas-fedor/shoutrrr/pull/1166)

### Chores

- Update matrixdotorg/synapse:latest docker digest to 39f47bc by @renovate[bot] in [#1186](https://github.com/nicholas-fedor/shoutrrr/pull/1186)
- Update github/codeql-action action to v4.37.6 by @renovate[bot] in [#1183](https://github.com/nicholas-fedor/shoutrrr/pull/1183)
- Update binwiederhier/ntfy:latest docker digest to f2419f4 by @renovate[bot] in [#1182](https://github.com/nicholas-fedor/shoutrrr/pull/1182)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.37 by @renovate[bot] in [#1181](https://github.com/nicholas-fedor/shoutrrr/pull/1181)
- Update github/codeql-action action to v4.37.5 by @renovate[bot] in [#1179](https://github.com/nicholas-fedor/shoutrrr/pull/1179)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.36 by @renovate[bot] in [#1177](https://github.com/nicholas-fedor/shoutrrr/pull/1177)
- Update github.com/google/pprof digest to ef3492d by @renovate[bot] in [#1175](https://github.com/nicholas-fedor/shoutrrr/pull/1175)
- Pin binwiederhier/ntfy docker tag to 081b53d by @renovate[bot] in [#1173](https://github.com/nicholas-fedor/shoutrrr/pull/1173)
- Update github.com/google/pprof digest to 5106ece by @renovate[bot] in [#1170](https://github.com/nicholas-fedor/shoutrrr/pull/1170)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.35 by @renovate[bot] in [#1163](https://github.com/nicholas-fedor/shoutrrr/pull/1163)
- Update github/codeql-action action to v4.37.4 by @renovate[bot] in [#1162](https://github.com/nicholas-fedor/shoutrrr/pull/1162)
- Update docker/login-action action to v4.6.0 by @renovate[bot] in [#1160](https://github.com/nicholas-fedor/shoutrrr/pull/1160)

## [0.16.3] - 2026-07-28

### Fixed

- Allow optional routing segments in webhook URL validation by @nicholas-fedor in [#1147](https://github.com/nicholas-fedor/shoutrrr/pull/1147)

### Documentation

- Update badges by @nicholas-fedor in [#1144](https://github.com/nicholas-fedor/shoutrrr/pull/1144)
- Add service deep-linking via query parameters by @nicholas-fedor in [#1142](https://github.com/nicholas-fedor/shoutrrr/pull/1142)

### Chores

- Lock file maintenance by @renovate[bot] in [#1150](https://github.com/nicholas-fedor/shoutrrr/pull/1150)
- Update matrixdotorg/synapse:latest docker digest to 6345789 by @renovate[bot] in [#1157](https://github.com/nicholas-fedor/shoutrrr/pull/1157)
- Update module github.com/jarcoal/httpmock to v1.4.2 by @renovate[bot] in [#1156](https://github.com/nicholas-fedor/shoutrrr/pull/1156)
- Update docker/login-action action to v4.5.2 by @renovate[bot] in [#1154](https://github.com/nicholas-fedor/shoutrrr/pull/1154)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.34 by @renovate[bot] in [#1152](https://github.com/nicholas-fedor/shoutrrr/pull/1152)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.33 by @renovate[bot] in [#1149](https://github.com/nicholas-fedor/shoutrrr/pull/1149)
- Update module go.yaml.in/yaml/v3 to v3.0.5 by @renovate[bot] in [#1146](https://github.com/nicholas-fedor/shoutrrr/pull/1146)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.32 by @renovate[bot] in [#1140](https://github.com/nicholas-fedor/shoutrrr/pull/1140)
- Update docker/login-action action to v4.5.1 by @renovate[bot] in [#1139](https://github.com/nicholas-fedor/shoutrrr/pull/1139)
- Update ossf/scorecard-action action to v2.4.4 by @renovate[bot] in [#1137](https://github.com/nicholas-fedor/shoutrrr/pull/1137)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.31 by @renovate[bot] in [#1136](https://github.com/nicholas-fedor/shoutrrr/pull/1136)
- Update docker/login-action action to v4.5.0 by @renovate[bot] in [#1134](https://github.com/nicholas-fedor/shoutrrr/pull/1134)
- Update module github.com/mattn/go-isatty to v0.0.24 by @renovate[bot] in [#1133](https://github.com/nicholas-fedor/shoutrrr/pull/1133)
- Update matrixdotorg/synapse:latest docker digest to 9b846e3 by @renovate[bot] in [#1129](https://github.com/nicholas-fedor/shoutrrr/pull/1129)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.30 by @renovate[bot] in [#1127](https://github.com/nicholas-fedor/shoutrrr/pull/1127)
- Update github/codeql-action action to v4.37.3 by @renovate[bot] in [#1125](https://github.com/nicholas-fedor/shoutrrr/pull/1125)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.29 by @renovate[bot] in [#1123](https://github.com/nicholas-fedor/shoutrrr/pull/1123)

## [0.16.2] - 2026-07-21

### Added

- Add support for injecting custom HTTP client by @nicholas-fedor in [#1064](https://github.com/nicholas-fedor/shoutrrr/pull/1064)

### Fixed

- Add Gotify v3 token format support by @nicholas-fedor in [#1119](https://github.com/nicholas-fedor/shoutrrr/pull/1119)

### Documentation

- Remove go report card badge by @nicholas-fedor in [#1104](https://github.com/nicholas-fedor/shoutrrr/pull/1104)
- Correct binary install commands for Linux and macOS by @nicholas-fedor in [#1056](https://github.com/nicholas-fedor/shoutrrr/pull/1056)
- Correct binary install commands for Linux and macOS by @nicholas-fedor in [#1054](https://github.com/nicholas-fedor/shoutrrr/pull/1054)
- Fix smtp port field error by @nicholas-fedor in [#1003](https://github.com/nicholas-fedor/shoutrrr/pull/1003)

### Continuous Integration

- Skip bot-generated commits by @nicholas-fedor in [#1121](https://github.com/nicholas-fedor/shoutrrr/pull/1121)

### Chores

- Lock file maintenance by @renovate[bot] in [#1047](https://github.com/nicholas-fedor/shoutrrr/pull/1047)
- Update matrixdotorg/synapse:latest docker digest to c0723d5 by @renovate[bot] in [#1116](https://github.com/nicholas-fedor/shoutrrr/pull/1116)
- Update github/codeql-action action to v4.37.2 by @renovate[bot] in [#1117](https://github.com/nicholas-fedor/shoutrrr/pull/1117)
- Update actions/setup-python action to v7 by @renovate[bot] in [#1107](https://github.com/nicholas-fedor/shoutrrr/pull/1107)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.28 by @renovate[bot] in [#1113](https://github.com/nicholas-fedor/shoutrrr/pull/1113)
- Update module github.com/go-logr/logr to v1.4.4 by @renovate[bot] in [#1111](https://github.com/nicholas-fedor/shoutrrr/pull/1111)
- Update actions/checkout action to v7.0.1 by @renovate[bot] in [#1110](https://github.com/nicholas-fedor/shoutrrr/pull/1110)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.27 by @renovate[bot] in [#1106](https://github.com/nicholas-fedor/shoutrrr/pull/1106)
- Update github/codeql-action action to v4.37.1 by @renovate[bot] in [#1101](https://github.com/nicholas-fedor/shoutrrr/pull/1101)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.26 by @renovate[bot] in [#1102](https://github.com/nicholas-fedor/shoutrrr/pull/1102)
- Update actions/setup-go action to v7 by @renovate[bot] in [#1096](https://github.com/nicholas-fedor/shoutrrr/pull/1096)
- Update module github.com/mattn/go-isatty to v0.0.23 by @renovate[bot] in [#1097](https://github.com/nicholas-fedor/shoutrrr/pull/1097)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.25 by @renovate[bot] in [#1098](https://github.com/nicholas-fedor/shoutrrr/pull/1098)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.24 by @renovate[bot] in [#1095](https://github.com/nicholas-fedor/shoutrrr/pull/1095)
- Update securego/gosec action to v2.28.0 by @renovate[bot] in [#1093](https://github.com/nicholas-fedor/shoutrrr/pull/1093)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.23 by @renovate[bot] in [#1091](https://github.com/nicholas-fedor/shoutrrr/pull/1091)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.21 by @renovate[bot] in [#1089](https://github.com/nicholas-fedor/shoutrrr/pull/1089)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.20 by @renovate[bot] in [#1087](https://github.com/nicholas-fedor/shoutrrr/pull/1087)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.19 by @renovate[bot] in [#1085](https://github.com/nicholas-fedor/shoutrrr/pull/1085)
- Update dependency @commitlint/cli to v21.2.1 by @renovate[bot] in [#1083](https://github.com/nicholas-fedor/shoutrrr/pull/1083)
- Update github.com/google/pprof digest to b9395ee by @renovate[bot] in [#1081](https://github.com/nicholas-fedor/shoutrrr/pull/1081)
- Update github.com/google/pprof digest to e2ebcbe by @renovate[bot] in [#1079](https://github.com/nicholas-fedor/shoutrrr/pull/1079)
- Update module golang.org/x/tools to v0.48.0 by @renovate[bot] in [#1077](https://github.com/nicholas-fedor/shoutrrr/pull/1077)
- Update module golang.org/x/net to v0.57.0 by @renovate[bot] in [#1074](https://github.com/nicholas-fedor/shoutrrr/pull/1074)
- Update module golang.org/x/mod to v0.38.0 by @renovate[bot] in [#1073](https://github.com/nicholas-fedor/shoutrrr/pull/1073)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.17 by @renovate[bot] in [#1071](https://github.com/nicholas-fedor/shoutrrr/pull/1071)
- Update cimg/go docker tag to v1.26.5 by @renovate[bot] in [#1070](https://github.com/nicholas-fedor/shoutrrr/pull/1070)
- Update module golang.org/x/sync to v0.22.0 by @renovate[bot] in [#1069](https://github.com/nicholas-fedor/shoutrrr/pull/1069)
- Update github/codeql-action action to v4.37.0 by @renovate[bot] in [#1068](https://github.com/nicholas-fedor/shoutrrr/pull/1068)
- Update go toolchain directive to v1.26.5 by @renovate[bot] in [#1065](https://github.com/nicholas-fedor/shoutrrr/pull/1065)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.16 by @renovate[bot] in [#1062](https://github.com/nicholas-fedor/shoutrrr/pull/1062)
- Update matrixdotorg/synapse:latest docker digest to 6882d26 by @renovate[bot] in [#1061](https://github.com/nicholas-fedor/shoutrrr/pull/1061)
- Update step-security/harden-runner action to v2.20.0 by @renovate[bot] in [#1059](https://github.com/nicholas-fedor/shoutrrr/pull/1059)
- Update module golang.org/x/text to v0.39.0 by @renovate[bot] in [#1051](https://github.com/nicholas-fedor/shoutrrr/pull/1051)
- Update cimg/go:1.26.4 docker digest to 66a357f by @renovate[bot] in [#1050](https://github.com/nicholas-fedor/shoutrrr/pull/1050)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.15 by @renovate[bot] in [#1046](https://github.com/nicholas-fedor/shoutrrr/pull/1046)
- Update module github.com/pelletier/go-toml/v2 to v2.4.3 by @renovate[bot] in [#1044](https://github.com/nicholas-fedor/shoutrrr/pull/1044)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.14 by @renovate[bot] in [#1041](https://github.com/nicholas-fedor/shoutrrr/pull/1041)
- Update nicholas-fedor/actionlint-action action to v1.0.18 by @renovate[bot] in [#1040](https://github.com/nicholas-fedor/shoutrrr/pull/1040)
- Update docker/login-action action to v4.4.0 by @renovate[bot] in [#1038](https://github.com/nicholas-fedor/shoutrrr/pull/1038)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.12 by @renovate[bot] in [#1037](https://github.com/nicholas-fedor/shoutrrr/pull/1037)
- Update commitlint monorepo to v21.2.0 by @renovate[bot] in [#1035](https://github.com/nicholas-fedor/shoutrrr/pull/1035)
- Update emqx/emqx:latest docker digest to 0ba2990 by @renovate[bot] in [#1033](https://github.com/nicholas-fedor/shoutrrr/pull/1033)
- Lock file maintenance by @renovate[bot] in [#1016](https://github.com/nicholas-fedor/shoutrrr/pull/1016)
- Update docker/setup-buildx-action action to v4.2.0 by @renovate[bot] in [#1030](https://github.com/nicholas-fedor/shoutrrr/pull/1030)
- Update docker/login-action action to v4.3.0 by @renovate[bot] in [#1029](https://github.com/nicholas-fedor/shoutrrr/pull/1029)
- Update emqx/emqx:latest docker digest to 0b27d6a by @renovate[bot] in [#1026](https://github.com/nicholas-fedor/shoutrrr/pull/1026)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.11 by @renovate[bot] in [#1027](https://github.com/nicholas-fedor/shoutrrr/pull/1027)
- Update nicholas-fedor/actionlint-action action to v1.0.16 by @renovate[bot] in [#1024](https://github.com/nicholas-fedor/shoutrrr/pull/1024)
- Update github/codeql-action action to v4.36.3 by @renovate[bot] in [#1023](https://github.com/nicholas-fedor/shoutrrr/pull/1023)
- Update docker/setup-qemu-action action to v4.2.0 by @renovate[bot] in [#1021](https://github.com/nicholas-fedor/shoutrrr/pull/1021)
- Update golangci/golangci-lint-action action to v9.3.0 by @renovate[bot] in [#1019](https://github.com/nicholas-fedor/shoutrrr/pull/1019)
- Update goreleaser/goreleaser-action action to v7.2.3 by @renovate[bot] in [#1017](https://github.com/nicholas-fedor/shoutrrr/pull/1017)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.10 by @renovate[bot] in [#1014](https://github.com/nicholas-fedor/shoutrrr/pull/1014)
- Update nicholas-fedor/actionlint-action action to v1.0.15 by @renovate[bot] in [#1013](https://github.com/nicholas-fedor/shoutrrr/pull/1013)
- Update commitlint monorepo to v21.1.0 by @renovate[bot] in [#1011](https://github.com/nicholas-fedor/shoutrrr/pull/1011)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.9 by @renovate[bot] in [#1010](https://github.com/nicholas-fedor/shoutrrr/pull/1010)
- Update actions/attest-build-provenance action to v4.1.1 by @renovate[bot] in [#1007](https://github.com/nicholas-fedor/shoutrrr/pull/1007)
- Update actions/cache action to v6.1.0 by @renovate[bot] in [#1008](https://github.com/nicholas-fedor/shoutrrr/pull/1008)
- Update module golang.org/x/tools to v0.47.0 by @renovate[bot] in [#1005](https://github.com/nicholas-fedor/shoutrrr/pull/1005)
- Lock file maintenance by @renovate[bot] in [#978](https://github.com/nicholas-fedor/shoutrrr/pull/978)
- Update nicholas-fedor/actionlint-action action to v1.0.14 by @renovate[bot] in [#1001](https://github.com/nicholas-fedor/shoutrrr/pull/1001)
- Update actions/setup-python action to v6.3.0 by @renovate[bot] in [#999](https://github.com/nicholas-fedor/shoutrrr/pull/999)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.8 by @renovate[bot] in [#998](https://github.com/nicholas-fedor/shoutrrr/pull/998)
- Update module github.com/pelletier/go-toml/v2 to v2.4.2 by @renovate[bot] in [#995](https://github.com/nicholas-fedor/shoutrrr/pull/995)
- Update actions/setup-go action to v6.5.0 by @renovate[bot] in [#996](https://github.com/nicholas-fedor/shoutrrr/pull/996)
- Update module github.com/onsi/gomega to v1.42.1 by @renovate[bot] in [#993](https://github.com/nicholas-fedor/shoutrrr/pull/993)
- Update actions/cache action to v6 by @renovate[bot] in [#990](https://github.com/nicholas-fedor/shoutrrr/pull/990)
- Update module github.com/onsi/ginkgo/v2 to v2.32.0 by @renovate[bot] in [#988](https://github.com/nicholas-fedor/shoutrrr/pull/988)
- Update nicholas-fedor/actionlint-action action to v1.0.13 by @renovate[bot] in [#986](https://github.com/nicholas-fedor/shoutrrr/pull/986)
- Update module github.com/pelletier/go-toml/v2 to v2.4.1 by @renovate[bot] in [#985](https://github.com/nicholas-fedor/shoutrrr/pull/985)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.7 by @renovate[bot] in [#983](https://github.com/nicholas-fedor/shoutrrr/pull/983)
- Update nicholas-fedor/actionlint-action action to v1.0.12 by @renovate[bot] in [#982](https://github.com/nicholas-fedor/shoutrrr/pull/982)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.5 by @renovate[bot] in [#980](https://github.com/nicholas-fedor/shoutrrr/pull/980)
- Update nicholas-fedor/actionlint-action action to v1.0.10 by @renovate[bot] in [#977](https://github.com/nicholas-fedor/shoutrrr/pull/977)
- Update actions/checkout action to v7 by @renovate[bot] in [#975](https://github.com/nicholas-fedor/shoutrrr/pull/975)
- Update module github.com/pelletier/go-toml/v2 to v2.4.0 by @renovate[bot] in [#973](https://github.com/nicholas-fedor/shoutrrr/pull/973)
- Update matrixdotorg/synapse:latest docker digest to da325af by @renovate[bot] in [#971](https://github.com/nicholas-fedor/shoutrrr/pull/971)
- Update alpine docker tag to v3.24.1 by @renovate[bot] in [#970](https://github.com/nicholas-fedor/shoutrrr/pull/970)
- Update nicholas-fedor/actionlint-action action to v1.0.9 by @renovate[bot] in [#968](https://github.com/nicholas-fedor/shoutrrr/pull/968)
- Lock file maintenance by @renovate[bot] in [#965](https://github.com/nicholas-fedor/shoutrrr/pull/965)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.4 by @renovate[bot] in [#964](https://github.com/nicholas-fedor/shoutrrr/pull/964)
- Update module github.com/onsi/gomega to v1.42.0 by @renovate[bot] in [#961](https://github.com/nicholas-fedor/shoutrrr/pull/961)
- Update module github.com/onsi/ginkgo/v2 to v2.31.0 by @renovate[bot] in [#960](https://github.com/nicholas-fedor/shoutrrr/pull/960)
- Update nicholas-fedor/actionlint-action action to v1.0.8 by @renovate[bot] in [#957](https://github.com/nicholas-fedor/shoutrrr/pull/957)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.3 by @renovate[bot] in [#958](https://github.com/nicholas-fedor/shoutrrr/pull/958)
- Update nicholas-fedor/actionlint-action action to v1.0.7 by @renovate[bot] in [#955](https://github.com/nicholas-fedor/shoutrrr/pull/955)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.2 by @renovate[bot] in [#953](https://github.com/nicholas-fedor/shoutrrr/pull/953)
- Update module github.com/onsi/ginkgo/v2 to v2.30.0 by @renovate[bot] in [#951](https://github.com/nicholas-fedor/shoutrrr/pull/951)
- Update module golang.org/x/tools to v0.46.0 by @renovate[bot] in [#950](https://github.com/nicholas-fedor/shoutrrr/pull/950)
- Update module golang.org/x/net to v0.56.0 by @renovate[bot] in [#948](https://github.com/nicholas-fedor/shoutrrr/pull/948)
- Update dependency python to v3.14.6 by @renovate[bot] in [#946](https://github.com/nicholas-fedor/shoutrrr/pull/946)
- Update emqx/emqx:latest docker digest to 01cd0f3 by @renovate[bot] in [#945](https://github.com/nicholas-fedor/shoutrrr/pull/945)
- Update alpine:3.24.0 docker digest to a2d49ea by @renovate[bot] in [#943](https://github.com/nicholas-fedor/shoutrrr/pull/943)
- Update alpine docker tag to v3.24.0 by @renovate[bot] in [#941](https://github.com/nicholas-fedor/shoutrrr/pull/941)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.1 by @renovate[bot] in [#939](https://github.com/nicholas-fedor/shoutrrr/pull/939)

## [0.16.1] - 2026-06-09

### Added

- Add direct message support, server-side limits fetching, and title handling by @nicholas-fedor in [#927](https://github.com/nicholas-fedor/shoutrrr/pull/927)

### Documentation

- Update contributing documentation by @nicholas-fedor in [#916](https://github.com/nicholas-fedor/shoutrrr/pull/916)

### Continuous Integration

- Add publish-docs to release-stable workflow by @nicholas-fedor in [#907](https://github.com/nicholas-fedor/shoutrrr/pull/907)

### Chores

- Lock file maintenance by @renovate[bot] in [#923](https://github.com/nicholas-fedor/shoutrrr/pull/923)
- Update module golang.org/x/term to v0.44.0 by @renovate[bot] in [#936](https://github.com/nicholas-fedor/shoutrrr/pull/936)
- Update nicholas-fedor/actionlint-action action to v1.0.6 by @renovate[bot] in [#935](https://github.com/nicholas-fedor/shoutrrr/pull/935)
- Update module golang.org/x/text to v0.38.0 by @renovate[bot] in [#932](https://github.com/nicholas-fedor/shoutrrr/pull/932)
- Update module golang.org/x/sys to v0.46.0 by @renovate[bot] in [#933](https://github.com/nicholas-fedor/shoutrrr/pull/933)
- Update module golang.org/x/sync to v0.21.0 by @renovate[bot] in [#930](https://github.com/nicholas-fedor/shoutrrr/pull/930)
- Update module golang.org/x/mod to v0.37.0 by @renovate[bot] in [#929](https://github.com/nicholas-fedor/shoutrrr/pull/929)
- Update nicholas-fedor/govulncheck-action action to v1.0.5 by @renovate[bot] in [#925](https://github.com/nicholas-fedor/shoutrrr/pull/925)
- Update nicholas-fedor/actionlint-action action to v1.0.5 by @renovate[bot] in [#924](https://github.com/nicholas-fedor/shoutrrr/pull/924)
- Update codecov/codecov-action action to v7 by @renovate[bot] in [#921](https://github.com/nicholas-fedor/shoutrrr/pull/921)
- Update nicholas-fedor/actionlint-action action to v1.0.4 by @renovate[bot] in [#919](https://github.com/nicholas-fedor/shoutrrr/pull/919)
- Update codecov/codecov-action action to v6.0.2 by @renovate[bot] in [#918](https://github.com/nicholas-fedor/shoutrrr/pull/918)
- Update github/codeql-action action to v4.36.2 by @renovate[bot] in [#914](https://github.com/nicholas-fedor/shoutrrr/pull/914)
- Update matrixdotorg/synapse:latest docker digest to 6965329 by @renovate[bot] in [#913](https://github.com/nicholas-fedor/shoutrrr/pull/913)
- Update github.com/google/pprof digest to 7023385 by @renovate[bot] in [#911](https://github.com/nicholas-fedor/shoutrrr/pull/911)
- Update cimg/go docker tag to v1.26.4 by @renovate[bot] in [#909](https://github.com/nicholas-fedor/shoutrrr/pull/909)
- Update go toolchain directive to v1.26.4 by @renovate[bot] in [#905](https://github.com/nicholas-fedor/shoutrrr/pull/905)

## [0.16.0] - 2026-06-02

### Added

- Migrate from Office 365 Connectors to Power Automate workflow webhooks by @nicholas-fedor in [#887](https://github.com/nicholas-fedor/shoutrrr/pull/887)

### Fixed

- Accept 202 Accepted as valid response status code by @nicholas-fedor in [#900](https://github.com/nicholas-fedor/shoutrrr/pull/900)
- Expand webhook URL validation to support Power Automate endpoints by @nicholas-fedor in [#893](https://github.com/nicholas-fedor/shoutrrr/pull/893)

### Documentation

- Add sgtM-devs as a contributor for doc by @allcontributors[bot] in [#891](https://github.com/nicholas-fedor/shoutrrr/pull/891)
- Remove forward slash before parameters to correct URL format by @sgtM-devs in [#889](https://github.com/nicholas-fedor/shoutrrr/pull/889)

### Chores

- Update github/codeql-action action to v4.36.1 by @renovate[bot] in [#903](https://github.com/nicholas-fedor/shoutrrr/pull/903)
- Update actions/checkout action to v6.0.3 by @renovate[bot] in [#902](https://github.com/nicholas-fedor/shoutrrr/pull/902)
- Update securego/gosec action to v2.27.1 by @renovate[bot] in [#898](https://github.com/nicholas-fedor/shoutrrr/pull/898)
- Update commitlint monorepo to v21.0.2 by @renovate[bot] in [#895](https://github.com/nicholas-fedor/shoutrrr/pull/895)
- Update securego/gosec action to v2.27.0 by @renovate[bot] in [#896](https://github.com/nicholas-fedor/shoutrrr/pull/896)
- Update module github.com/mattn/go-colorable to v0.1.15 by @renovate[bot] in [#885](https://github.com/nicholas-fedor/shoutrrr/pull/885)
- Update docker/setup-qemu-action action to v4.1.0 by @renovate[bot] in [#882](https://github.com/nicholas-fedor/shoutrrr/pull/882)

### New Contributors

- @sgtM-devs made their first contribution in [#889](https://github.com/nicholas-fedor/shoutrrr/pull/889)

## [0.15.1] - 2026-05-25

### Fixed

- Send valid JSON body in joinRoom and validate room input by @nicholas-fedor in [#878](https://github.com/nicholas-fedor/shoutrrr/pull/878)

### Documentation

- Update badges by @nicholas-fedor in [#820](https://github.com/nicholas-fedor/shoutrrr/pull/820)

### Continuous Integration

- Replace composite actionlint action by @nicholas-fedor in [#833](https://github.com/nicholas-fedor/shoutrrr/pull/833)

### Chores

- Lock file maintenance by @renovate[bot] in [#880](https://github.com/nicholas-fedor/shoutrrr/pull/880)
- Update docker/setup-buildx-action action to v4.1.0 by @renovate[bot] in [#875](https://github.com/nicholas-fedor/shoutrrr/pull/875)
- Update github/codeql-action action to v4.36.0 by @renovate[bot] in [#873](https://github.com/nicholas-fedor/shoutrrr/pull/873)
- Update docker/login-action action to v4.2.0 by @renovate[bot] in [#872](https://github.com/nicholas-fedor/shoutrrr/pull/872)
- Update module golang.org/x/net to v0.55.0 by @renovate[bot] in [#870](https://github.com/nicholas-fedor/shoutrrr/pull/870)
- Update golangci/golangci-lint-action action to v9.2.1 by @renovate[bot] in [#868](https://github.com/nicholas-fedor/shoutrrr/pull/868)
- Update module golang.org/x/sys to v0.45.0 by @renovate[bot] in [#866](https://github.com/nicholas-fedor/shoutrrr/pull/866)
- Update cimg/go:1.26.3 docker digest to 9a5aff9 by @renovate[bot] in [#865](https://github.com/nicholas-fedor/shoutrrr/pull/865)
- Update step-security/harden-runner action to v2.19.4 by @renovate[bot] in [#863](https://github.com/nicholas-fedor/shoutrrr/pull/863)
- Update nicholas-fedor/go-proxy-pull-action action to v1.1.0 by @renovate[bot] in [#861](https://github.com/nicholas-fedor/shoutrrr/pull/861)
- Update nicholas-fedor/go-proxy-pull-action action to v1.0.9 by @renovate[bot] in [#859](https://github.com/nicholas-fedor/shoutrrr/pull/859)
- Update matrixdotorg/synapse:latest docker digest to 710425f by @renovate[bot] in [#857](https://github.com/nicholas-fedor/shoutrrr/pull/857)
- Update goreleaser/goreleaser-action action to v7.2.2 by @renovate[bot] in [#854](https://github.com/nicholas-fedor/shoutrrr/pull/854)
- Update codecov/codecov-action action to v6.0.1 by @renovate[bot] in [#852](https://github.com/nicholas-fedor/shoutrrr/pull/852)
- Update module github.com/onsi/gomega to v1.41.0 by @renovate[bot] in [#849](https://github.com/nicholas-fedor/shoutrrr/pull/849)
- Update module github.com/onsi/ginkgo/v2 to v2.29.0 by @renovate[bot] in [#848](https://github.com/nicholas-fedor/shoutrrr/pull/848)
- Update commitlint monorepo to v21.0.1 by @renovate[bot] in [#846](https://github.com/nicholas-fedor/shoutrrr/pull/846)
- Update github/codeql-action action to v4.35.5 by @renovate[bot] in [#844](https://github.com/nicholas-fedor/shoutrrr/pull/844)
- Update step-security/harden-runner action to v2.19.3 by @renovate[bot] in [#842](https://github.com/nicholas-fedor/shoutrrr/pull/842)
- Update step-security/harden-runner action to v2.19.2 by @renovate[bot] in [#840](https://github.com/nicholas-fedor/shoutrrr/pull/840)
- Update commitlint monorepo to v21 by @renovate[bot] in [#838](https://github.com/nicholas-fedor/shoutrrr/pull/838)
- Update dependency python to v3.14.5 by @renovate[bot] in [#836](https://github.com/nicholas-fedor/shoutrrr/pull/836)
- Lock file maintenance by @renovate[bot] in [#835](https://github.com/nicholas-fedor/shoutrrr/pull/835)
- Update module golang.org/x/net to v0.54.0 by @renovate[bot] in [#831](https://github.com/nicholas-fedor/shoutrrr/pull/831)
- Update module golang.org/x/tools to v0.45.0 by @renovate[bot] in [#832](https://github.com/nicholas-fedor/shoutrrr/pull/832)
- Update module golang.org/x/term to v0.43.0 by @renovate[bot] in [#828](https://github.com/nicholas-fedor/shoutrrr/pull/828)
- Update module golang.org/x/text to v0.37.0 by @renovate[bot] in [#827](https://github.com/nicholas-fedor/shoutrrr/pull/827)
- Update module golang.org/x/mod to v0.36.0 by @renovate[bot] in [#825](https://github.com/nicholas-fedor/shoutrrr/pull/825)
- Update cimg/go docker tag to v1.26.3 by @renovate[bot] in [#824](https://github.com/nicholas-fedor/shoutrrr/pull/824)
- Update module golang.org/x/sys to v0.44.0 by @renovate[bot] in [#822](https://github.com/nicholas-fedor/shoutrrr/pull/822)
- Update go toolchain directive to v1.26.3 by @renovate[bot] in [#818](https://github.com/nicholas-fedor/shoutrrr/pull/818)
- Update cimg/go:1.26.2 docker digest to 0594489 by @renovate[bot] in [#817](https://github.com/nicholas-fedor/shoutrrr/pull/817)
- Update github/codeql-action action to v4.35.4 by @renovate[bot] in [#815](https://github.com/nicholas-fedor/shoutrrr/pull/815)
- Update matrixdotorg/synapse:latest docker digest to 40c3dbd by @renovate[bot] in [#814](https://github.com/nicholas-fedor/shoutrrr/pull/814)
- Update sigstore/cosign-installer action to v4.1.2 by @renovate[bot] in [#811](https://github.com/nicholas-fedor/shoutrrr/pull/811)
- Update github.com/google/pprof digest to 92041b7 by @renovate[bot] in [#810](https://github.com/nicholas-fedor/shoutrrr/pull/810)

## [0.15.0] - 2026-05-06

### Fixed

- Correct doc gen to use key tags for query param names by @nicholas-fedor in [#738](https://github.com/nicholas-fedor/shoutrrr/pull/738)

### Documentation

- Update Docker image tags from latest-dev to nightly by @nicholas-fedor in [#783](https://github.com/nicholas-fedor/shoutrrr/pull/783)

### Continuous Integration

- Resolve package list splitting in test workflow by @nicholas-fedor in [#807](https://github.com/nicholas-fedor/shoutrrr/pull/807)
- Add double-quotations to resolve globbing by @nicholas-fedor in [#805](https://github.com/nicholas-fedor/shoutrrr/pull/805)
- Resolve malformed import path in test workflow by @nicholas-fedor in [#803](https://github.com/nicholas-fedor/shoutrrr/pull/803)
- Remove redundant declaration and correct globbing by @nicholas-fedor in [#798](https://github.com/nicholas-fedor/shoutrrr/pull/798)
- Update Go version to 1.26.x by @nicholas-fedor in [#794](https://github.com/nicholas-fedor/shoutrrr/pull/794)
- Centralize FORCE_RELEASE logic in check_changes job by @nicholas-fedor in [#789](https://github.com/nicholas-fedor/shoutrrr/pull/789)
- Add FORCE_RELEASE input to bypass change detection by @nicholas-fedor in [#787](https://github.com/nicholas-fedor/shoutrrr/pull/787)
- Simplify package filtering with POSIX-compatible syntax by @nicholas-fedor in [#785](https://github.com/nicholas-fedor/shoutrrr/pull/785)
- Restructure CI/CD pipelines by @nicholas-fedor in [#779](https://github.com/nicholas-fedor/shoutrrr/pull/779)

### Chores

- Lock file maintenance by @renovate[bot] in [#800](https://github.com/nicholas-fedor/shoutrrr/pull/800)
- Update module github.com/fsnotify/fsnotify to v1.10.1 by @renovate[bot] in [#801](https://github.com/nicholas-fedor/shoutrrr/pull/801)
- Update step-security/harden-runner action to v2.19.1 by @renovate[bot] in [#796](https://github.com/nicholas-fedor/shoutrrr/pull/796)
- Update module github.com/pelletier/go-toml/v2 to v2.3.1 by @renovate[bot] in [#792](https://github.com/nicholas-fedor/shoutrrr/pull/792)
- Update github/codeql-action action to v4.35.3 by @renovate[bot] in [#791](https://github.com/nicholas-fedor/shoutrrr/pull/791)
- Pin dependencies by @renovate[bot] in [#781](https://github.com/nicholas-fedor/shoutrrr/pull/781)
- Update module github.com/masterminds/semver/v3 to v3.5.0 by @renovate[bot] in [#778](https://github.com/nicholas-fedor/shoutrrr/pull/778)
- Update matrixdotorg/synapse:latest docker digest to 6216aaa by @renovate[bot] in [#777](https://github.com/nicholas-fedor/shoutrrr/pull/777)
- Update matrixdotorg/synapse:latest docker digest to e223f06 by @renovate[bot] in [#776](https://github.com/nicholas-fedor/shoutrrr/pull/776)
- Update module github.com/fsnotify/fsnotify to v1.10.0 by @renovate[bot] in [#775](https://github.com/nicholas-fedor/shoutrrr/pull/775)
- Update module github.com/onsi/ginkgo/v2 to v2.28.3 by @renovate[bot] in [#773](https://github.com/nicholas-fedor/shoutrrr/pull/773)
- Update securego/gosec action to v2.26.1 by @renovate[bot] in [#772](https://github.com/nicholas-fedor/shoutrrr/pull/772)
- Update module github.com/onsi/ginkgo/v2 to v2.28.2 by @renovate[bot] in [#771](https://github.com/nicholas-fedor/shoutrrr/pull/771)
- Update module github.com/mattn/go-isatty to v0.0.22 by @renovate[bot] in [#770](https://github.com/nicholas-fedor/shoutrrr/pull/770)
- Update step-security/harden-runner action to v2.19.0 by @renovate[bot] in [#769](https://github.com/nicholas-fedor/shoutrrr/pull/769)
- Update alpine docker tag to v3.23.4 by @renovate[bot] in [#767](https://github.com/nicholas-fedor/shoutrrr/pull/767)
- Update github/codeql-action digest to 95e58e9 by @renovate[bot] in [#766](https://github.com/nicholas-fedor/shoutrrr/pull/766)
- Update step-security/harden-runner action to v2.18.0 by @renovate[bot] in [#765](https://github.com/nicholas-fedor/shoutrrr/pull/765)
- Update actions/cache digest to 27d5ce7 by @renovate[bot] in [#763](https://github.com/nicholas-fedor/shoutrrr/pull/763)
- Update module golang.org/x/tools to v0.44.0 by @renovate[bot] in [#762](https://github.com/nicholas-fedor/shoutrrr/pull/762)
- Update module golang.org/x/net to v0.53.0 by @renovate[bot] in [#761](https://github.com/nicholas-fedor/shoutrrr/pull/761)
- Update module golang.org/x/term to v0.42.0 by @renovate[bot] in [#760](https://github.com/nicholas-fedor/shoutrrr/pull/760)
- Update step-security/harden-runner action to v2.17.0 by @renovate[bot] in [#759](https://github.com/nicholas-fedor/shoutrrr/pull/759)
- Update module golang.org/x/text to v0.36.0 by @renovate[bot] in [#758](https://github.com/nicholas-fedor/shoutrrr/pull/758)
- Update module golang.org/x/mod to v0.35.0 by @renovate[bot] in [#757](https://github.com/nicholas-fedor/shoutrrr/pull/757)
- Update module github.com/mattn/go-isatty to v0.0.21 by @renovate[bot] in [#756](https://github.com/nicholas-fedor/shoutrrr/pull/756)
- Update cimg/go docker tag to v1.26.2 by @renovate[bot] in [#755](https://github.com/nicholas-fedor/shoutrrr/pull/755)
- Update matrixdotorg/synapse:latest docker digest to 9d6bef0 by @renovate[bot] in [#754](https://github.com/nicholas-fedor/shoutrrr/pull/754)
- Update cimg/go:1.26.1 docker digest to f813931 by @renovate[bot] in [#753](https://github.com/nicholas-fedor/shoutrrr/pull/753)
- Update module golang.org/x/sys to v0.43.0 by @renovate[bot] in [#752](https://github.com/nicholas-fedor/shoutrrr/pull/752)
- Update golangci/golangci-lint-action digest to 46c9287 by @renovate[bot] in [#751](https://github.com/nicholas-fedor/shoutrrr/pull/751)
- Update dependency python to v3.14.4 by @renovate[bot] in [#750](https://github.com/nicholas-fedor/shoutrrr/pull/750)
- Update nicholas-fedor/go-proxy-pull-action digest to 6568a55 by @renovate[bot] in [#749](https://github.com/nicholas-fedor/shoutrrr/pull/749)
- Update dependency go to v1.26.2 by @renovate[bot] in [#748](https://github.com/nicholas-fedor/shoutrrr/pull/748)
- Update docker/login-action digest to ba75415 by @renovate[bot] in [#747](https://github.com/nicholas-fedor/shoutrrr/pull/747)
- Update goreleaser/goreleaser-action digest to 01cbe07 by @renovate[bot] in [#746](https://github.com/nicholas-fedor/shoutrrr/pull/746)
- Update goreleaser/goreleaser-action digest to 2a473d7 by @renovate[bot] in [#745](https://github.com/nicholas-fedor/shoutrrr/pull/745)
- Update docker/login-action digest to 4907a6d by @renovate[bot] in [#744](https://github.com/nicholas-fedor/shoutrrr/pull/744)
- Update github.com/google/pprof digest to 545e8a4 by @renovate[bot] in [#743](https://github.com/nicholas-fedor/shoutrrr/pull/743)
- Update golangci/golangci-lint-action digest to 36fe29c by @renovate[bot] in [#742](https://github.com/nicholas-fedor/shoutrrr/pull/742)
- Update docker/setup-qemu-action digest to f4e8dee by @renovate[bot] in [#741](https://github.com/nicholas-fedor/shoutrrr/pull/741)
- Update docker/login-action digest to bb555fc by @renovate[bot] in [#739](https://github.com/nicholas-fedor/shoutrrr/pull/739)
- Update docker/setup-buildx-action digest to 2116288 by @renovate[bot] in [#740](https://github.com/nicholas-fedor/shoutrrr/pull/740)

### New Contributors

- @github-actions[bot] made their first contribution in [#809](https://github.com/nicholas-fedor/shoutrrr/pull/809)

## [0.14.3] - 2026-04-01

### Fixed

- Remove deprecated access_token query parameter by @nicholas-fedor in [#737](https://github.com/nicholas-fedor/shoutrrr/pull/737)

### Chores

- Update step-security/harden-runner action to v2.16.1 by @renovate[bot] in [#735](https://github.com/nicholas-fedor/shoutrrr/pull/735)
- Update docker/setup-qemu-action digest to 6412e4f by @renovate[bot] in [#734](https://github.com/nicholas-fedor/shoutrrr/pull/734)
- Update docker/setup-buildx-action digest to e35beed by @renovate[bot] in [#733](https://github.com/nicholas-fedor/shoutrrr/pull/733)
- Update docker/login-action digest to de05a6d by @renovate[bot] in [#732](https://github.com/nicholas-fedor/shoutrrr/pull/732)

## [0.14.2] - 2026-03-31

### Fixed

- Prevent device accumulation on Matrix server login by @nicholas-fedor in [#728](https://github.com/nicholas-fedor/shoutrrr/pull/728)
- Add git authentication for mike deploy push by @nicholas-fedor in [#727](https://github.com/nicholas-fedor/shoutrrr/pull/727)

### Documentation

- Add a browser-based playground for Shoutrrr by @nicholas-fedor in [#724](https://github.com/nicholas-fedor/shoutrrr/pull/724)

### Chores

- Update docker/login-action digest to bb9683d by @renovate[bot] in [#730](https://github.com/nicholas-fedor/shoutrrr/pull/730)
- Update docker/setup-buildx-action digest to dae0651 by @renovate[bot] in [#731](https://github.com/nicholas-fedor/shoutrrr/pull/731)
- Update docker/login-action digest to 5c42dd2 by @renovate[bot] in [#729](https://github.com/nicholas-fedor/shoutrrr/pull/729)
- Update github/codeql-action digest to c10b806 by @renovate[bot] in [#726](https://github.com/nicholas-fedor/shoutrrr/pull/726)
- Update github/codeql-action digest to b8bb9f2 by @renovate[bot] in [#725](https://github.com/nicholas-fedor/shoutrrr/pull/725)
- Update codecov/codecov-action digest to 57e3a13 by @renovate[bot] in [#723](https://github.com/nicholas-fedor/shoutrrr/pull/723)
- Update golangci/golangci-lint-action digest to 2d7e7b6 by @renovate[bot] in [#722](https://github.com/nicholas-fedor/shoutrrr/pull/722)
- Update docker/setup-qemu-action digest to 6804d31 by @renovate[bot] in [#721](https://github.com/nicholas-fedor/shoutrrr/pull/721)
- Update docker/setup-buildx-action digest to 172dff0 by @renovate[bot] in [#720](https://github.com/nicholas-fedor/shoutrrr/pull/720)
- Update docker/login-action digest to a0d57b8 by @renovate[bot] in [#719](https://github.com/nicholas-fedor/shoutrrr/pull/719)

## [0.14.1] - 2026-03-24

### Fixed

- Include title in webhook JSON payload by @nicholas-fedor in [#712](https://github.com/nicholas-fedor/shoutrrr/pull/712)
- Initialize nil Config field in basic generator by @nicholas-fedor in [#687](https://github.com/nicholas-fedor/shoutrrr/pull/687)

### Changed

- Upgrade to Matrix API v3 by @nicholas-fedor in [#709](https://github.com/nicholas-fedor/shoutrrr/pull/709)
- Improve context handling and linting compliance by @nicholas-fedor in [#685](https://github.com/nicholas-fedor/shoutrrr/pull/685)

### Continuous Integration

- Onboard StepSecurity by @stepsecurity-app[bot] in [#711](https://github.com/nicholas-fedor/shoutrrr/pull/711)
- Enable renovate updates for transitive go dependencies by @nicholas-fedor in [#694](https://github.com/nicholas-fedor/shoutrrr/pull/694)

### Chores

- Update matrixdotorg/synapse:latest docker digest to 950271e by @renovate[bot] in [#716](https://github.com/nicholas-fedor/shoutrrr/pull/716)
- Update goreleaser/goreleaser-action digest to fdcf0b9 by @renovate[bot] in [#714](https://github.com/nicholas-fedor/shoutrrr/pull/714)
- Update module github.com/pelletier/go-toml/v2 to v2.3.0 by @renovate[bot] in [#717](https://github.com/nicholas-fedor/shoutrrr/pull/717)
- Update docker/login-action digest to 292fe2d by @renovate[bot] in [#715](https://github.com/nicholas-fedor/shoutrrr/pull/715)
- Update golangci/golangci-lint-action digest to e94e72c by @renovate[bot] in [#713](https://github.com/nicholas-fedor/shoutrrr/pull/713)
- Pin matrixdotorg/synapse docker tag to 339b18c by @renovate[bot] in [#710](https://github.com/nicholas-fedor/shoutrrr/pull/710)
- Update github/codeql-action digest to 3869755 by @renovate[bot] in [#708](https://github.com/nicholas-fedor/shoutrrr/pull/708)
- Update docker/setup-qemu-action digest to 6632d37 by @renovate[bot] in [#707](https://github.com/nicholas-fedor/shoutrrr/pull/707)
- Update docker/setup-buildx-action digest to d91f340 by @renovate[bot] in [#706](https://github.com/nicholas-fedor/shoutrrr/pull/706)
- Update docker/login-action digest to da5b89b by @renovate[bot] in [#705](https://github.com/nicholas-fedor/shoutrrr/pull/705)
- Update github/codeql-action digest to c6f9311 by @renovate[bot] in [#704](https://github.com/nicholas-fedor/shoutrrr/pull/704)
- Update golangci/golangci-lint-action digest to b269f19 by @renovate[bot] in [#703](https://github.com/nicholas-fedor/shoutrrr/pull/703)
- Update securego/gosec action to v2.25.0 by @renovate[bot] in [#702](https://github.com/nicholas-fedor/shoutrrr/pull/702)
- Update module golang.org/x/tools to v0.43.0 by @renovate[bot] in [#701](https://github.com/nicholas-fedor/shoutrrr/pull/701)
- Update module golang.org/x/net to v0.52.0 by @renovate[bot] in [#700](https://github.com/nicholas-fedor/shoutrrr/pull/700)
- Update codecov/codecov-action digest to 1af5884 by @renovate[bot] in [#699](https://github.com/nicholas-fedor/shoutrrr/pull/699)
- Update golangci/golangci-lint-action digest to 2bcbc9e by @renovate[bot] in [#698](https://github.com/nicholas-fedor/shoutrrr/pull/698)
- Update actions/cache digest to 6682284 by @renovate[bot] in [#697](https://github.com/nicholas-fedor/shoutrrr/pull/697)
- Update module golang.org/x/mod to v0.34.0 by @renovate[bot] in [#696](https://github.com/nicholas-fedor/shoutrrr/pull/696)
- Update github.com/google/pprof digest to a15ffb7 by @renovate[bot] in [#695](https://github.com/nicholas-fedor/shoutrrr/pull/695)
- Update actions/setup-go digest to 4a36011 by @renovate[bot] in [#693](https://github.com/nicholas-fedor/shoutrrr/pull/693)
- Update actions/setup-go digest to 8f19afc by @renovate[bot] in [#692](https://github.com/nicholas-fedor/shoutrrr/pull/692)
- Update docker/setup-qemu-action digest to b99055d by @renovate[bot] in [#691](https://github.com/nicholas-fedor/shoutrrr/pull/691)
- Update docker/setup-buildx-action digest to 8016837 by @renovate[bot] in [#690](https://github.com/nicholas-fedor/shoutrrr/pull/690)
- Update docker/login-action digest to c144859 by @renovate[bot] in [#689](https://github.com/nicholas-fedor/shoutrrr/pull/689)
- Update github/codeql-action digest to b1bff81 by @renovate[bot] in [#688](https://github.com/nicholas-fedor/shoutrrr/pull/688)
- Update module golang.org/x/term to v0.41.0 by @renovate[bot] in [#684](https://github.com/nicholas-fedor/shoutrrr/pull/684)
- Update cimg/go:1.26.1 docker digest to ff658f9 by @renovate[bot] in [#683](https://github.com/nicholas-fedor/shoutrrr/pull/683)

### New Contributors

- @stepsecurity-app[bot] made their first contribution in [#711](https://github.com/nicholas-fedor/shoutrrr/pull/711)

## [0.14.0] - 2026-03-10

### Added

- Add MQTT notification service by @nicholas-fedor in [#647](https://github.com/nicholas-fedor/shoutrrr/pull/647)
- Add support for sending Twilio SMS notifications by @circa10a in [#633](https://github.com/nicholas-fedor/shoutrrr/pull/633)

### Documentation

- Add circa10a as a contributor for code, and doc by @allcontributors[bot] in [#639](https://github.com/nicholas-fedor/shoutrrr/pull/639)

### Build

- Add ignore rules for unsupported architectures by @nicholas-fedor in [#650](https://github.com/nicholas-fedor/shoutrrr/pull/650)

### Continuous Integration

- Refactor and cleanup security workflow by @nicholas-fedor in [#675](https://github.com/nicholas-fedor/shoutrrr/pull/675)

### Chores

- Update cimg/go docker tag to v1.26.1 by @renovate[bot] in [#682](https://github.com/nicholas-fedor/shoutrrr/pull/682)
- Update docker/setup-qemu-action digest to a4bc6cd by @renovate[bot] in [#681](https://github.com/nicholas-fedor/shoutrrr/pull/681)
- Update docker/setup-buildx-action digest to c8ad1c5 by @renovate[bot] in [#680](https://github.com/nicholas-fedor/shoutrrr/pull/680)
- Update docker/login-action digest to 9fe7774 by @renovate[bot] in [#679](https://github.com/nicholas-fedor/shoutrrr/pull/679)
- Update actions/setup-python digest to 28f2168 by @renovate[bot] in [#678](https://github.com/nicholas-fedor/shoutrrr/pull/678)
- Update module golang.org/x/sys to v0.42.0 by @renovate[bot] in [#677](https://github.com/nicholas-fedor/shoutrrr/pull/677)
- Update module golang.org/x/oauth2 to v0.36.0 by @renovate[bot] in [#676](https://github.com/nicholas-fedor/shoutrrr/pull/676)
- Update docker/setup-buildx-action digest to 8f54c6f by @renovate[bot] in [#674](https://github.com/nicholas-fedor/shoutrrr/pull/674)
- Update dependency go to v1.26.1 by @renovate[bot] in [#673](https://github.com/nicholas-fedor/shoutrrr/pull/673)
- Update nicholas-fedor/go-proxy-pull-action digest to 66b03fb by @renovate[bot] in [#672](https://github.com/nicholas-fedor/shoutrrr/pull/672)
- Update github/codeql-action digest to 0d579ff by @renovate[bot] in [#671](https://github.com/nicholas-fedor/shoutrrr/pull/671)
- Update docker/login-action digest to db14339 by @renovate[bot] in [#670](https://github.com/nicholas-fedor/shoutrrr/pull/670)
- Update docker/setup-qemu-action digest to 72cd565 by @renovate[bot] in [#669](https://github.com/nicholas-fedor/shoutrrr/pull/669)
- Update docker/setup-buildx-action digest to 2ae358d by @renovate[bot] in [#668](https://github.com/nicholas-fedor/shoutrrr/pull/668)
- Update docker/login-action digest to e46b7e3 by @renovate[bot] in [#667](https://github.com/nicholas-fedor/shoutrrr/pull/667)
- Update docker/setup-buildx-action digest to 28a438e by @renovate[bot] in [#666](https://github.com/nicholas-fedor/shoutrrr/pull/666)
- Update actions/attest-build-provenance digest to 10334b5 by @renovate[bot] in [#665](https://github.com/nicholas-fedor/shoutrrr/pull/665)
- Update docker/setup-qemu-action digest to ce36039 by @renovate[bot] in [#664](https://github.com/nicholas-fedor/shoutrrr/pull/664)
- Update docker/setup-buildx-action digest to 9cd4410 by @renovate[bot] in [#663](https://github.com/nicholas-fedor/shoutrrr/pull/663)
- Update docker/login-action digest to b45d80f by @renovate[bot] in [#662](https://github.com/nicholas-fedor/shoutrrr/pull/662)
- Update docker/setup-buildx-action digest to 1282d41 by @renovate[bot] in [#661](https://github.com/nicholas-fedor/shoutrrr/pull/661)
- Update docker/login-action digest to cad8984 by @renovate[bot] in [#660](https://github.com/nicholas-fedor/shoutrrr/pull/660)
- Update golangci/golangci-lint-action digest to b7bcab6 by @renovate[bot] in [#659](https://github.com/nicholas-fedor/shoutrrr/pull/659)
- Update docker/setup-qemu-action digest to 1ea3db7 by @renovate[bot] in [#658](https://github.com/nicholas-fedor/shoutrrr/pull/658)
- Update docker/setup-qemu-action digest to 44be13e by @renovate[bot] in [#657](https://github.com/nicholas-fedor/shoutrrr/pull/657)
- Update actions/setup-go digest to 27fdb26 by @renovate[bot] in [#656](https://github.com/nicholas-fedor/shoutrrr/pull/656)
- Update github/codeql-action digest to c793b71 by @renovate[bot] in [#655](https://github.com/nicholas-fedor/shoutrrr/pull/655)
- Update securego/gosec action to v2.24.7 by @renovate[bot] in [#654](https://github.com/nicholas-fedor/shoutrrr/pull/654)
- Update goreleaser/goreleaser-action digest to 4be059c by @renovate[bot] in [#653](https://github.com/nicholas-fedor/shoutrrr/pull/653)
- Update securego/gosec action to v2.24.6 by @renovate[bot] in [#652](https://github.com/nicholas-fedor/shoutrrr/pull/652)
- Update golangci/golangci-lint-action digest to b207e52 by @renovate[bot] in [#651](https://github.com/nicholas-fedor/shoutrrr/pull/651)
- Pin emqx/emqx docker tag to 8426e9b by @renovate[bot] in [#649](https://github.com/nicholas-fedor/shoutrrr/pull/649)
- Update actions/attest-build-provenance digest to c5efebd by @renovate[bot] in [#648](https://github.com/nicholas-fedor/shoutrrr/pull/648)
- Update securego/gosec action to v2.24.0 by @renovate[bot] in [#646](https://github.com/nicholas-fedor/shoutrrr/pull/646)
- Update actions/attest-build-provenance digest to a2bbfa2 by @renovate[bot] in [#645](https://github.com/nicholas-fedor/shoutrrr/pull/645)
- Update actions/setup-go digest to def8c39 by @renovate[bot] in [#644](https://github.com/nicholas-fedor/shoutrrr/pull/644)
- Update actions/attest-build-provenance digest to 0856891 by @renovate[bot] in [#643](https://github.com/nicholas-fedor/shoutrrr/pull/643)
- Update actions/upload-artifact digest to bbbca2d by @renovate[bot] in [#642](https://github.com/nicholas-fedor/shoutrrr/pull/642)
- Update actions/setup-go digest to 4b73464 by @renovate[bot] in [#641](https://github.com/nicholas-fedor/shoutrrr/pull/641)
- Update actions/upload-artifact digest to 589182c by @renovate[bot] in [#640](https://github.com/nicholas-fedor/shoutrrr/pull/640)
- Update golangci/golangci-lint-action digest to 02d66c3 by @renovate[bot] in [#638](https://github.com/nicholas-fedor/shoutrrr/pull/638)
- Update cimg/go:1.26.0 docker digest to e82c772 by @renovate[bot] in [#637](https://github.com/nicholas-fedor/shoutrrr/pull/637)
- Update goreleaser/goreleaser-action digest to 6c92f1d by @renovate[bot] in [#636](https://github.com/nicholas-fedor/shoutrrr/pull/636)
- Update goreleaser/goreleaser-action digest to ff4cb9c by @renovate[bot] in [#635](https://github.com/nicholas-fedor/shoutrrr/pull/635)
- Update github/codeql-action digest to 89a39a4 by @renovate[bot] in [#634](https://github.com/nicholas-fedor/shoutrrr/pull/634)
- Update golangci/golangci-lint-action digest to 17a5bf4 by @renovate[bot] in [#632](https://github.com/nicholas-fedor/shoutrrr/pull/632)
- Update golangci/golangci-lint-action digest to fce8c98 by @renovate[bot] in [#630](https://github.com/nicholas-fedor/shoutrrr/pull/630)
- Update actions/attest-build-provenance digest to 02a49bd by @renovate[bot] in [#629](https://github.com/nicholas-fedor/shoutrrr/pull/629)
- Update github/codeql-action digest to 9e907b5 by @renovate[bot] in [#628](https://github.com/nicholas-fedor/shoutrrr/pull/628)
- Update cimg/go docker tag to v1.26.0 by @renovate[bot] in [#627](https://github.com/nicholas-fedor/shoutrrr/pull/627)
- Update securego/gosec action to v2.23.0 by @renovate[bot] in [#626](https://github.com/nicholas-fedor/shoutrrr/pull/626)
- Update nicholas-fedor/go-proxy-pull-action digest to 95b3e6c by @renovate[bot] in [#625](https://github.com/nicholas-fedor/shoutrrr/pull/625)
- Update dependency go to v1.26.0 by @renovate[bot] in [#624](https://github.com/nicholas-fedor/shoutrrr/pull/624)
- Update module golang.org/x/term to v0.40.0 by @renovate[bot] in [#623](https://github.com/nicholas-fedor/shoutrrr/pull/623)
- Update goreleaser/goreleaser-action digest to ec59f47 by @renovate[bot] in [#622](https://github.com/nicholas-fedor/shoutrrr/pull/622)
- Update module golang.org/x/sys to v0.41.0 by @renovate[bot] in [#621](https://github.com/nicholas-fedor/shoutrrr/pull/621)
- Update module golang.org/x/oauth2 to v0.35.0 by @renovate[bot] in [#620](https://github.com/nicholas-fedor/shoutrrr/pull/620)
- Revert addition FUNDING.yml by @nicholas-fedor in [#619](https://github.com/nicholas-fedor/shoutrrr/pull/619)
- Add FUNDING.yml by @nicholas-fedor in [#618](https://github.com/nicholas-fedor/shoutrrr/pull/618)
- Update nicholas-fedor/go-proxy-pull-action digest to f0551db by @renovate[bot] in [#617](https://github.com/nicholas-fedor/shoutrrr/pull/617)
- Update github/codeql-action digest to 45cbd0c by @renovate[bot] in [#616](https://github.com/nicholas-fedor/shoutrrr/pull/616)
- Update cimg/go docker tag to v1.25.7 by @renovate[bot] in [#615](https://github.com/nicholas-fedor/shoutrrr/pull/615)
- Update nicholas-fedor/go-proxy-pull-action digest to 9c51cce by @renovate[bot] in [#614](https://github.com/nicholas-fedor/shoutrrr/pull/614)
- Update dependency python to v3.14.3 by @renovate[bot] in [#613](https://github.com/nicholas-fedor/shoutrrr/pull/613)
- Update dependency go to v1.25.7 by @renovate[bot] in [#611](https://github.com/nicholas-fedor/shoutrrr/pull/611)
- Update nicholas-fedor/go-proxy-pull-action digest to 998d963 by @renovate[bot] in [#610](https://github.com/nicholas-fedor/shoutrrr/pull/610)
- Update cimg/go:1.25.6 docker digest to 81789fa by @renovate[bot] in [#609](https://github.com/nicholas-fedor/shoutrrr/pull/609)
- Update actions/checkout digest to de0fac2 by @renovate[bot] in [#608](https://github.com/nicholas-fedor/shoutrrr/pull/608)
- Update actions/attest-build-provenance digest to c44148e by @renovate[bot] in [#607](https://github.com/nicholas-fedor/shoutrrr/pull/607)
- Update github/codeql-action digest to 6bc82e0 by @renovate[bot] in [#606](https://github.com/nicholas-fedor/shoutrrr/pull/606)

### New Contributors

- @circa10a made their first contribution in [#633](https://github.com/nicholas-fedor/shoutrrr/pull/633)

## [0.13.2] - 2026-02-02

### Added

- Add support for attachments, threads, and robust error handling by @nicholas-fedor in [#578](https://github.com/nicholas-fedor/shoutrrr/pull/578)

### Fixed

- Resolve Notifiarr notification issues for Generic and Notifiarr services by @nicholas-fedor in [#535](https://github.com/nicholas-fedor/shoutrrr/pull/535)
- Differentiate TLS verification from TLS disabling by @JosephKav in [#530](https://github.com/nicholas-fedor/shoutrrr/pull/530)

### Chores

- Update goreleaser/goreleaser-action digest to 4247c53 by @renovate[bot] in [#605](https://github.com/nicholas-fedor/shoutrrr/pull/605)
- Update golangci/golangci-lint-action digest to b62bd5d by @renovate[bot] in [#604](https://github.com/nicholas-fedor/shoutrrr/pull/604)
- Update golangci/golangci-lint-action digest to d6deb2e by @renovate[bot] in [#603](https://github.com/nicholas-fedor/shoutrrr/pull/603)
- Update docker/login-action digest to 3227f53 by @renovate[bot] in [#602](https://github.com/nicholas-fedor/shoutrrr/pull/602)
- Update actions/upload-artifact digest to 47309c9 by @renovate[bot] in [#601](https://github.com/nicholas-fedor/shoutrrr/pull/601)
- Update module github.com/onsi/ginkgo/v2 to v2.28.1 by @renovate[bot] in [#600](https://github.com/nicholas-fedor/shoutrrr/pull/600)
- Update module github.com/onsi/gomega to v1.39.1 by @renovate[bot] in [#599](https://github.com/nicholas-fedor/shoutrrr/pull/599)
- Update nicholas-fedor/go-proxy-pull-action digest to a35ee0c by @renovate[bot] in [#598](https://github.com/nicholas-fedor/shoutrrr/pull/598)
- Update goreleaser/goreleaser-action digest to 902ab4a by @renovate[bot] in [#597](https://github.com/nicholas-fedor/shoutrrr/pull/597)
- Update docker/setup-qemu-action digest to 7e10951 by @renovate[bot] in [#596](https://github.com/nicholas-fedor/shoutrrr/pull/596)
- Update actions/attest-build-provenance digest to 18db129 by @renovate[bot] in [#595](https://github.com/nicholas-fedor/shoutrrr/pull/595)
- Update docker/setup-buildx-action digest to 7c525be by @renovate[bot] in [#594](https://github.com/nicholas-fedor/shoutrrr/pull/594)
- Update docker/login-action digest to 2e1345c by @renovate[bot] in [#593](https://github.com/nicholas-fedor/shoutrrr/pull/593)
- Update actions/cache digest to cdf6c1f by @renovate[bot] in [#592](https://github.com/nicholas-fedor/shoutrrr/pull/592)
- Update nicholas-fedor/go-proxy-pull-action digest to 8689366 by @renovate[bot] in [#591](https://github.com/nicholas-fedor/shoutrrr/pull/591)
- Update alpine:3.23.3 docker digest to 2510918 by @renovate[bot] in [#590](https://github.com/nicholas-fedor/shoutrrr/pull/590)
- Update actions/attest-build-provenance digest to 57db8ba by @renovate[bot] in [#589](https://github.com/nicholas-fedor/shoutrrr/pull/589)
- Update alpine docker tag to v3.23.3 by @renovate[bot] in [#588](https://github.com/nicholas-fedor/shoutrrr/pull/588)
- Update actions/attest-build-provenance digest to c4c3d11 by @renovate[bot] in [#587](https://github.com/nicholas-fedor/shoutrrr/pull/587)
- Update actions/attest-build-provenance digest to 55d56c3 by @renovate[bot] in [#586](https://github.com/nicholas-fedor/shoutrrr/pull/586)
- Update docker/login-action digest to c94ce9f by @renovate[bot] in [#585](https://github.com/nicholas-fedor/shoutrrr/pull/585)
- Update github/codeql-action digest to b20883b by @renovate[bot] in [#584](https://github.com/nicholas-fedor/shoutrrr/pull/584)
- Update actions/setup-go digest to a5f9b05 by @renovate[bot] in [#583](https://github.com/nicholas-fedor/shoutrrr/pull/583)
- Update actions/attest-build-provenance digest to 96278af by @renovate[bot] in [#582](https://github.com/nicholas-fedor/shoutrrr/pull/582)
- Update goreleaser/goreleaser-action digest to 4c34bd9 by @renovate[bot] in [#581](https://github.com/nicholas-fedor/shoutrrr/pull/581)
- Update golangci/golangci-lint-action digest to 2c963d3 by @renovate[bot] in [#580](https://github.com/nicholas-fedor/shoutrrr/pull/580)
- Update github/codeql-action digest to 19b2f06 by @renovate[bot] in [#579](https://github.com/nicholas-fedor/shoutrrr/pull/579)
- Update actions/setup-python digest to a309ff8 by @renovate[bot] in [#577](https://github.com/nicholas-fedor/shoutrrr/pull/577)
- Update nicholas-fedor/go-proxy-pull-action digest to c7a2ab4 by @renovate[bot] in [#576](https://github.com/nicholas-fedor/shoutrrr/pull/576)
- Update actions/setup-python digest to bfe8cc5 by @renovate[bot] in [#575](https://github.com/nicholas-fedor/shoutrrr/pull/575)
- Update goreleaser/goreleaser-action digest to aacbb7f by @renovate[bot] in [#574](https://github.com/nicholas-fedor/shoutrrr/pull/574)
- Update golangci/golangci-lint-action digest to a3a03ee by @renovate[bot] in [#573](https://github.com/nicholas-fedor/shoutrrr/pull/573)
- Update cimg/go docker tag to v1.25.6 by @renovate[bot] in [#572](https://github.com/nicholas-fedor/shoutrrr/pull/572)
- Update actions/cache digest to 8b402f5 by @renovate[bot] in [#571](https://github.com/nicholas-fedor/shoutrrr/pull/571)
- Update actions/attest-build-provenance digest to 6865550 by @renovate[bot] in [#570](https://github.com/nicholas-fedor/shoutrrr/pull/570)
- Update dependency go to v1.25.6 by @renovate[bot] in [#569](https://github.com/nicholas-fedor/shoutrrr/pull/569)
- Update cimg/go:1.25.5 docker digest to e88af54 by @renovate[bot] in [#568](https://github.com/nicholas-fedor/shoutrrr/pull/568)
- Update docker/login-action digest to 0567fa5 by @renovate[bot] in [#567](https://github.com/nicholas-fedor/shoutrrr/pull/567)
- Update actions/setup-go digest to 7a3fe6c by @renovate[bot] in [#566](https://github.com/nicholas-fedor/shoutrrr/pull/566)
- Update module github.com/onsi/ginkgo/v2 to v2.27.5 by @renovate[bot] in [#565](https://github.com/nicholas-fedor/shoutrrr/pull/565)
- Update actions/setup-go digest to d73f6bc by @renovate[bot] in [#564](https://github.com/nicholas-fedor/shoutrrr/pull/564)
- Update golangci/golangci-lint-action digest to de73c35 by @renovate[bot] in [#563](https://github.com/nicholas-fedor/shoutrrr/pull/563)
- Update github/codeql-action digest to cdefb33 by @renovate[bot] in [#562](https://github.com/nicholas-fedor/shoutrrr/pull/562)
- Update module golang.org/x/term to v0.39.0 by @renovate[bot] in [#561](https://github.com/nicholas-fedor/shoutrrr/pull/561)
- Update actions/checkout digest to 0c366fd by @renovate[bot] in [#560](https://github.com/nicholas-fedor/shoutrrr/pull/560)
- Update actions/attest-build-provenance digest to 98f3aa9 by @renovate[bot] in [#559](https://github.com/nicholas-fedor/shoutrrr/pull/559)
- Update module github.com/onsi/gomega to v1.39.0 by @renovate[bot] in [#556](https://github.com/nicholas-fedor/shoutrrr/pull/556)
- Update cimg/go:1.25.5 docker digest to 955eb92 by @renovate[bot] in [#558](https://github.com/nicholas-fedor/shoutrrr/pull/558)
- Update actions/checkout digest to 064fe7f by @renovate[bot] in [#557](https://github.com/nicholas-fedor/shoutrrr/pull/557)
- Update module github.com/onsi/ginkgo/v2 to v2.27.4 by @renovate[bot] in [#555](https://github.com/nicholas-fedor/shoutrrr/pull/555)
- Update module golang.org/x/sys to v0.40.0 by @renovate[bot] in [#554](https://github.com/nicholas-fedor/shoutrrr/pull/554)
- Update docker/setup-qemu-action digest to 45136fd by @renovate[bot] in [#553](https://github.com/nicholas-fedor/shoutrrr/pull/553)
- Update docker/setup-buildx-action digest to c7c4c00 by @renovate[bot] in [#552](https://github.com/nicholas-fedor/shoutrrr/pull/552)
- Update docker/setup-qemu-action digest to 6b85f87 by @renovate[bot] in [#551](https://github.com/nicholas-fedor/shoutrrr/pull/551)
- Update actions/setup-go digest to ae252ee by @renovate[bot] in [#550](https://github.com/nicholas-fedor/shoutrrr/pull/550)
- Update docker/login-action digest to 916386b by @renovate[bot] in [#549](https://github.com/nicholas-fedor/shoutrrr/pull/549)
- Update actions/attest-build-provenance digest to 63e6444 by @renovate[bot] in [#548](https://github.com/nicholas-fedor/shoutrrr/pull/548)
- Update golangci/golangci-lint-action digest to f75c1c4 by @renovate[bot] in [#547](https://github.com/nicholas-fedor/shoutrrr/pull/547)
- Update actions/attest-build-provenance digest to 405d0ea by @renovate[bot] in [#546](https://github.com/nicholas-fedor/shoutrrr/pull/546)
- Update actions/setup-python digest to 4f41a90 by @renovate[bot] in [#545](https://github.com/nicholas-fedor/shoutrrr/pull/545)
- Update golangci/golangci-lint-action digest to e9dc929 by @renovate[bot] in [#544](https://github.com/nicholas-fedor/shoutrrr/pull/544)
- Update golangci/golangci-lint-action digest to 2e568c9 by @renovate[bot] in [#542](https://github.com/nicholas-fedor/shoutrrr/pull/542)
- Update docker/login-action digest to 6862ffc by @renovate[bot] in [#540](https://github.com/nicholas-fedor/shoutrrr/pull/540)
- Update actions/attest-build-provenance digest to 00014ed by @renovate[bot] in [#539](https://github.com/nicholas-fedor/shoutrrr/pull/539)
- Update cimg/go:1.25.5 docker digest to b644c11 by @renovate[bot] in [#538](https://github.com/nicholas-fedor/shoutrrr/pull/538)
- Update indirect Go dependencies by @nicholas-fedor in [#537](https://github.com/nicholas-fedor/shoutrrr/pull/537)
- Update alpine:3.23.2 docker digest to 865b95f by @renovate[bot] in [#536](https://github.com/nicholas-fedor/shoutrrr/pull/536)
- Update actions/setup-go digest to 4aaadf4 by @renovate[bot] in [#534](https://github.com/nicholas-fedor/shoutrrr/pull/534)
- Update alpine docker tag to v3.23.2 by @renovate[bot] in [#533](https://github.com/nicholas-fedor/shoutrrr/pull/533)
- Update github/codeql-action digest to 5d4e8d1 by @renovate[bot] in [#532](https://github.com/nicholas-fedor/shoutrrr/pull/532)
- Update docker/setup-buildx-action digest to 8d2750c by @renovate[bot] in [#531](https://github.com/nicholas-fedor/shoutrrr/pull/531)
- Update actions/attest-build-provenance digest to 8835c60 by @renovate[bot] in [#529](https://github.com/nicholas-fedor/shoutrrr/pull/529)
- Update actions/attest-build-provenance digest to 331a7ac by @renovate[bot] in [#528](https://github.com/nicholas-fedor/shoutrrr/pull/528)
- Update golangci/golangci-lint-action digest to ef75033 by @renovate[bot] in [#527](https://github.com/nicholas-fedor/shoutrrr/pull/527)
- Update actions/upload-artifact digest to b7c566a by @renovate[bot] in [#526](https://github.com/nicholas-fedor/shoutrrr/pull/526)
- Update actions/cache digest to 9255dc7 by @renovate[bot] in [#525](https://github.com/nicholas-fedor/shoutrrr/pull/525)
- Update actions/upload-artifact digest to b340c4f by @renovate[bot] in [#524](https://github.com/nicholas-fedor/shoutrrr/pull/524)
- Update github/codeql-action digest to 1b168cd by @renovate[bot] in [#523](https://github.com/nicholas-fedor/shoutrrr/pull/523)
- Update actions/cache action to v5 by @renovate[bot] in [#522](https://github.com/nicholas-fedor/shoutrrr/pull/522)
- Update securego/gosec action to v2.22.11 by @renovate[bot] in [#521](https://github.com/nicholas-fedor/shoutrrr/pull/521)
- Update cimg/go:1.25.5 docker digest to 9a8ad8c by @renovate[bot] in [#520](https://github.com/nicholas-fedor/shoutrrr/pull/520)
- Update codecov/codecov-action digest to 671740a by @renovate[bot] in [#519](https://github.com/nicholas-fedor/shoutrrr/pull/519)

## [0.13.1] - 2025-12-09

### Fixed

- Fix SMTP session closure error that causes false notification failures by @nicholas-fedor in [#517](https://github.com/nicholas-fedor/shoutrrr/pull/517)

### Chores

- Update module golang.org/x/term to v0.38.0 by @renovate[bot] in [#515](https://github.com/nicholas-fedor/shoutrrr/pull/515)
- Remove redundant comment in TestTimeout by @nicholas-fedor in [#514](https://github.com/nicholas-fedor/shoutrrr/pull/514)
- Update module golang.org/x/sys to v0.39.0 by @renovate[bot] in [#513](https://github.com/nicholas-fedor/shoutrrr/pull/513)
- Update module github.com/onsi/gomega to v1.38.3 by @renovate[bot] in [#512](https://github.com/nicholas-fedor/shoutrrr/pull/512)
- Update module github.com/onsi/ginkgo/v2 to v2.27.3 by @renovate[bot] in [#511](https://github.com/nicholas-fedor/shoutrrr/pull/511)
- Update actions/attest-build-provenance digest to c6f9859 by @renovate[bot] in [#510](https://github.com/nicholas-fedor/shoutrrr/pull/510)
- Update module golang.org/x/oauth2 to v0.34.0 by @renovate[bot] in [#509](https://github.com/nicholas-fedor/shoutrrr/pull/509)
- Update golangci/golangci-lint-action digest to ca80bee by @renovate[bot] in [#508](https://github.com/nicholas-fedor/shoutrrr/pull/508)
- Update dependency python to v3.14.2 by @renovate[bot] in [#507](https://github.com/nicholas-fedor/shoutrrr/pull/507)
- Update github/codeql-action digest to cf1bb45 by @renovate[bot] in [#505](https://github.com/nicholas-fedor/shoutrrr/pull/505)

## [0.13.0] - 2025-12-05

### Added

- Improve service reliability and add v2.x API support by @nicholas-fedor in [#503](https://github.com/nicholas-fedor/shoutrrr/pull/503)

### Documentation

- Add StackExchange/dnscontrol to list of notable related projects by @nicholas-fedor in [#483](https://github.com/nicholas-fedor/shoutrrr/pull/483)

### Continuous Integration

- Remove rangeStrategy from Go dependency rule by @nicholas-fedor in [#500](https://github.com/nicholas-fedor/shoutrrr/pull/500)
- Remove unused Go version input by @nicholas-fedor in [#482](https://github.com/nicholas-fedor/shoutrrr/pull/482)

### Chores

- Update module github.com/spf13/cobra to v1.10.2 by @renovate[bot] in [#504](https://github.com/nicholas-fedor/shoutrrr/pull/504)
- Update alpine docker tag to v3.23.0 by @renovate[bot] in [#502](https://github.com/nicholas-fedor/shoutrrr/pull/502)
- Update makefile and build script by @nicholas-fedor in [#501](https://github.com/nicholas-fedor/shoutrrr/pull/501)
- Restore Go toolchain separation by @nicholas-fedor in [#498](https://github.com/nicholas-fedor/shoutrrr/pull/498)
- Update docker/setup-buildx-action digest to 65d18f8 by @renovate[bot] in [#496](https://github.com/nicholas-fedor/shoutrrr/pull/496)
- Update dependency python to v3.14.1 by @renovate[bot] in [#495](https://github.com/nicholas-fedor/shoutrrr/pull/495)
- Update cimg/go docker tag to v1.25.5 by @renovate[bot] in [#494](https://github.com/nicholas-fedor/shoutrrr/pull/494)
- Update nicholas-fedor/go-proxy-pull-action digest to 501ad32 by @renovate[bot] in [#493](https://github.com/nicholas-fedor/shoutrrr/pull/493)
- Update actions/checkout digest to 8e8c483 by @renovate[bot] in [#491](https://github.com/nicholas-fedor/shoutrrr/pull/491)
- Update dependency go to v1.25.5 by @renovate[bot] in [#492](https://github.com/nicholas-fedor/shoutrrr/pull/492)
- Update actions/checkout digest to 8e8c483 by @renovate[bot] in [#490](https://github.com/nicholas-fedor/shoutrrr/pull/490)
- Update actions/attest-build-provenance digest to ca0aaa1 by @renovate[bot] in [#489](https://github.com/nicholas-fedor/shoutrrr/pull/489)
- Update goreleaser/goreleaser-action digest to d31d51a by @renovate[bot] in [#488](https://github.com/nicholas-fedor/shoutrrr/pull/488)
- Update golangci/golangci-lint-action digest to 1e7e51e by @renovate[bot] in [#487](https://github.com/nicholas-fedor/shoutrrr/pull/487)
- Update github/codeql-action digest to fe4161a by @renovate[bot] in [#486](https://github.com/nicholas-fedor/shoutrrr/pull/486)
- Update golangci/golangci-lint-action digest to 13fed6f by @renovate[bot] in [#485](https://github.com/nicholas-fedor/shoutrrr/pull/485)
- Update goreleaser/goreleaser-action digest to f3511a2 by @renovate[bot] in [#484](https://github.com/nicholas-fedor/shoutrrr/pull/484)

## [0.12.1] - 2025-11-25

### Fixed

- Support base64 characters in group IDs by @nicholas-fedor in [#481](https://github.com/nicholas-fedor/shoutrrr/pull/481)

### Documentation

- Add additional noteworthy projects to documentation by @nicholas-fedor in [#430](https://github.com/nicholas-fedor/shoutrrr/pull/430)
- Update README with new related projects by @nicholas-fedor in [#429](https://github.com/nicholas-fedor/shoutrrr/pull/429)

### Tests

- Reorder mockTyped call in generator test by @nicholas-fedor in [#445](https://github.com/nicholas-fedor/shoutrrr/pull/445)

### Continuous Integration

- Add Renovate rule for Go toolchain updates by @nicholas-fedor in [#468](https://github.com/nicholas-fedor/shoutrrr/pull/468)

### Chores

- Update actions/setup-python digest to 83679a8 by @renovate[bot] in [#480](https://github.com/nicholas-fedor/shoutrrr/pull/480)
- Update actions/attest-build-provenance digest to 08a89fb by @renovate[bot] in [#479](https://github.com/nicholas-fedor/shoutrrr/pull/479)
- Update golangci/golangci-lint-action digest to a6071aa by @renovate[bot] in [#478](https://github.com/nicholas-fedor/shoutrrr/pull/478)
- Update github/codeql-action digest to fdbfb4d by @renovate[bot] in [#477](https://github.com/nicholas-fedor/shoutrrr/pull/477)
- Update actions/checkout digest to c2d88d3 by @renovate[bot] in [#476](https://github.com/nicholas-fedor/shoutrrr/pull/476)
- Update golangci/golangci-lint-action digest to e7fa5ac by @renovate[bot] in [#475](https://github.com/nicholas-fedor/shoutrrr/pull/475)
- Update actions/checkout action to v6 by @renovate[bot] in [#474](https://github.com/nicholas-fedor/shoutrrr/pull/474)
- Update actions/attest-build-provenance digest to f8ed128 by @renovate[bot] in [#473](https://github.com/nicholas-fedor/shoutrrr/pull/473)
- Update actions/checkout digest to 1af3b93 by @renovate[bot] in [#472](https://github.com/nicholas-fedor/shoutrrr/pull/472)
- Update actions/attest-build-provenance digest to ccf7725 by @renovate[bot] in [#471](https://github.com/nicholas-fedor/shoutrrr/pull/471)
- Update Go dependencies and fix workflows by @nicholas-fedor in [#469](https://github.com/nicholas-fedor/shoutrrr/pull/469)
- Update actions/setup-go digest to 4dc6199 by @renovate[bot] in [#470](https://github.com/nicholas-fedor/shoutrrr/pull/470)
- Split required Go version from Go toolchain selection by @das7pad in [#464](https://github.com/nicholas-fedor/shoutrrr/pull/464)
- Update codecov/codecov-action digest to 96b38e9 by @renovate[bot] in [#466](https://github.com/nicholas-fedor/shoutrrr/pull/466)
- Update actions/setup-go digest to f3787be by @renovate[bot] in [#465](https://github.com/nicholas-fedor/shoutrrr/pull/465)
- Update golangci/golangci-lint-action digest to 1dfda28 by @renovate[bot] in [#463](https://github.com/nicholas-fedor/shoutrrr/pull/463)
- Update actions/attest-build-provenance digest to 268464d by @renovate[bot] in [#462](https://github.com/nicholas-fedor/shoutrrr/pull/462)
- Update actions/setup-python digest to bfc4944 by @renovate[bot] in [#460](https://github.com/nicholas-fedor/shoutrrr/pull/460)
- Update github/codeql-action digest to e12f017 by @renovate[bot] in [#461](https://github.com/nicholas-fedor/shoutrrr/pull/461)
- Update golangci/golangci-lint-action digest to 8b0f942 by @renovate[bot] in [#459](https://github.com/nicholas-fedor/shoutrrr/pull/459)
- Update cimg/go:1.25.4 docker digest to cf75b46 by @renovate[bot] in [#458](https://github.com/nicholas-fedor/shoutrrr/pull/458)
- Update actions/checkout digest to 93cb6ef by @renovate[bot] in [#457](https://github.com/nicholas-fedor/shoutrrr/pull/457)
- Update golangci/golangci-lint-action digest to 37a9faf by @renovate[bot] in [#456](https://github.com/nicholas-fedor/shoutrrr/pull/456)
- Update cimg/go docker tag to v1.25.4 by @renovate[bot] in [#454](https://github.com/nicholas-fedor/shoutrrr/pull/454)
- Update cimg/go:1.25.3 docker digest to 0184935 by @renovate[bot] in [#453](https://github.com/nicholas-fedor/shoutrrr/pull/453)
- Update github/codeql-action digest to 014f16e by @renovate[bot] in [#452](https://github.com/nicholas-fedor/shoutrrr/pull/452)
- Update actions/setup-python digest to 97aeb3e by @renovate[bot] in [#451](https://github.com/nicholas-fedor/shoutrrr/pull/451)
- Update actions/setup-python digest to 443da59 by @renovate[bot] in [#450](https://github.com/nicholas-fedor/shoutrrr/pull/450)
- Update actions/setup-go digest to 3a0c2c8 by @renovate[bot] in [#449](https://github.com/nicholas-fedor/shoutrrr/pull/449)
- Update codecov/codecov-action digest to 9b6d1f8 by @renovate[bot] in [#448](https://github.com/nicholas-fedor/shoutrrr/pull/448)
- Update module golang.org/x/net to v0.47.0 by @renovate[bot] in [#446](https://github.com/nicholas-fedor/shoutrrr/pull/446)
- Update golangci/golangci-lint-action digest to 199a9c2 by @renovate[bot] in [#444](https://github.com/nicholas-fedor/shoutrrr/pull/444)
- Update golangci/golangci-lint-action digest to c7c1219 by @renovate[bot] in [#443](https://github.com/nicholas-fedor/shoutrrr/pull/443)
- Update module golang.org/x/sys to v0.38.0 by @renovate[bot] in [#442](https://github.com/nicholas-fedor/shoutrrr/pull/442)
- Update module golang.org/x/oauth2 to v0.33.0 by @renovate[bot] in [#441](https://github.com/nicholas-fedor/shoutrrr/pull/441)
- Update golangci/golangci-lint-action digest to 0a35821 by @renovate[bot] in [#440](https://github.com/nicholas-fedor/shoutrrr/pull/440)
- Update golangci/golangci-lint-action digest to a66d26a by @renovate[bot] in [#439](https://github.com/nicholas-fedor/shoutrrr/pull/439)
- Update goreleaser/goreleaser-action digest to 9cf3611 by @renovate[bot] in [#438](https://github.com/nicholas-fedor/shoutrrr/pull/438)
- Update nicholas-fedor/go-proxy-pull-action digest to a32dd3b by @renovate[bot] in [#437](https://github.com/nicholas-fedor/shoutrrr/pull/437)
- Update dependency go to v1.25.4 by @renovate[bot] in [#436](https://github.com/nicholas-fedor/shoutrrr/pull/436)
- Update nicholas-fedor/go-proxy-pull-action digest to 41fdd3e by @renovate[bot] in [#435](https://github.com/nicholas-fedor/shoutrrr/pull/435)
- Update goreleaser/goreleaser-action digest to aab4704 by @renovate[bot] in [#434](https://github.com/nicholas-fedor/shoutrrr/pull/434)
- Update docker/setup-qemu-action digest to c7c5346 by @renovate[bot] in [#433](https://github.com/nicholas-fedor/shoutrrr/pull/433)
- Update cimg/go:1.25.3 docker digest to af601f9 by @renovate[bot] in [#432](https://github.com/nicholas-fedor/shoutrrr/pull/432)

### New Contributors

- @das7pad made their first contribution in [#464](https://github.com/nicholas-fedor/shoutrrr/pull/464)

## [0.12.0] - 2025-11-03

### Added

- Add PagerDuty implementation and tests by @noelob in [#424](https://github.com/nicholas-fedor/shoutrrr/pull/424)

### Documentation

- Add noelob as a contributor for code, and doc by @allcontributors[bot] in [#425](https://github.com/nicholas-fedor/shoutrrr/pull/425)

### Chores

- Update golang dependencies by @nicholas-fedor in [#428](https://github.com/nicholas-fedor/shoutrrr/pull/428)
- Update actions/checkout digest to 71cf226 by @renovate[bot] in [#427](https://github.com/nicholas-fedor/shoutrrr/pull/427)
- Update golangci/golangci-lint-action digest to 7fe1b22 by @renovate[bot] in [#426](https://github.com/nicholas-fedor/shoutrrr/pull/426)
- Update github/codeql-action digest to 0499de3 by @renovate[bot] in [#422](https://github.com/nicholas-fedor/shoutrrr/pull/422)
- Update cimg/go:1.25.3 docker digest to e31a463 by @renovate[bot] in [#421](https://github.com/nicholas-fedor/shoutrrr/pull/421)
- Update nicholas-fedor/go-proxy-pull-action digest to 0591509 by @renovate[bot] in [#420](https://github.com/nicholas-fedor/shoutrrr/pull/420)
- Update actions/setup-go digest to faf5242 by @renovate[bot] in [#419](https://github.com/nicholas-fedor/shoutrrr/pull/419)

### New Contributors

- @noelob made their first contribution in [#424](https://github.com/nicholas-fedor/shoutrrr/pull/424)

## [0.11.1] - 2025-10-27

### Fixed

- Resolve TLS certificate verification failures by @nicholas-fedor in [#415](https://github.com/nicholas-fedor/shoutrrr/pull/415)

### Documentation

- Add Notifiarr to supported services by @nicholas-fedor in [#407](https://github.com/nicholas-fedor/shoutrrr/pull/407)

### Chores

- Update module github.com/onsi/ginkgo/v2 to v2.27.2 by @renovate[bot] in [#418](https://github.com/nicholas-fedor/shoutrrr/pull/418)
- Update actions/setup-go digest to 7bc60db by @renovate[bot] in [#417](https://github.com/nicholas-fedor/shoutrrr/pull/417)
- Update golangci/golangci-lint-action digest to 14973f1 by @renovate[bot] in [#416](https://github.com/nicholas-fedor/shoutrrr/pull/416)
- Resolve linting issues by @nicholas-fedor in [#414](https://github.com/nicholas-fedor/shoutrrr/pull/414)
- Add Makefile by @nicholas-fedor in [#413](https://github.com/nicholas-fedor/shoutrrr/pull/413)
- Update github/codeql-action digest to 4e94bd1 by @renovate[bot] in [#412](https://github.com/nicholas-fedor/shoutrrr/pull/412)
- Update actions/upload-artifact digest to 330a01c by @renovate[bot] in [#411](https://github.com/nicholas-fedor/shoutrrr/pull/411)
- Update actions/upload-artifact digest to 2d9f9cd by @renovate[bot] in [#409](https://github.com/nicholas-fedor/shoutrrr/pull/409)

## [0.11.0] - 2025-10-23

### Added

- Add Notifiarr service support by @nicholas-fedor in [#404](https://github.com/nicholas-fedor/shoutrrr/pull/404)
- Add InsecureSkipVerify support for TLS certificate validation by @nicholas-fedor in [#392](https://github.com/nicholas-fedor/shoutrrr/pull/392)

### Fixed

- Resolve ConfigFromWebhookURL regression causing 400 errors by @nicholas-fedor in [#398](https://github.com/nicholas-fedor/shoutrrr/pull/398)

### Changed

- Replace github.com/mattn/go-isatty with golang.org/x/term by @nicholas-fedor in [#406](https://github.com/nicholas-fedor/shoutrrr/pull/406)
- Vendor color package by @nicholas-fedor in [#405](https://github.com/nicholas-fedor/shoutrrr/pull/405)

### Documentation

- Fix relative link paths in service docs by @nicholas-fedor in [#403](https://github.com/nicholas-fedor/shoutrrr/pull/403)

### Continuous Integration

- Pin gosec action to specific version by @nicholas-fedor in [#399](https://github.com/nicholas-fedor/shoutrrr/pull/399)
- Pin gosec action version in security.yaml by @nicholas-fedor in [#397](https://github.com/nicholas-fedor/shoutrrr/pull/397)
- Resolve gosec and govulncheck action failures by @nicholas-fedor in [#396](https://github.com/nicholas-fedor/shoutrrr/pull/396)
- Correct flags in gosec and govulncheck actions by @nicholas-fedor in [#395](https://github.com/nicholas-fedor/shoutrrr/pull/395)
- Correct flags in gosec and govulncheck actions by @nicholas-fedor in [#394](https://github.com/nicholas-fedor/shoutrrr/pull/394)
- Add PR baseline checkout logic for gosec and govulncheck by @nicholas-fedor in [#393](https://github.com/nicholas-fedor/shoutrrr/pull/393)

### Chores

- Add PowerShell script for generating service config docs by @nicholas-fedor in [#402](https://github.com/nicholas-fedor/shoutrrr/pull/402)
- Update module github.com/onsi/ginkgo/v2 to v2.27.1 by @renovate[bot] in [#401](https://github.com/nicholas-fedor/shoutrrr/pull/401)
- Update actions/setup-python digest to cfd55ca by @renovate[bot] in [#400](https://github.com/nicholas-fedor/shoutrrr/pull/400)
- Update actions/setup-python digest to bba65e5 by @renovate[bot] in [#391](https://github.com/nicholas-fedor/shoutrrr/pull/391)
- Update golangci/golangci-lint-action digest to b002b6e by @renovate[bot] in [#390](https://github.com/nicholas-fedor/shoutrrr/pull/390)
- Update github/codeql-action digest to 16140ae by @renovate[bot] in [#388](https://github.com/nicholas-fedor/shoutrrr/pull/388)
- Update actions/attest-build-provenance digest to ba965ac by @renovate[bot] in [#387](https://github.com/nicholas-fedor/shoutrrr/pull/387)
- Update docker/login-action digest to 28fdb31 by @renovate[bot] in [#386](https://github.com/nicholas-fedor/shoutrrr/pull/386)

## [0.10.3] - 2025-10-15

### Fixed

- Add smtp default timeout by @PythonGermany in [#370](https://github.com/nicholas-fedor/shoutrrr/pull/370)

### Documentation

- Add PythonGermany as a contributor for code by @allcontributors[bot] in [#375](https://github.com/nicholas-fedor/shoutrrr/pull/375)
- Fix build script path by @PythonGermany in [#372](https://github.com/nicholas-fedor/shoutrrr/pull/372)
- Add commit signing section by @nicholas-fedor in [#374](https://github.com/nicholas-fedor/shoutrrr/pull/374)
- Add 404 page by @nicholas-fedor in [#351](https://github.com/nicholas-fedor/shoutrrr/pull/351)

### Continuous Integration

- Enable check-latest for go setup in workflows by @nicholas-fedor in [#363](https://github.com/nicholas-fedor/shoutrrr/pull/363)
- Update release docs trigger by @nicholas-fedor in [#350](https://github.com/nicholas-fedor/shoutrrr/pull/350)

### Chores

- Update golangci/golangci-lint-action digest to b68d21b by @renovate[bot] in [#384](https://github.com/nicholas-fedor/shoutrrr/pull/384)
- Update nicholas-fedor/go-proxy-pull-action digest to 3349087 by @renovate[bot] in [#383](https://github.com/nicholas-fedor/shoutrrr/pull/383)
- Update securego/gosec action to v2.22.10 by @renovate[bot] in [#382](https://github.com/nicholas-fedor/shoutrrr/pull/382)
- Update actions/setup-python digest to 18566f8 by @renovate[bot] in [#381](https://github.com/nicholas-fedor/shoutrrr/pull/381)
- Update cimg/go docker tag to v1.25.3 by @renovate[bot] in [#380](https://github.com/nicholas-fedor/shoutrrr/pull/380)
- Update nicholas-fedor/go-proxy-pull-action digest to 6b27ce6 by @renovate[bot] in [#379](https://github.com/nicholas-fedor/shoutrrr/pull/379)
- Update dependency go to v1.25.3 by @renovate[bot] in [#378](https://github.com/nicholas-fedor/shoutrrr/pull/378)
- Update golangci/golangci-lint-action digest to 06188a2 by @renovate[bot] in [#377](https://github.com/nicholas-fedor/shoutrrr/pull/377)
- Update golangci/golangci-lint-action digest to fcfab0a by @renovate[bot] in [#376](https://github.com/nicholas-fedor/shoutrrr/pull/376)
- Update nicholas-fedor/go-proxy-pull-action digest to 28967b1 by @renovate[bot] in [#371](https://github.com/nicholas-fedor/shoutrrr/pull/371)
- Update github/codeql-action digest to f443b60 by @renovate[bot] in [#369](https://github.com/nicholas-fedor/shoutrrr/pull/369)
- Update nicholas-fedor/go-proxy-pull-action digest to f36283c by @renovate[bot] in [#368](https://github.com/nicholas-fedor/shoutrrr/pull/368)
- Update nicholas-fedor/go-proxy-pull-action digest to df60457 by @renovate[bot] in [#367](https://github.com/nicholas-fedor/shoutrrr/pull/367)
- Update nicholas-fedor/go-proxy-pull-action digest to 9d5bb93 by @renovate[bot] in [#366](https://github.com/nicholas-fedor/shoutrrr/pull/366)
- Update alpine:3.22.2 docker digest to 4b7ce07 by @renovate[bot] in [#365](https://github.com/nicholas-fedor/shoutrrr/pull/365)
- Update alpine docker tag to v3.22.2 by @renovate[bot] in [#364](https://github.com/nicholas-fedor/shoutrrr/pull/364)
- Update module golang.org/x/net to v0.46.0 by @renovate[bot] in [#362](https://github.com/nicholas-fedor/shoutrrr/pull/362)
- Update github/codeql-action action to v4 by @renovate[bot] in [#355](https://github.com/nicholas-fedor/shoutrrr/pull/355)
- Update module golang.org/x/oauth2 to v0.32.0 by @renovate[bot] in [#361](https://github.com/nicholas-fedor/shoutrrr/pull/361)
- Update cimg/go docker tag to v1.25.2 by @renovate[bot] in [#360](https://github.com/nicholas-fedor/shoutrrr/pull/360)
- Update module golang.org/x/net to v0.45.0 by @renovate[bot] in [#359](https://github.com/nicholas-fedor/shoutrrr/pull/359)
- Update nicholas-fedor/go-proxy-pull-action digest to 22f4f2d by @renovate[bot] in [#358](https://github.com/nicholas-fedor/shoutrrr/pull/358)
- Update dependency go to v1.25.2 by @renovate[bot] in [#357](https://github.com/nicholas-fedor/shoutrrr/pull/357)
- Update github/codeql-action digest to a8d1ac4 by @renovate[bot] in [#356](https://github.com/nicholas-fedor/shoutrrr/pull/356)
- Update dependency python to v3.14.0 by @renovate[bot] in [#354](https://github.com/nicholas-fedor/shoutrrr/pull/354)
- Update golangci/golangci-lint-action digest to 1d64cc1 by @renovate[bot] in [#353](https://github.com/nicholas-fedor/shoutrrr/pull/353)
- Update actions/attest-build-provenance digest to bed76f6 by @renovate[bot] in [#352](https://github.com/nicholas-fedor/shoutrrr/pull/352)

### New Contributors

- @PythonGermany made their first contribution in [#370](https://github.com/nicholas-fedor/shoutrrr/pull/370)

## [0.10.1] - 2025-10-04

### Documentation

- Update mike config and override by @nicholas-fedor in [#348](https://github.com/nicholas-fedor/shoutrrr/pull/348)

### Continuous Integration

- Implement mike plugin by @nicholas-fedor in [#347](https://github.com/nicholas-fedor/shoutrrr/pull/347)
- Fix circular dependency by @nicholas-fedor in [#341](https://github.com/nicholas-fedor/shoutrrr/pull/341)

### Chores

- Update Go module dependencies by @nicholas-fedor in [#349](https://github.com/nicholas-fedor/shoutrrr/pull/349)
- Update module github.com/onsi/ginkgo/v2 to v2.26.0 by @renovate[bot] in [#345](https://github.com/nicholas-fedor/shoutrrr/pull/345)
- Update github/codeql-action digest to 64d10c1 by @renovate[bot] in [#344](https://github.com/nicholas-fedor/shoutrrr/pull/344)
- Update golangci/golangci-lint-action digest to 7409966 by @renovate[bot] in [#343](https://github.com/nicholas-fedor/shoutrrr/pull/343)
- Update docker/login-action digest to 5e57cd1 by @renovate[bot] in [#342](https://github.com/nicholas-fedor/shoutrrr/pull/342)

## [0.10.0] - 2025-09-27

### Fixed

- Secure Teams webhook URL validation against unintended host matches by @nicholas-fedor in [#340](https://github.com/nicholas-fedor/shoutrrr/pull/340)

### Changed

- Organize services into categories by @nicholas-fedor in [#338](https://github.com/nicholas-fedor/shoutrrr/pull/338)

### Continuous Integration

- Add checkout step to clean-cache workflow by @nicholas-fedor in [#333](https://github.com/nicholas-fedor/shoutrrr/pull/333)
- Optimize CI/CD pipelines and workflows by @nicholas-fedor in [#324](https://github.com/nicholas-fedor/shoutrrr/pull/324)

### Chores

- Update actions/checkout action to v5 by @renovate[bot] in [#339](https://github.com/nicholas-fedor/shoutrrr/pull/339)
- Update github/codeql-action digest to 3599b3b by @renovate[bot] in [#337](https://github.com/nicholas-fedor/shoutrrr/pull/337)
- Update actions/setup-python digest to 2e3e4b1 by @renovate[bot] in [#336](https://github.com/nicholas-fedor/shoutrrr/pull/336)
- Update actions/checkout action to v5 by @renovate[bot] in [#335](https://github.com/nicholas-fedor/shoutrrr/pull/335)
- Update securego/gosec to v2.22.9 by @nicholas-fedor in [#332](https://github.com/nicholas-fedor/shoutrrr/pull/332)
- Update github/codeql-action digest to 303c0ae by @renovate[bot] in [#331](https://github.com/nicholas-fedor/shoutrrr/pull/331)
- Update actions/cache digest to 0057852 by @renovate[bot] in [#330](https://github.com/nicholas-fedor/shoutrrr/pull/330)
- Update actions/upload-artifact digest to 2848b2c by @renovate[bot] in [#329](https://github.com/nicholas-fedor/shoutrrr/pull/329)
- Update golangci/golangci-lint-action digest to f33eece by @renovate[bot] in [#328](https://github.com/nicholas-fedor/shoutrrr/pull/328)
- Update golangci/golangci-lint-action digest to 8061d10 by @renovate[bot] in [#326](https://github.com/nicholas-fedor/shoutrrr/pull/326)
- Update securego/gosec digest to f9c52aa by @renovate[bot] in [#327](https://github.com/nicholas-fedor/shoutrrr/pull/327)
- Update securego/gosec digest to 7b8713e by @renovate[bot] in [#325](https://github.com/nicholas-fedor/shoutrrr/pull/325)

## [0.9.1] - 2025-09-20

### Fixed

- Resolve unknown service error for signals scheme by @nicholas-fedor in [#323](https://github.com/nicholas-fedor/shoutrrr/pull/323)

## [0.9.0] - 2025-09-20

### Added

- Add Signal notification service support by @nicholas-fedor in [#319](https://github.com/nicholas-fedor/shoutrrr/pull/319)
- Add WeChat Work (WeCom) webhook notification service by @nicholas-fedor in [#318](https://github.com/nicholas-fedor/shoutrrr/pull/318)

### Fixed

- Handle dummy URLs in Signal and WeCom services for docs generation by @nicholas-fedor in [#320](https://github.com/nicholas-fedor/shoutrrr/pull/320)

### Documentation

- Add Signal and WeCom services to MkDocs navigation by @nicholas-fedor in [#321](https://github.com/nicholas-fedor/shoutrrr/pull/321)

### Chores

- Update actions/setup-python digest to 4267e28 by @renovate[bot] in [#317](https://github.com/nicholas-fedor/shoutrrr/pull/317)
- Update securego/gosec digest to 506407e by @renovate[bot] in [#316](https://github.com/nicholas-fedor/shoutrrr/pull/316)
- Update securego/gosec digest to 3ead143 by @renovate[bot] in [#315](https://github.com/nicholas-fedor/shoutrrr/pull/315)
- Update nicholas-fedor/govulncheck-action digest to 1e9ef2c by @renovate[bot] in [#314](https://github.com/nicholas-fedor/shoutrrr/pull/314)
- Update golangci/golangci-lint-action digest to f08454a by @renovate[bot] in [#313](https://github.com/nicholas-fedor/shoutrrr/pull/313)
- Update actions/setup-go digest to c0137ca by @renovate[bot] in [#312](https://github.com/nicholas-fedor/shoutrrr/pull/312)
- Update securego/gosec digest to e81fba3 by @renovate[bot] in [#311](https://github.com/nicholas-fedor/shoutrrr/pull/311)
- Update docker/login-action digest to 5b7b28b by @renovate[bot] in [#310](https://github.com/nicholas-fedor/shoutrrr/pull/310)
- Update actions/attest-build-provenance digest to 3752c92 by @renovate[bot] in [#309](https://github.com/nicholas-fedor/shoutrrr/pull/309)
- Update docker/setup-qemu-action digest to e77e806 by @renovate[bot] in [#308](https://github.com/nicholas-fedor/shoutrrr/pull/308)
- Update github/codeql-action digest to 192325c by @renovate[bot] in [#307](https://github.com/nicholas-fedor/shoutrrr/pull/307)
- Update module golang.org/x/net to v0.44.0 by @renovate[bot] in [#305](https://github.com/nicholas-fedor/shoutrrr/pull/305)
- Update github/codeql-action digest to d3678e2 by @renovate[bot] in [#304](https://github.com/nicholas-fedor/shoutrrr/pull/304)
- Update module github.com/spf13/viper to v1.21.0 by @renovate[bot] in [#303](https://github.com/nicholas-fedor/shoutrrr/pull/303)
- Update golangci/golangci-lint-action digest to 7574dab by @renovate[bot] in [#302](https://github.com/nicholas-fedor/shoutrrr/pull/302)
- Update docker/login-action digest to bdf14dc by @renovate[bot] in [#301](https://github.com/nicholas-fedor/shoutrrr/pull/301)
- Update golangci/golangci-lint-action digest to dc56f00 by @renovate[bot] in [#299](https://github.com/nicholas-fedor/shoutrrr/pull/299)
- Update securego/gosec digest to 4be6b11 by @renovate[bot] in [#300](https://github.com/nicholas-fedor/shoutrrr/pull/300)
- Update module golang.org/x/oauth2 to v0.31.0 by @renovate[bot] in [#298](https://github.com/nicholas-fedor/shoutrrr/pull/298)
- Update nicholas-fedor/go-proxy-pull-action digest to 5bb09e7 by @renovate[bot] in [#297](https://github.com/nicholas-fedor/shoutrrr/pull/297)
- Update github/codeql-action digest to f1f6e5f by @renovate[bot] in [#296](https://github.com/nicholas-fedor/shoutrrr/pull/296)
- Update module github.com/onsi/ginkgo/v2 to v2.25.3 by @renovate[bot] in [#295](https://github.com/nicholas-fedor/shoutrrr/pull/295)
- Update codecov/codecov-action digest to 5a10915 by @renovate[bot] in [#293](https://github.com/nicholas-fedor/shoutrrr/pull/293)
- Update cimg/go docker tag to v1.25.1 by @renovate[bot] in [#294](https://github.com/nicholas-fedor/shoutrrr/pull/294)
- Update codecov/codecov-action digest to 206148c by @renovate[bot] in [#292](https://github.com/nicholas-fedor/shoutrrr/pull/292)
- Update nicholas-fedor/govulncheck-action digest to 6bacd52 by @renovate[bot] in [#291](https://github.com/nicholas-fedor/shoutrrr/pull/291)

## [0.8.18] - 2025-09-04

### Documentation

- Update homepage by @nicholas-fedor in [#260](https://github.com/nicholas-fedor/shoutrrr/pull/260)

### Continuous Integration

- Correct permissions for build by @nicholas-fedor in [#270](https://github.com/nicholas-fedor/shoutrrr/pull/270)

### Chores

- Update module github.com/spf13/cobra to v1.10.1 by @renovate[bot] in [#290](https://github.com/nicholas-fedor/shoutrrr/pull/290)
- Update nicholas-fedor/go-proxy-pull-action digest to ca64499 by @renovate[bot] in [#288](https://github.com/nicholas-fedor/shoutrrr/pull/288)
- Update dependency go to v1.25.1 by @renovate[bot] in [#289](https://github.com/nicholas-fedor/shoutrrr/pull/289)
- Update github/codeql-action digest to 2d92b76 by @renovate[bot] in [#287](https://github.com/nicholas-fedor/shoutrrr/pull/287)
- Update actions/setup-go digest to 4469467 by @renovate[bot] in [#285](https://github.com/nicholas-fedor/shoutrrr/pull/285)
- Update actions/setup-python digest to e797f83 by @renovate[bot] in [#286](https://github.com/nicholas-fedor/shoutrrr/pull/286)
- Update module github.com/onsi/ginkgo/v2 to v2.25.2 by @renovate[bot] in [#284](https://github.com/nicholas-fedor/shoutrrr/pull/284)
- Update nicholas-fedor/govulncheck-action digest to d4283df by @renovate[bot] in [#283](https://github.com/nicholas-fedor/shoutrrr/pull/283)
- Update actions/setup-python digest to 3d1e2d2 by @renovate[bot] in [#282](https://github.com/nicholas-fedor/shoutrrr/pull/282)
- Update actions/setup-go digest to 1d76b95 by @renovate[bot] in [#281](https://github.com/nicholas-fedor/shoutrrr/pull/281)
- Update actions/attest-build-provenance digest to 0b6e980 by @renovate[bot] in [#280](https://github.com/nicholas-fedor/shoutrrr/pull/280)
- Update actions/attest-build-provenance digest to 864457a by @renovate[bot] in [#279](https://github.com/nicholas-fedor/shoutrrr/pull/279)
- Update actions/attest-build-provenance digest to 57aa2b0 by @renovate[bot] in [#278](https://github.com/nicholas-fedor/shoutrrr/pull/278)
- Update module github.com/onsi/gomega to v1.38.2 by @renovate[bot] in [#277](https://github.com/nicholas-fedor/shoutrrr/pull/277)
- Update golangci/golangci-lint-action digest to 3c28b2c by @renovate[bot] in [#276](https://github.com/nicholas-fedor/shoutrrr/pull/276)
- Update goreleaser/goreleaser-action digest to a08664b by @renovate[bot] in [#275](https://github.com/nicholas-fedor/shoutrrr/pull/275)
- Update actions/setup-python digest to 65b0712 by @renovate[bot] in [#274](https://github.com/nicholas-fedor/shoutrrr/pull/274)
- Update actions/attest-build-provenance digest to ff19f40 by @renovate[bot] in [#272](https://github.com/nicholas-fedor/shoutrrr/pull/272)
- Update golangci/golangci-lint-action digest to d65369c by @renovate[bot] in [#273](https://github.com/nicholas-fedor/shoutrrr/pull/273)
- Update securego/gosec digest to 5af1117 by @renovate[bot] in [#271](https://github.com/nicholas-fedor/shoutrrr/pull/271)
- Update references to new url by @nicholas-fedor in [#269](https://github.com/nicholas-fedor/shoutrrr/pull/269)
- Update module github.com/onsi/gomega to v1.38.1 by @renovate[bot] in [#268](https://github.com/nicholas-fedor/shoutrrr/pull/268)
- Update golangci/golangci-lint-action digest to 030ca6c by @renovate[bot] in [#267](https://github.com/nicholas-fedor/shoutrrr/pull/267)
- Update module github.com/onsi/ginkgo/v2 to v2.25.1 by @renovate[bot] in [#266](https://github.com/nicholas-fedor/shoutrrr/pull/266)
- Update github/codeql-action digest to 3c3833e by @renovate[bot] in [#264](https://github.com/nicholas-fedor/shoutrrr/pull/264)
- Update golangci/golangci-lint-action digest to c21e01f by @renovate[bot] in [#265](https://github.com/nicholas-fedor/shoutrrr/pull/265)
- Update docker/setup-buildx-action digest to 1583c0f by @renovate[bot] in [#263](https://github.com/nicholas-fedor/shoutrrr/pull/263)
- Update module github.com/onsi/ginkgo/v2 to v2.25.0 by @renovate[bot] in [#262](https://github.com/nicholas-fedor/shoutrrr/pull/262)
- Update codecov/codecov-action digest to 3cb13a1 by @renovate[bot] in [#261](https://github.com/nicholas-fedor/shoutrrr/pull/261)
- Update codecov/codecov-action digest to fdcc847 by @renovate[bot] in [#259](https://github.com/nicholas-fedor/shoutrrr/pull/259)
- Update module github.com/jarcoal/httpmock to v1.4.1 by @renovate[bot] in [#258](https://github.com/nicholas-fedor/shoutrrr/pull/258)
- Update module github.com/onsi/ginkgo/v2 to v2.24.0 by @renovate[bot] in [#256](https://github.com/nicholas-fedor/shoutrrr/pull/256)
- Update github/codeql-action digest to 96f518a by @renovate[bot] in [#255](https://github.com/nicholas-fedor/shoutrrr/pull/255)
- Update docker/setup-buildx-action digest to 4cc794f by @renovate[bot] in [#254](https://github.com/nicholas-fedor/shoutrrr/pull/254)
- Update securego/gosec digest to 287b46c by @renovate[bot] in [#253](https://github.com/nicholas-fedor/shoutrrr/pull/253)
- Update codecov/codecov-action digest to 39a2af1 by @renovate[bot] in [#252](https://github.com/nicholas-fedor/shoutrrr/pull/252)
- Update nicholas-fedor/go-proxy-pull-action digest to 40d406b by @renovate[bot] in [#251](https://github.com/nicholas-fedor/shoutrrr/pull/251)
- Bump Go version to 1.25.x for workflows by @nicholas-fedor in [#250](https://github.com/nicholas-fedor/shoutrrr/pull/250)
- Update dependency python to v3.13.7 by @renovate[bot] in [#249](https://github.com/nicholas-fedor/shoutrrr/pull/249)
- Update actions/attest-build-provenance digest to 8bd83f1 by @renovate[bot] in [#248](https://github.com/nicholas-fedor/shoutrrr/pull/248)
- Update securego/gosec digest to cee0aea by @renovate[bot] in [#247](https://github.com/nicholas-fedor/shoutrrr/pull/247)
- Update goreleaser/goreleaser-action digest to 35b9a27 by @renovate[bot] in [#246](https://github.com/nicholas-fedor/shoutrrr/pull/246)
- Update nicholas-fedor/go-proxy-pull-action digest to 46417d8 by @renovate[bot] in [#245](https://github.com/nicholas-fedor/shoutrrr/pull/245)
- Update nicholas-fedor/go-proxy-pull-action digest to 7740eae by @renovate[bot] in [#243](https://github.com/nicholas-fedor/shoutrrr/pull/243)
- Update nicholas-fedor/govulncheck-action digest to 1862128 by @renovate[bot] in [#244](https://github.com/nicholas-fedor/shoutrrr/pull/244)
- Update nicholas-fedor/govulncheck-action digest to d15b9b7 by @renovate[bot] in [#242](https://github.com/nicholas-fedor/shoutrrr/pull/242)
- Update actions/setup-go digest to e75c3e8 by @renovate[bot] in [#241](https://github.com/nicholas-fedor/shoutrrr/pull/241)
- Update actions/checkout digest to ff7abcd by @renovate[bot] in [#239](https://github.com/nicholas-fedor/shoutrrr/pull/239)
- Update cimg/go docker tag to v1.25.0 by @renovate[bot] in [#240](https://github.com/nicholas-fedor/shoutrrr/pull/240)
- Update dependency go to 1.25.x by @renovate[bot] in [#238](https://github.com/nicholas-fedor/shoutrrr/pull/238)
- Update dependency go to v1.25.0 by @renovate[bot] in [#237](https://github.com/nicholas-fedor/shoutrrr/pull/237)
- Update github/codeql-action digest to df55935 by @renovate[bot] in [#236](https://github.com/nicholas-fedor/shoutrrr/pull/236)
- Update actions/checkout action to v5 by @renovate[bot] in [#235](https://github.com/nicholas-fedor/shoutrrr/pull/235)
- Update nicholas-fedor/govulncheck-action digest to ae17d3c by @renovate[bot] in [#233](https://github.com/nicholas-fedor/shoutrrr/pull/233)
- Update cimg/go docker tag to v1.24.6 by @renovate[bot] in [#234](https://github.com/nicholas-fedor/shoutrrr/pull/234)
- Update golangci/golangci-lint-action digest to 9511564 by @renovate[bot] in [#232](https://github.com/nicholas-fedor/shoutrrr/pull/232)
- Update actions/attest-build-provenance digest to f0878de by @renovate[bot] in [#231](https://github.com/nicholas-fedor/shoutrrr/pull/231)
- Update docker/setup-buildx-action digest to af1b253 by @renovate[bot] in [#230](https://github.com/nicholas-fedor/shoutrrr/pull/230)
- Update securego/gosec digest to ef7adab by @renovate[bot] in [#228](https://github.com/nicholas-fedor/shoutrrr/pull/228)
- Update actions/checkout digest by @renovate[bot] in [#229](https://github.com/nicholas-fedor/shoutrrr/pull/229)
- Add codeblock title by @nicholas-fedor in [#227](https://github.com/nicholas-fedor/shoutrrr/pull/227)

## [0.8.17] - 2025-08-08

### Fixed

- Correct cache cleanup loop for proper iteration by @nicholas-fedor in [#224](https://github.com/nicholas-fedor/shoutrrr/pull/224)
- Add tzdata and ARG BASE_IMAGE in scratch stage by @nicholas-fedor in [#221](https://github.com/nicholas-fedor/shoutrrr/pull/221)
- Correct binary extraction for Linux and macOS by @nicholas-fedor in [#219](https://github.com/nicholas-fedor/shoutrrr/pull/219)
- Correct python cache requirements filepath by @nicholas-fedor in [#217](https://github.com/nicholas-fedor/shoutrrr/pull/217)
- Handle invalid service entries, add verbose comments, and fix path resolution in generate-service-config-docs.sh by @nicholas-fedor in [#216](https://github.com/nicholas-fedor/shoutrrr/pull/216)
- Add executable permissions for generate-service-config-docs.sh by @nicholas-fedor in [#211](https://github.com/nicholas-fedor/shoutrrr/pull/211)

### Documentation

- Correct alert blocks by @nicholas-fedor in [#215](https://github.com/nicholas-fedor/shoutrrr/pull/215)
- Correct logo path by @nicholas-fedor in [#212](https://github.com/nicholas-fedor/shoutrrr/pull/212)

### Chores

- Correct workflow permissions by @nicholas-fedor in [#226](https://github.com/nicholas-fedor/shoutrrr/pull/226)
- Use github secret instead of github.token by @nicholas-fedor in [#225](https://github.com/nicholas-fedor/shoutrrr/pull/225)
- Fix permissions and linting in workflows by @nicholas-fedor in [#223](https://github.com/nicholas-fedor/shoutrrr/pull/223)
- Fix sbom generation in prod build by @nicholas-fedor in [#222](https://github.com/nicholas-fedor/shoutrrr/pull/222)
- Update securego/gosec digest to ba592af by @renovate[bot] in [#220](https://github.com/nicholas-fedor/shoutrrr/pull/220)
- Add fetch depth to publish-docs workflow checkout step by @nicholas-fedor in [#218](https://github.com/nicholas-fedor/shoutrrr/pull/218)
- Update docker/setup-buildx-action digest to 2c8bcda by @renovate[bot] in [#213](https://github.com/nicholas-fedor/shoutrrr/pull/213)
- Update github/codeql-action digest to 76621b6 by @renovate[bot] in [#214](https://github.com/nicholas-fedor/shoutrrr/pull/214)
- Update docker/login-action digest to 184bdaa by @renovate[bot] in [#210](https://github.com/nicholas-fedor/shoutrrr/pull/210)
- Update actions/attest-build-provenance digest to 463e6df by @renovate[bot] in [#209](https://github.com/nicholas-fedor/shoutrrr/pull/209)
- Refactor project structure, documentation, ci workflows, and update dependencies by @nicholas-fedor in [#208](https://github.com/nicholas-fedor/shoutrrr/pull/208)

## [0.8.16] - 2025-08-07

### Added

- Add Timeout and RequireStartTLS, enhance error handling and docs by @nicholas-fedor in [#186](https://github.com/nicholas-fedor/shoutrrr/pull/186)
- Enable Go version updates with gomodTidy by @nicholas-fedor in [#184](https://github.com/nicholas-fedor/shoutrrr/pull/184)

### Fixed

- Use chore for go dependency updates by @nicholas-fedor in [#189](https://github.com/nicholas-fedor/shoutrrr/pull/189)

### Chores

- Update module golang.org/x/net to v0.43.0 by @renovate[bot] in [#207](https://github.com/nicholas-fedor/shoutrrr/pull/207)
- Update actions/cache digest to 0400d5f by @renovate[bot] in [#206](https://github.com/nicholas-fedor/shoutrrr/pull/206)
- Update dependency go to v1.24.6 by @renovate[bot] in [#203](https://github.com/nicholas-fedor/shoutrrr/pull/203)
- Update dependency python to v3.13.6 by @renovate[bot] in [#204](https://github.com/nicholas-fedor/shoutrrr/pull/204)
- Update goreleaser/goreleaser-action digest to e435ccd by @renovate[bot] in [#202](https://github.com/nicholas-fedor/shoutrrr/pull/202)
- Update nicholas-fedor/go-proxy-pull-action digest to ba81e12 by @renovate[bot] in [#201](https://github.com/nicholas-fedor/shoutrrr/pull/201)
- Update dependency go to v1.24.6 by @renovate[bot] in [#200](https://github.com/nicholas-fedor/shoutrrr/pull/200)
- Update golangci/golangci-lint-action digest to f9e969a by @renovate[bot] in [#199](https://github.com/nicholas-fedor/shoutrrr/pull/199)
- Update actions/setup-python digest to 9322b3c by @renovate[bot] in [#198](https://github.com/nicholas-fedor/shoutrrr/pull/198)
- Update docker/login-action digest to 184bdaa by @renovate[bot] in [#197](https://github.com/nicholas-fedor/shoutrrr/pull/197)
- Update goreleaser/goreleaser-action digest to 2ff5850 by @renovate[bot] in [#196](https://github.com/nicholas-fedor/shoutrrr/pull/196)
- Update goreleaser/goreleaser-action digest to ca48102 by @renovate[bot] in [#195](https://github.com/nicholas-fedor/shoutrrr/pull/195)
- Update docker/login-action digest to ef38ec3 by @renovate[bot] in [#194](https://github.com/nicholas-fedor/shoutrrr/pull/194)
- Update actions/setup-python digest to fbeb884 by @renovate[bot] in [#193](https://github.com/nicholas-fedor/shoutrrr/pull/193)
- Update actions/setup-python digest to 03bb615 by @renovate[bot] in [#192](https://github.com/nicholas-fedor/shoutrrr/pull/192)
- Update actions/setup-python digest to 36da51d by @renovate[bot] in [#191](https://github.com/nicholas-fedor/shoutrrr/pull/191)
- Update actions/setup-python digest to 3c6f142 by @renovate[bot] in [#190](https://github.com/nicholas-fedor/shoutrrr/pull/190)
- Update actions/checkout digest to 8edcb1b by @renovate[bot] in [#188](https://github.com/nicholas-fedor/shoutrrr/pull/188)
- Update module github.com/onsi/gomega to v1.38.0 by @renovate[bot] in [#187](https://github.com/nicholas-fedor/shoutrrr/pull/187)
- Update dependency go to v1.24.5 by @renovate[bot] in [#185](https://github.com/nicholas-fedor/shoutrrr/pull/185)
- Update actions/setup-python digest to 88ffd4d by @renovate[bot] in [#183](https://github.com/nicholas-fedor/shoutrrr/pull/183)
- Update nicholas-fedor/go-proxy-pull-action digest to c1e755b by @renovate[bot] in [#182](https://github.com/nicholas-fedor/shoutrrr/pull/182)
- Update actions/setup-go digest to 8e57b58 by @renovate[bot] in [#181](https://github.com/nicholas-fedor/shoutrrr/pull/181)
- Update nicholas-fedor/go-proxy-pull-action digest to d2df5a3 by @renovate[bot] in [#180](https://github.com/nicholas-fedor/shoutrrr/pull/180)
- Update alpine docker tag to v3.22.1 by @renovate[bot] in [#179](https://github.com/nicholas-fedor/shoutrrr/pull/179)
- Update golangci/golangci-lint-action digest to 3d16f46 by @renovate[bot] in [#178](https://github.com/nicholas-fedor/shoutrrr/pull/178)
- Update actions/setup-go digest to 7c0b336 by @renovate[bot] in [#176](https://github.com/nicholas-fedor/shoutrrr/pull/176)
- Update dependency go to v1.24.5 by @renovate[bot] in [#177](https://github.com/nicholas-fedor/shoutrrr/pull/177)
- Update module golang.org/x/net to v0.42.0 by @renovate[bot] in [#175](https://github.com/nicholas-fedor/shoutrrr/pull/175)
- Update cimg/go docker tag to v1.24.5 by @renovate[bot] in [#174](https://github.com/nicholas-fedor/shoutrrr/pull/174)
- Update nicholas-fedor/go-proxy-pull-action digest to 882cfc4 by @renovate[bot] in [#173](https://github.com/nicholas-fedor/shoutrrr/pull/173)
- Update cimg/go:1.24.4 docker digest to fbe3a29 by @renovate[bot] in [#172](https://github.com/nicholas-fedor/shoutrrr/pull/172)
- Update actions/setup-go digest to 6f26dcc by @renovate[bot] in [#171](https://github.com/nicholas-fedor/shoutrrr/pull/171)
- Update actions/setup-go digest to 8d4083a by @renovate[bot] in [#170](https://github.com/nicholas-fedor/shoutrrr/pull/170)
- Update golangci/golangci-lint-action digest to cbc80ac by @renovate[bot] in [#169](https://github.com/nicholas-fedor/shoutrrr/pull/169)
- Update golangci-lint and ensure compliance with updated linting rules by @nicholas-fedor in [#168](https://github.com/nicholas-fedor/shoutrrr/pull/168)
- Update goreleaser/goreleaser-action digest to 0931acf by @renovate[bot] in [#167](https://github.com/nicholas-fedor/shoutrrr/pull/167)
- Update actions/setup-python digest to 532b046 by @renovate[bot] in [#166](https://github.com/nicholas-fedor/shoutrrr/pull/166)
- Update golangci/golangci-lint-action digest to 4f58623 by @renovate[bot] in [#165](https://github.com/nicholas-fedor/shoutrrr/pull/165)
- Update golangci/golangci-lint-action digest to cc227bc by @renovate[bot] in [#164](https://github.com/nicholas-fedor/shoutrrr/pull/164)
- Update golangci/golangci-lint-action digest to f509bac by @renovate[bot] in [#163](https://github.com/nicholas-fedor/shoutrrr/pull/163)
- Update codecov/codecov-action digest to 2db07e3 by @renovate[bot] in [#161](https://github.com/nicholas-fedor/shoutrrr/pull/161)
- Update actions/setup-python digest to 1264885 by @renovate[bot] in [#159](https://github.com/nicholas-fedor/shoutrrr/pull/159)
- Update go deps by @nicholas-fedor in [#157](https://github.com/nicholas-fedor/shoutrrr/pull/157)

## [0.8.15] - 2025-06-24

### Chores

- Update to go 1.24.4 by @nicholas-fedor in [#156](https://github.com/nicholas-fedor/shoutrrr/pull/156)
- Update golangci/golangci-lint-action digest to 8861dcf by @renovate[bot] in [#155](https://github.com/nicholas-fedor/shoutrrr/pull/155)
- Update actions/setup-python digest to e9c40fb by @renovate[bot] in [#154](https://github.com/nicholas-fedor/shoutrrr/pull/154)
- Update actions/setup-python digest to 5fa0ee6 by @renovate[bot] in [#153](https://github.com/nicholas-fedor/shoutrrr/pull/153)
- Update actions/setup-go digest to fa96338 by @renovate[bot] in [#152](https://github.com/nicholas-fedor/shoutrrr/pull/152)
- Update nicholas-fedor/go-proxy-pull-action digest to 0aec514 by @renovate[bot] in [#151](https://github.com/nicholas-fedor/shoutrrr/pull/151)
- Update config by @nicholas-fedor in [#150](https://github.com/nicholas-fedor/shoutrrr/pull/150)
- Update golangci/golangci-lint-action digest to dee96ac by @renovate[bot] in [#149](https://github.com/nicholas-fedor/shoutrrr/pull/149)
- Update docker/login-action digest to 3d10084 by @renovate[bot] in [#148](https://github.com/nicholas-fedor/shoutrrr/pull/148)
- Update dependency python to v3.13.5 by @renovate[bot] in [#147](https://github.com/nicholas-fedor/shoutrrr/pull/147)
- Update actions/attest-build-provenance digest to e8998f9 by @renovate[bot] in [#145](https://github.com/nicholas-fedor/shoutrrr/pull/145)
- Update actions/setup-go digest to 4de67c0 by @renovate[bot] in [#146](https://github.com/nicholas-fedor/shoutrrr/pull/146)
- Update golangci/golangci-lint-action digest to cf2fd4c by @renovate[bot] in [#144](https://github.com/nicholas-fedor/shoutrrr/pull/144)
- Update cimg/go docker tag to v1.24.4 by @renovate[bot] in [#143](https://github.com/nicholas-fedor/shoutrrr/pull/143)
- Update golangci/golangci-lint-action digest to 09dada9 by @renovate[bot] in [#142](https://github.com/nicholas-fedor/shoutrrr/pull/142)
- Update nicholas-fedor/go-proxy-pull-action digest to 295b256 by @renovate[bot] in [#141](https://github.com/nicholas-fedor/shoutrrr/pull/141)
- Update module golang.org/x/net to v0.41.0 by @renovate[bot] in [#140](https://github.com/nicholas-fedor/shoutrrr/pull/140)
- Update dependency go to v1.24.4 by @renovate[bot] in [#139](https://github.com/nicholas-fedor/shoutrrr/pull/139)
- Update actions/checkout digest to 09d2aca by @renovate[bot] in [#138](https://github.com/nicholas-fedor/shoutrrr/pull/138)
- Update dependency python to v3.13.4 by @renovate[bot] in [#137](https://github.com/nicholas-fedor/shoutrrr/pull/137)
- Update codecov/codecov-action digest to 78f372e by @renovate[bot] in [#136](https://github.com/nicholas-fedor/shoutrrr/pull/136)
- Update golangci/golangci-lint-action digest to 5286ed6 by @renovate[bot] in [#135](https://github.com/nicholas-fedor/shoutrrr/pull/135)

## [0.8.14] - 2025-06-02

### Added

- Add manifest generation by @nicholas-fedor in [#132](https://github.com/nicholas-fedor/shoutrrr/pull/132)

### Fixed

- Revert changes by @nicholas-fedor in [#134](https://github.com/nicholas-fedor/shoutrrr/pull/134)
- Correct variable names by @nicholas-fedor in [#133](https://github.com/nicholas-fedor/shoutrrr/pull/133)

### Chores

- Update alpine docker tag to v3.22.0 by @renovate[bot] in [#131](https://github.com/nicholas-fedor/shoutrrr/pull/131)

## [0.8.13] - 2025-05-28

### Chores

- Update golangci/golangci-lint-action digest to 481777f by @renovate[bot] in [#130](https://github.com/nicholas-fedor/shoutrrr/pull/130)

## [0.8.11] - 2025-05-27

### Fixed

- Enhance version metadata handling for go install and Goreleaser builds by @nicholas-fedor in [#126](https://github.com/nicholas-fedor/shoutrrr/pull/126)

### Changed

- Minor updates and version update tweak by @nicholas-fedor in [#129](https://github.com/nicholas-fedor/shoutrrr/pull/129)
- GitHub Workflow Improvements by @nicholas-fedor in [#128](https://github.com/nicholas-fedor/shoutrrr/pull/128)

### Chores

- Refactor update-go-docs workflow by @nicholas-fedor in [#127](https://github.com/nicholas-fedor/shoutrrr/pull/127)

## [0.8.10] - 2025-05-27

### Fixed

- Improve shoutrrr handling of dynamic metadata by @nicholas-fedor in [#124](https://github.com/nicholas-fedor/shoutrrr/pull/124)
- Allow dummy URL in setURL for doc generation by @nicholas-fedor in [#113](https://github.com/nicholas-fedor/shoutrrr/pull/113)

### Changed

- Fix Lark doc generation by @nicholas-fedor in [#112](https://github.com/nicholas-fedor/shoutrrr/pull/112)
- Fix Lark doc generation by allowing empty host by @nicholas-fedor in [#111](https://github.com/nicholas-fedor/shoutrrr/pull/111)

### Chores

- Update golangci/golangci-lint-action digest to 3f6d2b9 by @renovate[bot] in [#122](https://github.com/nicholas-fedor/shoutrrr/pull/122)
- Update actions/setup-python digest to 5db1cf9 by @renovate[bot] in [#121](https://github.com/nicholas-fedor/shoutrrr/pull/121)
- Update codecov/codecov-action digest to 15559ed by @renovate[bot] in [#120](https://github.com/nicholas-fedor/shoutrrr/pull/120)
- Update golangci/golangci-lint-action digest to 58da348 by @renovate[bot] in [#119](https://github.com/nicholas-fedor/shoutrrr/pull/119)
- Update golangci/golangci-lint-action digest to 2086983 by @renovate[bot] in [#118](https://github.com/nicholas-fedor/shoutrrr/pull/118)
- Update codecov/codecov-action digest to 18283e0 by @renovate[bot] in [#117](https://github.com/nicholas-fedor/shoutrrr/pull/117)
- Update golangci/golangci-lint-action digest to 0b0f1dd by @renovate[bot] in [#116](https://github.com/nicholas-fedor/shoutrrr/pull/116)
- Update actions/setup-go digest to d35c59a by @renovate[bot] in [#115](https://github.com/nicholas-fedor/shoutrrr/pull/115)
- Update cimg/go docker tag to v1.24.3 by @renovate[bot] in [#114](https://github.com/nicholas-fedor/shoutrrr/pull/114)

## [0.8.9] - 2025-05-07

### Added

- Add support for Discord threads by @nicholas-fedor in [#110](https://github.com/nicholas-fedor/shoutrrr/pull/110)

### Chores

- Update dependency go to v1.24.3 by @renovate[bot] in [#109](https://github.com/nicholas-fedor/shoutrrr/pull/109)
- Update nicholas-fedor/go-proxy-pull-action digest to ad5d0f8 by @renovate[bot] in [#108](https://github.com/nicholas-fedor/shoutrrr/pull/108)
- Update actions/setup-go digest to 29694d7 by @renovate[bot] in [#107](https://github.com/nicholas-fedor/shoutrrr/pull/107)
- Update module golang.org/x/net to v0.40.0 by @renovate[bot] in [#106](https://github.com/nicholas-fedor/shoutrrr/pull/106)
- Update actions/setup-go digest to 78535dd by @renovate[bot] in [#105](https://github.com/nicholas-fedor/shoutrrr/pull/105)
- Update module golang.org/x/oauth2 to v0.30.0 by @renovate[bot] in [#104](https://github.com/nicholas-fedor/shoutrrr/pull/104)
- Update golangci/golangci-lint-action digest to 4d56fa9 by @renovate[bot] in [#103](https://github.com/nicholas-fedor/shoutrrr/pull/103)
- Update actions/setup-go digest to bb65d88 by @renovate[bot] in [#102](https://github.com/nicholas-fedor/shoutrrr/pull/102)
- Update actions/setup-go digest to 7f17e83 by @renovate[bot] in [#101](https://github.com/nicholas-fedor/shoutrrr/pull/101)
- Update actions/attest-build-provenance digest to db473fd by @renovate[bot] in [#100](https://github.com/nicholas-fedor/shoutrrr/pull/100)
- Update actions/setup-python digest to a26af69 by @renovate[bot] in [#99](https://github.com/nicholas-fedor/shoutrrr/pull/99)
- Update docker/login-action digest to 6d4b68b by @renovate[bot] in [#98](https://github.com/nicholas-fedor/shoutrrr/pull/98)
- Update docker/login-action digest to abd3abc by @renovate[bot] in [#97](https://github.com/nicholas-fedor/shoutrrr/pull/97)
- Update actions/setup-python digest to 30eafe9 by @renovate[bot] in [#96](https://github.com/nicholas-fedor/shoutrrr/pull/96)
- Update golangci/golangci-lint-action digest to a3942e2 by @renovate[bot] in [#95](https://github.com/nicholas-fedor/shoutrrr/pull/95)
- Update actions/setup-python digest to 6ed2c67 by @renovate[bot] in [#94](https://github.com/nicholas-fedor/shoutrrr/pull/94)
- Update codecov/codecov-action digest to ad3126e by @renovate[bot] in [#93](https://github.com/nicholas-fedor/shoutrrr/pull/93)
- Update golangci/golangci-lint-action digest to 7ecb048 by @renovate[bot] in [#92](https://github.com/nicholas-fedor/shoutrrr/pull/92)
- Update actions/setup-python digest to e348410 by @renovate[bot] in [#91](https://github.com/nicholas-fedor/shoutrrr/pull/91)

## [0.8.8] - 2025-04-10

### Added

- Add Lark notification service by @nicholas-fedor in [#90](https://github.com/nicholas-fedor/shoutrrr/pull/90)

### Chores

- Update dependency python to v3.13.3 by @renovate[bot] in [#89](https://github.com/nicholas-fedor/shoutrrr/pull/89)

## [0.8.7] - 2025-04-08

### Fixed

- Update test expected error message by @nicholas-fedor in [#88](https://github.com/nicholas-fedor/shoutrrr/pull/88)

### Chores

- Update Go version and dependencies by @nicholas-fedor in [#87](https://github.com/nicholas-fedor/shoutrrr/pull/87)
- Update module golang.org/x/net to v0.39.0 by @renovate[bot] in [#86](https://github.com/nicholas-fedor/shoutrrr/pull/86)
- Update module golang.org/x/oauth2 to v0.29.0 by @renovate[bot] in [#84](https://github.com/nicholas-fedor/shoutrrr/pull/84)
- Update module github.com/onsi/ginkgo/v2 to v2.23.4 by @renovate[bot] in [#85](https://github.com/nicholas-fedor/shoutrrr/pull/85)
- Update module github.com/onsi/gomega to v1.37.0 by @renovate[bot] in [#83](https://github.com/nicholas-fedor/shoutrrr/pull/83)
- Update dependency go to v1.24.2 by @renovate[bot] in [#81](https://github.com/nicholas-fedor/shoutrrr/pull/81)
- Update cimg/go docker tag to v1.24.2 by @renovate[bot] in [#80](https://github.com/nicholas-fedor/shoutrrr/pull/80)
- Update nicholas-fedor/go-proxy-pull-action digest to a4ce118 by @renovate[bot] in [#79](https://github.com/nicholas-fedor/shoutrrr/pull/79)
- Update codecov/codecov-action digest to f95a404 by @renovate[bot] in [#77](https://github.com/nicholas-fedor/shoutrrr/pull/77)
- Update golangci/golangci-lint-action digest to c2427fe by @renovate[bot] in [#78](https://github.com/nicholas-fedor/shoutrrr/pull/78)
- Update actions/setup-go digest to dca8468 by @renovate[bot] in [#76](https://github.com/nicholas-fedor/shoutrrr/pull/76)
- Update golangci/golangci-lint-action digest to a5307c8 by @renovate[bot] in [#75](https://github.com/nicholas-fedor/shoutrrr/pull/75)

## [0.8.6] - 2025-03-31

### Fixed

- Secure webhook regex and fix URL encoding by @nicholas-fedor in [#70](https://github.com/nicholas-fedor/shoutrrr/pull/70)
- Remove version tag by @nicholas-fedor in [#64](https://github.com/nicholas-fedor/shoutrrr/pull/64)

### Changed

- Apply resolved linter issues after golangci-lint v2 update by @nicholas-fedor in [#72](https://github.com/nicholas-fedor/shoutrrr/pull/72)
- Teams new webhook URL format (fixes broken teams notifications) by @serverleader in [#66](https://github.com/nicholas-fedor/shoutrrr/pull/66)

### Documentation

- Add serverleader as a contributor for code, and doc by @allcontributors[bot] in [#69](https://github.com/nicholas-fedor/shoutrrr/pull/69)

### Continuous Integration

- Temp disable linting on pr by @nicholas-fedor in [#68](https://github.com/nicholas-fedor/shoutrrr/pull/68)

### Chores

- Update goreleaser/goreleaser-action digest to 90c43f2 by @renovate[bot] in [#74](https://github.com/nicholas-fedor/shoutrrr/pull/74)
- Update golangci/golangci-lint-action digest to 2968cc1 by @renovate[bot] in [#73](https://github.com/nicholas-fedor/shoutrrr/pull/73)
- Update module golang.org/x/net to v0.38.0 by @renovate[bot] in [#71](https://github.com/nicholas-fedor/shoutrrr/pull/71)
- Update module github.com/spf13/viper to v1.20.1 by @renovate[bot] in [#67](https://github.com/nicholas-fedor/shoutrrr/pull/67)
- Update golangci/golangci-lint-action digest to dec74fa by @renovate[bot] in [#61](https://github.com/nicholas-fedor/shoutrrr/pull/61)
- Update golangci-lint config to v2 by @nicholas-fedor in [#65](https://github.com/nicholas-fedor/shoutrrr/pull/65)
- Update codecov/codecov-action digest to ea99328 by @renovate[bot] in [#63](https://github.com/nicholas-fedor/shoutrrr/pull/63)
- Update actions/setup-python digest to 8d9ed9a by @renovate[bot] in [#60](https://github.com/nicholas-fedor/shoutrrr/pull/60)
- Update module github.com/onsi/gomega to v1.36.3 by @renovate[bot] in [#59](https://github.com/nicholas-fedor/shoutrrr/pull/59)
- Update module github.com/onsi/ginkgo/v2 to v2.23.3 by @renovate[bot] in [#58](https://github.com/nicholas-fedor/shoutrrr/pull/58)
- Update module github.com/onsi/ginkgo/v2 to v2.23.2 by @renovate[bot] in [#57](https://github.com/nicholas-fedor/shoutrrr/pull/57)
- Update module github.com/onsi/ginkgo/v2 to v2.23.1 by @renovate[bot] in [#56](https://github.com/nicholas-fedor/shoutrrr/pull/56)
- Update actions/cache digest to 5a3ec84 by @renovate[bot] in [#55](https://github.com/nicholas-fedor/shoutrrr/pull/55)
- Update golangci/golangci-lint-action digest to 9938e10 by @renovate[bot] in [#54](https://github.com/nicholas-fedor/shoutrrr/pull/54)

### New Contributors

- @serverleader made their first contribution in [#66](https://github.com/nicholas-fedor/shoutrrr/pull/66)

## [0.8.5] - 2025-03-19

### Added

- Add DisableTLS and port preservation with fixes and tests by @nicholas-fedor in [#53](https://github.com/nicholas-fedor/shoutrrr/pull/53)
- Add sensitive data masking with --show-sensitive flag by @nicholas-fedor in [#46](https://github.com/nicholas-fedor/shoutrrr/pull/46)

### Fixed

- Sanitize error output to prevent sensitive data exposure by @nicholas-fedor in [#50](https://github.com/nicholas-fedor/shoutrrr/pull/50)

### Continuous Integration

- Add read-only permissions to Lint and Test workflows by @nicholas-fedor in [#48](https://github.com/nicholas-fedor/shoutrrr/pull/48)

### Chores

- Update golangci/golangci-lint-action digest to b91d580 by @renovate[bot] in [#52](https://github.com/nicholas-fedor/shoutrrr/pull/52)
- Update actions/setup-go digest to 0aaccfd by @renovate[bot] in [#51](https://github.com/nicholas-fedor/shoutrrr/pull/51)
- Update golangci/golangci-lint-action digest to 55c2c14 by @renovate[bot] in [#44](https://github.com/nicholas-fedor/shoutrrr/pull/44)
- Merge pull request #43 from nicholas-fedor/renovate/github.com-spf13-viper-1.x by @nicholas-fedor in [#43](https://github.com/nicholas-fedor/shoutrrr/pull/43)
- Update module github.com/spf13/viper to v1.20.0 by @renovate[bot]
- Merge pull request #42 from nicholas-fedor/renovate/docker-login-action-digest by @nicholas-fedor in [#42](https://github.com/nicholas-fedor/shoutrrr/pull/42)
- Update docker/login-action digest to 74a5d14 by @renovate[bot]

## [0.8.4] - 2025-03-14

### Added

- Add support for github actions digests by @nicholas-fedor

### Fixed

- Correct helper name by @nicholas-fedor

### Chores

- Merge pull request #41 from nicholas-fedor/renovate/nicholas-fedor-go-proxy-pull-action-digest by @nicholas-fedor in [#41](https://github.com/nicholas-fedor/shoutrrr/pull/41)
- Update nicholas-fedor/go-proxy-pull-action digest to 96d97dd by @renovate[bot]
- Merge pull request #40 from nicholas-fedor/renovate/actions-setup-python-digest by @nicholas-fedor in [#40](https://github.com/nicholas-fedor/shoutrrr/pull/40)
- Update actions/setup-python digest to 19e4675 by @renovate[bot]
- Merge pull request #38 from nicholas-fedor/renovate/golangci-golangci-lint-action-digest by @nicholas-fedor in [#38](https://github.com/nicholas-fedor/shoutrrr/pull/38)
- Update golangci/golangci-lint-action digest to 4696ba8 by @renovate[bot]
- Merge pull request #39 from nicholas-fedor/renovate/actions-setup-python-digest by @nicholas-fedor in [#39](https://github.com/nicholas-fedor/shoutrrr/pull/39)
- Update actions/setup-python digest to 6fd11e1 by @renovate[bot]
- Merge pull request #37 from nicholas-fedor/renovate/pin-dependencies by @nicholas-fedor in [#37](https://github.com/nicholas-fedor/shoutrrr/pull/37)
- Pin dependencies by @renovate[bot]
- Update to use config:best-practices by @nicholas-fedor
- Merge pull request #36 from nicholas-fedor/renovate/pin-dependencies by @nicholas-fedor in [#36](https://github.com/nicholas-fedor/shoutrrr/pull/36)
- Pin dependencies by @renovate[bot]
- Merge pull request #34 from nicholas-fedor/renovate/go-1.x by @nicholas-fedor in [#34](https://github.com/nicholas-fedor/shoutrrr/pull/34)
- Update dependency go to v1.24.1 by @renovate[bot]
- Merge pull request #32 from nicholas-fedor/renovate/actions-setup-go-digest by @nicholas-fedor in [#32](https://github.com/nicholas-fedor/shoutrrr/pull/32)
- Update actions/setup-go digest to c4c1141 by @renovate[bot]
- Merge pull request #33 from nicholas-fedor/renovate/codecov-codecov-action-digest by @nicholas-fedor in [#33](https://github.com/nicholas-fedor/shoutrrr/pull/33)
- Update codecov/codecov-action digest to 3440e5e by @renovate[bot]
- Merge pull request #31 from nicholas-fedor/renovate/codecov-codecov-action-digest by @nicholas-fedor in [#31](https://github.com/nicholas-fedor/shoutrrr/pull/31)
- Update codecov/codecov-action digest to cd4e7cf by @renovate[bot]
- Merge pull request #30 from nicholas-fedor/renovate/golangci-golangci-lint-action-digest by @nicholas-fedor in [#30](https://github.com/nicholas-fedor/shoutrrr/pull/30)
- Update golangci/golangci-lint-action digest to b871b4f by @renovate[bot]
- Merge pull request #28 from nicholas-fedor/renovate/golangci-golangci-lint-action-digest by @nicholas-fedor in [#28](https://github.com/nicholas-fedor/shoutrrr/pull/28)
- Update golangci/golangci-lint-action digest to d8648ac by @renovate[bot]
- Merge pull request #29 from nicholas-fedor/renovate/cimg-go-1.x by @nicholas-fedor in [#29](https://github.com/nicholas-fedor/shoutrrr/pull/29)
- Update cimg/go docker tag to v1.24.1 by @renovate[bot]
- Merge pull request #26 from nicholas-fedor/renovate/golang.org-x-net-0.x by @nicholas-fedor in [#26](https://github.com/nicholas-fedor/shoutrrr/pull/26)
- Update module golang.org/x/net to v0.37.0 by @renovate[bot]
- Merge pull request #25 from nicholas-fedor/renovate/golang.org-x-oauth2-0.x by @nicholas-fedor in [#25](https://github.com/nicholas-fedor/shoutrrr/pull/25)
- Update module golang.org/x/oauth2 to v0.28.0 by @renovate[bot]
- Merge pull request #27 from nicholas-fedor/renovate/github.com-onsi-ginkgo-v2-2.x by @nicholas-fedor in [#27](https://github.com/nicholas-fedor/shoutrrr/pull/27)
- Update module github.com/onsi/ginkgo/v2 to v2.23.0 by @renovate[bot]
- Merge pull request #23 from nicholas-fedor/renovate/golang.org-x-net-0.x by @nicholas-fedor in [#23](https://github.com/nicholas-fedor/shoutrrr/pull/23)
- Update module golang.org/x/net to v0.36.0 by @renovate[bot]
- Merge pull request #24 from nicholas-fedor/renovate/actions-setup-python-digest by @nicholas-fedor in [#24](https://github.com/nicholas-fedor/shoutrrr/pull/24)
- Update actions/setup-python digest to 9e62be8 by @renovate[bot]
- Merge pull request #22 from nicholas-fedor/renovate/golangci-golangci-lint-action-digest by @nicholas-fedor in [#22](https://github.com/nicholas-fedor/shoutrrr/pull/22)
- Update golangci/golangci-lint-action digest to 37d62ae by @renovate[bot]

## [0.8.3] - 2025-02-28

### Added

- Add failures package with tests and idiomatic refinements by @nicholas-fedor
- Address linter warnings by introducing constants by @nicholas-fedor

### Fixed

- Replace magic number 9 with MaxEmbeds constant in discord payload creation by @nicholas-fedor
- Replace magic numbers in telegram package with named constants by @nicholas-fedor
- Replace magic numbers with named constants in SMTP auth and encryption types by @nicholas-fedor
- Replace magic number 34 with constant in Pushbullet token validation by @nicholas-fedor

### Changed

- Merge pull request #21 from nicholas-fedor/fix-linter-issues by @nicholas-fedor in [#21](https://github.com/nicholas-fedor/shoutrrr/pull/21)
- Add minimum TLS version by @nicholas-fedor
- Add test coverage for GetID method by @nicholas-fedor
- Add test coverage for GetID method by @nicholas-fedor
- Add full test coverage to rocketchat package by @nicholas-fedor
- (fix) add additional test coverage by @nicholas-fedor
- (fix) Improve testing structure by @nicholas-fedor
- Use net.JoinHostPort for host:port construction in rocketchat service by @nicholas-fedor
- (lint) Add newline between cuddled assignments by @nicholas-fedor
- (fix) Replace magic number with const MaxMessageLength by @nicholas-fedor
- (fix) Add const MaximumNArgs to remain constant with maximum flags by @nicholas-fedor
- Add gochecknoinits to excluded linters by @nicholas-fedor
- (lint) rename function by @nicholas-fedor
- Migrate use of ...interface{} to ...any by @nicholas-fedor
- Remove dot imports and add TestWebhookURL constant by @nicholas-fedor
- Replace magic numbers with named constants by @nicholas-fedor
- (lint) remove duplicate test by @nicholas-fedor
- Use net.JoinHostPort for host:port construction in opsgenie tests by @nicholas-fedor
- (lint) add newline between assignments by @nicholas-fedor
- Replace magic numbers in createJSONToSend with named constants by @nicholas-fedor
- (lint) Add newline between assignments by @nicholas-fedor
- Replace magic number 2 with DefaultMessageValue constant in Initialize by @nicholas-fedor
- Enhance generic service config and tests with fixes and constants by @nicholas-fedor
- Replace repeated JSON string with constant by @nicholas-fedor
- Replace magic numbers with constants by @nicholas-fedor
- Replace magic numbers with named constants by @nicholas-fedor
- Fix - Replace package path reflection logic with service.GetID() method by @nicholas-fedor
- Update imports by @nicholas-fedor
- Replace numbers with defined constants by @nicholas-fedor
- Update .golangci.yaml by @nicholas-fedor

### Chores

- Merge pull request #20 from nicholas-fedor/renovate/codecov-codecov-action-digest by @nicholas-fedor in [#20](https://github.com/nicholas-fedor/shoutrrr/pull/20)
- Update codecov/codecov-action digest to 0565863 by @renovate[bot]

## [0.8.2] - 2025-02-25

### Changed

- Reapply zulip SetURL exemption for zulip://dummy@dummy.com in docs workflow by @nicholas-fedor
- Fix pushover SetURL and GetURL to use pointer receiver for ConfigQueryResolver in docs workflow by @nicholas-fedor
- Prevent Matrix client init and server calls for matrix://dummy@dummy.com in docs workflow by @nicholas-fedor
- Fix opsgenie SetURL to handle empty path for opsgenie://dummy@dummy.com in docs workflow by @nicholas-fedor
- Fix matrix Initialize to skip login for matrix://dummy@dummy.com in docs workflow by @nicholas-fedor
- Fix join SetURL to fully bypass validation for join://dummy@dummy.com in docs workflow by @nicholas-fedor
- Add dummy@dummy.com in the setURL method to bypass validation checks for docs generation by @nicholas-fedor
- Export configs to enable docs build by @nicholas-fedor
- Capitalize Config field in discord service to fix docs generation panic by @nicholas-fedor
- Initialize services in docs.go with proper logger to fix Config panic by @nicholas-fedor
- Force clean Go build in Publish Docs workflow by @nicholas-fedor
- Capitalize Config field in bark service to fix docs generation by @nicholas-fedor
- Add missing script to build docs by @nicholas-fedor
- Revert to original formatting by @nicholas-fedor
- Add cache keys by @nicholas-fedor
- Add Docker pulls by @nicholas-fedor
- Correct formatting by @nicholas-fedor
- Remove automatic deployment by @nicholas-fedor
- Add Docker pulls badge by @nicholas-fedor
- Update docs.yaml to run after successful build job in Release (Production) by @nicholas-fedor

## [0.8.1] - 2025-02-25

### Added

- Extra data and custom headers by @piksel
- Add support for message_thread_id by @yegle
- Add ntfy service by @piksel
- Wrap errors by @arnested
- Add support for custom client host by @piksel
- Add builtin JSON tpl by @piksel
- Send multiple messages when exceeding limits by @piksel
- Support reading message from stdin by @piksel
- Add support for icons by @JosephKav
- Add bark service by @piksel
- Add title support by @piksel
- Add bot API support by @piksel
- Add thread/reply support by @parrasajad
- Telegram generator/bot by @piksel
- Add docs command by @piksel
- Add matrix service by @piksel
- Add generic webhook service by @piksel
- Format engine overhaul by @piksel
- Add support for opsgenie by @piksel
- Add support for config struct and map fields by @piksel
- Format update, preparations for rich message support by @piksel
- Add support for gotify URL path by @piksel
- Ground work for rich message support by @piksel
- Add support for custom service URLs by @piksel
- Add standard title field by @piksel
- Add more config options and tests by @piksel
- Add tag-based query/params helper by @piksel
- Add support for implicit TLS by @piksel
- Add support for oauth2 and gmail generators by @piksel
- Add Rocket.chat support by @dmitry-kovalev
- Implement generator API and basic generator by @piksel
- Add basic join service support by @piksel
- Add title and priority parameters by @piksel
- Add zulip chat service by @arnested
- Add hangouts chat service by @arnested
- Feat(services) add mattermost service
- Add pushbullet service by @MrLuje
- Add basic XMPP service by @piksel
- Add IFTTT webhook service by @piksel
- Implement templating and multipart messages by @piksel
- Add queued sender implementation by @piksel
- Add pushbullet embryo by @simonaronsson
- Add plugin interfaces by @piksel
- Extend SMTP plugin support by @piksel
- Add simple smtp implementation by @piksel
- Add basic smtp plugin by @piksel

### Fixed

- Fix an incorrect printf and add a missing error check by @favonia
- Fix param url by @keocheung
- Fix param icon by @keocheung
- Treat all 2xx http responses as success by @eoleedi
- Dont treat plus in addresses as space by @piksel
- Prevent mutation of params by @piksel
- Remove duplicates so we don't send twice to the same service by @arnested
- Update docs and generator for private channels by @piksel
- Use `usestarttls` (match the docs) by @JosephKav
- Handle token ending in / by @piksel
- Text partitioning logic by @piksel
- Message size fixes by @piksel
- Limit attachments to 100 by @piksel
- Update/remove unused dependencies by @piksel
- Allow negative priority values by @piksel
- Allow title to be passed as prop by @piksel
- Remove extra semi in mime header by @piksel
- Handle nil logger in client by @piksel
- Replace props desc when empty by @piksel
- Check for nil logger by @piksel
- Use correct path in webhook URL by @piksel
- Avoid mutating passed params by @piksel
- Discord avatar override by @piksel
- Rename hangouts to google chat by @arnested
- Api changes for services in next by @piksel
- Rename channel into webhook ID by @piksel
- Allow title to be used as a Message by @piksel
- Allow title to be used as a value by @piksel
- Don't error when title prop is set by @piksel
- Logging via interface and set/update using api by @piksel
- Don't create meta embed when empty by @piksel
- Include redirects when tls is disabled by @piksel
- Skip unexported fields by @piksel
- Add/update stray linting comments by @piksel
- Fix generate compat by @piksel
- Fix generate compat by @piksel
- Fix payload root fields by @piksel
- Array, hex and URL escaping by @piksel
- Remove unsafe config constructor by @piksel
- Remove unsafe config constructor by @piksel
- Use better URL format and nicer output by @piksel
- Use attachments and add title and color fields by @piksel
- Use StringArray flag for url to not split on commas by @piksel
- Make xmpp compatible with latest version by @piksel
- Resolve outstanding golint errors by @piksel
- Add date header and make enums public by @piksel
- Send all devices in single request by @piksel
- Use pkr for fields to make them settable from url by @piksel
- Dont panic on send http errors by @piksel
- Fix codacy badge by @simonaronsson
- Handle errors better by @piksel
- Correctly handle time outs in send by @piksel
- Move xmpp service to the correct path by @piksel
- Use reflect.Indirect on Config for PropKeyResolver.set by @sentriz
- Config clone toAddresses by @sentriz
- Display fields in sorted order by @piksel
- Check for error before checking http.response
- Fix for https://github.com/containrrr/shoutrrr/issues/70 by @ellisab
- Use alpine CA certs to avoid dirty git state by @piksel
- Add CA cert bundle to docker image by @piksel
- Allow legacy CLI invocation and fix generate by @piksel
- Check for StartTLS support before requesting it by @piksel
- Fix typo by @simonaronsson
- Fix linting issues by @simonaronsson
- Fix env var resolution for verify and generate by @simonaronsson
- Fix errors by @simonaronsson
- Fix viper resolution and send args by @simonaronsson
- Fix error handling for telegram API by @piksel
- Fixed tests
- Fix spelling some more by @simonaronsson
- Fix spelling by @simonaronsson
- Fix issues reported by goreportcard by @simonaronsson
- Fix formatting by @simonaronsson
- Fix logo link by @simonaronsson
- Fix referencing issue with the discord config by @simonaronsson
- Lint error by @MrLuje
- Update golang.org/x/xerrors by @MrLuje
- Improve test coverage by @simonaronsson
- Fix codacy warnings by @simonaronsson
- Add shebang to build script by @piksel
- Additional lint fixes by @piksel
- Additional updates to broken parts of API by @piksel
- Remade API since the prior one was really broken by @piksel
- Simplify template API and make it optional by @piksel
- Using new API changes by @piksel
- Fix codacy warnings by @simonaronsson
- Fix codacy issues by @simonaronsson
- Fix sprintf error by @simonaronsson
- Fix codacy issues by @simonaronsson
- Fix readme by @simonaronsson
- Fix blank line issue by @simonaronsson

### Changed

- Update docs.yaml to run after successful Release (Production) workflow by @nicholas-fedor
- Revert path by @nicholas-fedor
- Update Build workflow: add QEMU and refine attestation subject-path to archives only by @nicholas-fedor
- Update goreleaser.yml by @nicholas-fedor
- Move Dockerfile to dockerfiles directory by @nicholas-fedor
- Update LICENSE to markdown by @nicholas-fedor
- Update .goreleaser.yml to version 2 and confirm main path by @nicholas-fedor
- Make lint workflow non-blocking for other jobs by @nicholas-fedor
- Update lint workflow to use golangci-lint default settings by @nicholas-fedor
- Merge branch 'fork-update' by @nicholas-fedor in [#17](https://github.com/nicholas-fedor/shoutrrr/pull/17)
- Refactor GetServiceConfig to remove unsafe package usage by @nicholas-fedor
- Update fork by @nicholas-fedor
- Set default client host by @piksel
- Update matrix docs to mention `title` caveat by @simonaronsson
- Add network-observe interface for snap by @simonaronsson
- Add network plug to snap by @simonaronsson
- Make the cli available as a snap by @simonaronsson
- Cleanup and improve GitHub Actions by @arnested
- Delete funding.yml by @simonaronsson
- Add security policy by @piksel
- Move CLI command to /shoutrrr by @arnested
- Create pull_request_template.md by @simonaronsson
- Add general basic tests for services by @piksel
- TLC by @piksel
- Mention the GitHub Action in the docs by @arnested
- Use absolute path for entrypoint in Dockerfile by @arnested
- Create post-release.yml by @simonaronsson
- Added few testcases for rawURL passed as path/#####channel  and path/#channel (used to segfault)
- Do not rewrite channel name without hashes by @ellisab
- Added custom port option for rocketchat
- Fix for issue https://github.com/containrrr/shoutrrr/issues/71
- Correct the ID part of webhook by @alii
- Allow sending of json messages to discord by @PssbleTrngle
- Add teams docs by @simonaronsson
- Merge pull request #32 from containrrr/fix/replace-cli by @simonaronsson
- Merge branch 'master' into fix/replace-cli by @piksel
- Add multiple url example by @simonaronsson
- Update README.md by @simonaronsson
- Run ci on pull requests by @simonaronsson
- Isolate the cli into it's own folder by @simonaronsson
- Add root cmd by @simonaronsson
- Reduce duplication by @simonaronsson
- Switch cli to use cobra and viper by @simonaronsson
- Execute from main file location by @simonaronsson
- Deploy image on each commit by @simonaronsson
- Switch to login action by @simonaronsson
- Use correct secret name by @simonaronsson
- Fetch secrets correctly by @simonaronsson
- Switch to password stdin by @simonaronsson
- Publish to dockerhub by @simonaronsson
- Merge pull request #48 from containrrr/fix/telegram-err-handling by @simonaronsson
- Merge pull request #38 from amirschnell/#35_Change_URL_format_for_mattermost by @simonaronsson
- Updated documentation
- Changed URL format for mattermost
- Merge pull request #43 from containrrr/feature/join by @simonaronsson
- Merge pull request #42 from arnested/dont-crash-on-no-senders by @simonaronsson
- Return error when sending with no senders created by @arnested
- Merge pull request #41 from containrrr/docs/pushover by @simonaronsson
- Merge pull request #40 from containrrr/feat/pushover-params by @simonaronsson
- Merge pull request #39 from arnested/zulip by @simonaronsson
- Update main.yml by @simonaronsson
- Update main.yml by @simonaronsson
- Add codecov publish to ci by @simonaronsson
- Add badges required by awesome-go by @simonaronsson
- Merge pull request #29 from amirschnell/master by @simonaronsson
- Corrected typos
- Added mattermost documentation
- Merge pull request #28 from arnested/fix-create-sernder-doc by @simonaronsson
- Merge pull request #27 from arnested/hangouts-doc-navigation by @simonaronsson
- Merge pull request #26 from containrrr/all-contributors/add-arnested by @simonaronsson
- Merge pull request #13 from arnested/hangouts-chat by @simonaronsson
- Merge pull request #25 from containrrr/all-contributors/add-arnested by @simonaronsson
- Merge pull request #23 from mbrandau/patch-1 by @simonaronsson
- Fix links by @mbrandau
- Merge pull request #24 from containrrr/all-contributors/add-simskij by @simonaronsson
- Update README.md by @simonaronsson
- Update README.md by @simonaronsson
- Update README.md by @simonaronsson
- Update README.md by @simonaronsson
- Merge pull request #22 from containrrr/all-contributors/add-MrLuje by @simonaronsson
- Merge pull request #21 from containrrr/all-contributors/add-lukapeschke by @simonaronsson
- Merge pull request #20 from containrrr/all-contributors/add-piksel by @simonaronsson
- Merge pull request #19 from containrrr/all-contributors/add-amirschnell by @simonaronsson
- Documentation by @mbrandau
- Move import by @simonaronsson
- Shorten readme and point at the docs by @simonaronsson
- Update README.md by @simonaronsson
- Update README.md by @simonaronsson
- Setup python 3
- Remove godacov again by @simonaronsson
- Deploy docs using mkocs
- Merge pull request #10 from MrLuje/pushbullet by @simonaronsson
- Typo & review by @MrLuje
- Update main.yml by @simonaronsson
- Update main.yml by @simonaronsson
- Upgrade xerrors pkg by @simonaronsson
- Update and rename go.yml to main.yml by @simonaronsson
- Create go.yml by @simonaronsson
- Trigger codacy by @simonaronsson
- Create funding.yml by @simonaronsson
- Improve test coverage for ifttt by @simonaronsson
- Improve test coverage of pushover by @simonaronsson
- Merge pull request #7 from lukapeschke/master by @simonaronsson
- Add support for Gotify notifications by @lukapeschke
- Update CONTRIBUTING.md by @simonaronsson
- Create CONTRIBUTING.md by @simonaronsson
- Update README.md by @simonaronsson
- Fix Codacy badge in README.md by @simonaronsson
- Add Codacy badge by @codacy-badger
- Use Params type and simplify router API by @piksel
- Add logo 🙏 by @simonaronsson
- Fix fmt/lint/vet by @simonaronsson
- Restructure and tidy up by @simonaronsson
- Add gitter webhook by @simonaronsson
- Fix lint/vet/code style and comments by @piksel
- Reorder and remove unused code by @piksel
- Split queryless and enumless config composites by @piksel
- Move to new split api by @piksel
- Move logging, add composites by @piksel
- Update README.md by @simonaronsson
- Rename to service and cleanup interface by @simonaronsson
- Merge branch 'master' of https://github.com/containrrr/shoutrrr into plugin-smtp by @piksel
- Update README.md by @simonaronsson
- Add teams routing by @simonaronsson
- Update README.md by @simonaronsson
- Add logic for msteams by @simonaronsson
- Remove idea folder by @simonaronsson
- Cleanup discord as well by @simonaronsson
- Clean up by @simonaronsson
- Skip integration tests if env vars are missing by @simonaronsson
- Make bogus token more obvious to prevent spam from GG by @simonaronsson
- Remove weird errors import by @simonaronsson
- Add discord, telegram, slack and pushover by @simonaronsson
- Additional removal of logrus deps by @simonaronsson
- Remove logrus from tests by @simonaronsson
- Add rudimentary support for telegram by @simonaronsson
- Mid refactoring by @simonaronsson
- Add tagline to readme by @simonaronsson
- Center badges by @simonaronsson
- Add badges by @simonaronsson
- Update README.md by @simonaronsson
- Add codacy integration by @simonaronsson
- Update README.md by @simonaronsson
- Add router and router tests by @simonaronsson
- Initial commit by @simonaronsson

### Documentation

- Mention usage in Green Orb by @atgreen
- Fix outdated documentation by @favonia
- Fix botched markdown tag by @piksel
- Add home assistant example by @piksel
- Make Zulip documentation examples more consistent by @arnested
- Fetch entire repo before pushing by @piksel
- Fix overview and add bark by @piksel
- Add basic usage info by @piksel
- Add JosephKav as a contributor for bug by @allcontributors[bot]
- Add JosephKav as a contributor for code by @allcontributors[bot]
- Add justinsteven as a contributor for bug by @allcontributors[bot]
- Add darktohka as a contributor for code by @allcontributors[bot]
- Update overview URL example by @piksel
- Update telegram, matrix and cli output by @piksel
- Update url extraction docs by @piksel
- Fix references to `master` branch by @piksel
- Add multi-version support by @piksel
- Add basic service docs by @piksel
- Move non-released services to own section by @piksel
- Add missing pages, reorder and tidy up by @piksel
- Fix broken markdown on index page by @piksel
- Use explicit edit URL pointing to default branch by @zoispag
- Darken colors for increased contrast by @piksel
- Add related projects
- Update badges and reduce logo size by @piksel
- Add props usage by @piksel
- Add claycooper as a contributor by @allcontributors[bot]
- Fix link to overview by @claycooper
- Add JonasPf as a contributor by @allcontributors[bot]
- Fix generate docs and expand on getting started by @piksel
- Add sentriz as a contributor [skip ci] by @allcontributors[bot]
- Use custom theme colors by @piksel
- Add proxy documentation by @piksel
- Add ellisab as a contributor by @allcontributors[bot]
- Add atighineanu as a contributor by @allcontributors[bot]
- Update paths to logotype by @piksel
- Add new vectorized logotype by @piksel
- Update site_url to new apex domain by @piksel
- Fix missing link by @piksel
- Update nav menu with new services by @piksel
- Add basic documentation by @piksel
- Fix logotype url by @piksel
- Add favicon and transparent logotype by @piksel
- Fix path to logotype in mkdocs by @piksel
- Add some branding to mkdocs by @piksel
- Update pushover URL format (again) by @piksel
- Update pushover URL format by @piksel
- Add codehilite markdown extension by @piksel
- Fix CreateSender() return values by @arnested
- Add hangouts chat to navigation by @arnested
- Update .all-contributorsrc [skip ci] by @allcontributors[bot]
- Update README.md [skip ci] by @allcontributors[bot]
- Update .all-contributorsrc [skip ci] by @allcontributors[bot]
- Update README.md [skip ci] by @allcontributors[bot]
- Update .all-contributorsrc [skip ci] by @allcontributors[bot]
- Update README.md [skip ci] by @allcontributors[bot]
- Update .all-contributorsrc [skip ci] by @allcontributors[bot]
- Update README.md [skip ci] by @allcontributors[bot]
- Update .all-contributorsrc [skip ci] by @allcontributors[bot]
- Update README.md [skip ci] by @allcontributors[bot]
- Update .all-contributorsrc [skip ci] by @allcontributors[bot]
- Update README.md [skip ci] by @allcontributors[bot]
- Create .all-contributorsrc [skip ci] by @allcontributors[bot]
- Update README.md [skip ci] by @allcontributors[bot]
- Update readme by @MrLuje
- Fix README links by @piksel
- Fix logotype URL by @piksel
- Add missing documentation by @piksel
- Update comments for changed and added properties by @piksel
- Add missing go docs by @piksel

### Tests

- Additional format tests/cleanup by @piksel
- Add generator test by @piksel
- Add basic renderer tests by @piksel
- Add service compliance test suite by @piksel
- Add tests for new params by @piksel
- Add basic XMPP tests by @piksel
- Add more test coverage and test utils by @piksel
- Add additional test coverage by @piksel

### Continuous Integration

- Fix path to docs command by @piksel
- Add manual dispatch by @piksel
- Fix git cli syntax by @piksel
- Set repo token creds by @piksel
- Add git settings for mkdocs by @piksel
- Fix mkdocs material clone by @piksel
- Fix goreleaser config for new cli by @piksel
- Change test runner to 'go test' by @piksel

### Chores

- Merge pull request #18 from nicholas-fedor/renovate/codecov-codecov-action-digest by @nicholas-fedor in [#18](https://github.com/nicholas-fedor/shoutrrr/pull/18)
- Update codecov/codecov-action digest to 2488e99 by @renovate[bot]
- Merge pull request #19 from nicholas-fedor/renovate/golangci-golangci-lint-action-digest by @nicholas-fedor in [#19](https://github.com/nicholas-fedor/shoutrrr/pull/19)
- Update golangci/golangci-lint-action digest to 7b561e5 by @renovate[bot]
- Merge pull request #16 from nicholas-fedor/renovate/golang.org-x-oauth2-0.x by @nicholas-fedor in [#16](https://github.com/nicholas-fedor/shoutrrr/pull/16)
- Update module golang.org/x/oauth2 to v0.27.0 by @renovate[bot]
- Merge pull request #9 from nicholas-fedor/renovate/github.com-spf13-cobra-1.x by @nicholas-fedor in [#9](https://github.com/nicholas-fedor/shoutrrr/pull/9)
- Update module github.com/spf13/cobra to v1.9.1 by @renovate[bot]
- Merge pull request #11 from nicholas-fedor/renovate/golang.org-x-net-0.x by @nicholas-fedor in [#11](https://github.com/nicholas-fedor/shoutrrr/pull/11)
- Update module golang.org/x/net to v0.35.0 by @renovate[bot]
- Merge pull request #7 from nicholas-fedor/renovate/github.com-onsi-ginkgo-v2-2.x by @nicholas-fedor in [#7](https://github.com/nicholas-fedor/shoutrrr/pull/7)
- Update module github.com/onsi/ginkgo/v2 to v2.22.2 by @renovate[bot]
- Merge pull request #6 from nicholas-fedor/renovate/github.com-fatih-color-1.x by @nicholas-fedor in [#6](https://github.com/nicholas-fedor/shoutrrr/pull/6)
- Update module github.com/fatih/color to v1.18.0 by @renovate[bot]
- Merge pull request #10 from nicholas-fedor/renovate/github.com-spf13-viper-1.x by @nicholas-fedor in [#10](https://github.com/nicholas-fedor/shoutrrr/pull/10)
- Update module github.com/spf13/viper to v1.19.0 by @renovate[bot]
- Merge pull request #8 from nicholas-fedor/renovate/github.com-onsi-gomega-1.x by @nicholas-fedor in [#8](https://github.com/nicholas-fedor/shoutrrr/pull/8)
- Update module github.com/onsi/gomega to v1.36.2 by @renovate[bot]
- Merge pull request #5 from nicholas-fedor/renovate/alpine-3.x by @nicholas-fedor in [#5](https://github.com/nicholas-fedor/shoutrrr/pull/5)
- Update alpine docker tag to v3.21.3 by @renovate[bot]
- Merge pull request #13 from nicholas-fedor/renovate/azure-docker-login-2.x by @nicholas-fedor in [#13](https://github.com/nicholas-fedor/shoutrrr/pull/13)
- Update azure/docker-login action to v2 by @renovate[bot]
- Merge pull request #14 from nicholas-fedor/renovate/codecov-codecov-action-5.x by @nicholas-fedor in [#14](https://github.com/nicholas-fedor/shoutrrr/pull/14)
- Update codecov/codecov-action action to v5 by @renovate[bot]
- Merge pull request #15 from nicholas-fedor/renovate/goreleaser-goreleaser-action-6.x by @nicholas-fedor in [#15](https://github.com/nicholas-fedor/shoutrrr/pull/15)
- Update goreleaser/goreleaser-action action to v6 by @renovate[bot]
- Merge pull request #12 from nicholas-fedor/renovate/golang.org-x-oauth2-0.x by @nicholas-fedor in [#12](https://github.com/nicholas-fedor/shoutrrr/pull/12)
- Update module golang.org/x/oauth2 to v0.26.0 by @renovate[bot]
- Merge pull request #2 from nicholas-fedor/renovate/github.com-jarcoal-httpmock-1.x by @nicholas-fedor in [#2](https://github.com/nicholas-fedor/shoutrrr/pull/2)
- Update module github.com/jarcoal/httpmock to v1.3.1 by @renovate[bot]
- Merge pull request #3 from nicholas-fedor/renovate/github.com-mattn-go-colorable-0.x by @nicholas-fedor in [#3](https://github.com/nicholas-fedor/shoutrrr/pull/3)
- Update module github.com/mattn/go-colorable to v0.1.14 by @renovate[bot]
- Merge pull request #1 from nicholas-fedor/renovate/configure by @nicholas-fedor in [#1](https://github.com/nicholas-fedor/shoutrrr/pull/1)
- Add renovate.json by @renovate[bot]
- Bump actions/setup-python from 4 to 5 by @dependabot[bot]
- Bump actions/setup-go from 4 to 5 by @dependabot[bot]
- Bump alpine from 3.18.5 to 3.19.0 by @dependabot[bot]
- Bump alpine from 3.18.4 to 3.18.5 by @dependabot[bot]
- Bump goreleaser/goreleaser-action from 4 to 5 by @dependabot[bot]
- Bump actions/checkout from 3 to 4 by @dependabot[bot]
- Bump alpine from 3.18.3 to 3.18.4 by @dependabot[bot]
- Bump github.com/onsi/ginkgo/v2 from 2.9.2 to 2.12.0 by @dependabot[bot]
- Bump golang.org/x/net from 0.8.0 to 0.14.0 by @dependabot[bot]
- Bump alpine from 3.18.2 to 3.18.3 by @dependabot[bot]
- Add simple release notes script by @piksel
- Bump alpine from 3.18.0 to 3.18.2 by @dependabot[bot]
- Bump alpine from 3.17.3 to 3.18.0 by @dependabot[bot]
- Bump actions/setup-go from 3 to 4 by @dependabot[bot]
- Bump actions/checkout from 2 to 3 by @dependabot[bot]
- Bump go version to v1.18 by @piksel
- Bump alpine from 3.17.1 to 3.17.3 by @dependabot[bot]
- Bump alpine from 3.17.0 to 3.17.1 by @dependabot[bot]
- Bump goreleaser/goreleaser-action from 3 to 4 by @dependabot[bot]
- Bump github.com/spf13/viper from 1.13.0 to 1.14.0 by @dependabot[bot]
- Bump alpine from 3.16.2 to 3.17.0 by @dependabot[bot]
- Bump github.com/onsi/ginkgo/v2 from 2.3.1 to 2.4.0 by @dependabot[bot]
- Bump github.com/spf13/cobra from 1.6.0 to 1.6.1 by @dependabot[bot]
- Bulk update dependencies by @piksel
- Bump actions/setup-python from 1 to 4 by @dependabot[bot]
- Bump actions/checkout from 1 to 3 by @dependabot[bot]
- Bump alpine from 3.11 to 3.16.2 by @dependabot[bot]
- Bump versions by @piksel
- Switch from deprecated discordapp.com domain by @darktohka
- Merge pr #160: assert service compliance by @piksel
- Move deploy docs to separate workflow by @piksel
- Reduce cyclomatic complexity for failures by @simonaronsson
- Move kind comparisons to util by @simonaronsson

### New Contributors

- @nicholas-fedor made their first contribution
- @renovate[bot] made their first contribution
- @dependabot[bot] made their first contribution
- @atgreen made their first contribution
- @favonia made their first contribution
- @piksel made their first contribution
- @keocheung made their first contribution
- @eoleedi made their first contribution
- @simonaronsson made their first contribution
- @yegle made their first contribution
- @arnested made their first contribution
- @allcontributors[bot] made their first contribution
- @JosephKav made their first contribution
- @darktohka made their first contribution
- @parrasajad made their first contribution
- @zoispag made their first contribution
- @ made their first contribution
- @claycooper made their first contribution
- @sentriz made their first contribution
- @ellisab made their first contribution
- @alii made their first contribution
- @dmitry-kovalev made their first contribution
- @PssbleTrngle made their first contribution
- @mbrandau made their first contribution
- @MrLuje made their first contribution
- @lukapeschke made their first contribution
- @codacy-badger made their first contribution

## Compare Releases

- [unreleased](https://github.com/nicholas-fedor/shoutrrr/compare/v0.29.0...HEAD)
- [0.29.0](https://github.com/nicholas-fedor/shoutrrr/compare/v0.28.0...v0.29.0)
- [0.28.0](https://github.com/nicholas-fedor/shoutrrr/compare/v0.27.0...v0.28.0)
- [0.27.0](https://github.com/nicholas-fedor/shoutrrr/compare/v0.26.0...v0.27.0)
- [0.26.0](https://github.com/nicholas-fedor/shoutrrr/compare/v0.25.1...v0.26.0)
- [0.25.1](https://github.com/nicholas-fedor/shoutrrr/compare/v0.25.0...v0.25.1)
- [0.25.0](https://github.com/nicholas-fedor/shoutrrr/compare/v0.24.0...v0.25.0)
- [0.24.0](https://github.com/nicholas-fedor/shoutrrr/compare/v0.23.0...v0.24.0)
- [0.23.0](https://github.com/nicholas-fedor/shoutrrr/compare/v0.22.1...v0.23.0)
- [0.22.1](https://github.com/nicholas-fedor/shoutrrr/compare/v0.22.0...v0.22.1)
- [0.22.0](https://github.com/nicholas-fedor/shoutrrr/compare/v0.21.2...v0.22.0)
- [0.21.2](https://github.com/nicholas-fedor/shoutrrr/compare/v0.21.0...v0.21.2)
- [0.21.0](https://github.com/nicholas-fedor/shoutrrr/compare/v0.20.0...v0.21.0)
- [0.20.0](https://github.com/nicholas-fedor/shoutrrr/compare/v0.19.0...v0.20.0)
- [0.19.0](https://github.com/nicholas-fedor/shoutrrr/compare/v0.18.0...v0.19.0)
- [0.18.0](https://github.com/nicholas-fedor/shoutrrr/compare/v0.17.2...v0.18.0)
- [0.17.2](https://github.com/nicholas-fedor/shoutrrr/compare/v0.17.1...v0.17.2)
- [0.17.1](https://github.com/nicholas-fedor/shoutrrr/compare/v0.17.0...v0.17.1)
- [0.17.0](https://github.com/nicholas-fedor/shoutrrr/compare/v0.16.3...v0.17.0)
- [0.16.3](https://github.com/nicholas-fedor/shoutrrr/compare/v0.16.2...v0.16.3)
- [0.16.2](https://github.com/nicholas-fedor/shoutrrr/compare/v0.16.1...v0.16.2)
- [0.16.1](https://github.com/nicholas-fedor/shoutrrr/compare/v0.16.0...v0.16.1)
- [0.16.0](https://github.com/nicholas-fedor/shoutrrr/compare/v0.15.1...v0.16.0)
- [0.15.1](https://github.com/nicholas-fedor/shoutrrr/compare/v0.15.0...v0.15.1)
- [0.15.0](https://github.com/nicholas-fedor/shoutrrr/compare/v0.14.3...v0.15.0)
- [0.14.3](https://github.com/nicholas-fedor/shoutrrr/compare/v0.14.2...v0.14.3)
- [0.14.2](https://github.com/nicholas-fedor/shoutrrr/compare/v0.14.1...v0.14.2)
- [0.14.1](https://github.com/nicholas-fedor/shoutrrr/compare/v0.14.0...v0.14.1)
- [0.14.0](https://github.com/nicholas-fedor/shoutrrr/compare/v0.13.2...v0.14.0)
- [0.13.2](https://github.com/nicholas-fedor/shoutrrr/compare/v0.13.1...v0.13.2)
- [0.13.1](https://github.com/nicholas-fedor/shoutrrr/compare/v0.13.0...v0.13.1)
- [0.13.0](https://github.com/nicholas-fedor/shoutrrr/compare/v0.12.1...v0.13.0)
- [0.12.1](https://github.com/nicholas-fedor/shoutrrr/compare/v0.12.0...v0.12.1)
- [0.12.0](https://github.com/nicholas-fedor/shoutrrr/compare/v0.11.1...v0.12.0)
- [0.11.1](https://github.com/nicholas-fedor/shoutrrr/compare/v0.11.0...v0.11.1)
- [0.11.0](https://github.com/nicholas-fedor/shoutrrr/compare/v0.10.3...v0.11.0)
- [0.10.3](https://github.com/nicholas-fedor/shoutrrr/compare/v0.10.1...v0.10.3)
- [0.10.1](https://github.com/nicholas-fedor/shoutrrr/compare/v0.10.0...v0.10.1)
- [0.10.0](https://github.com/nicholas-fedor/shoutrrr/compare/v0.9.1...v0.10.0)
- [0.9.1](https://github.com/nicholas-fedor/shoutrrr/compare/v0.9.0...v0.9.1)
- [0.9.0](https://github.com/nicholas-fedor/shoutrrr/compare/v0.8.18...v0.9.0)
- [0.8.18](https://github.com/nicholas-fedor/shoutrrr/compare/v0.8.17...v0.8.18)
- [0.8.17](https://github.com/nicholas-fedor/shoutrrr/compare/v0.8.16...v0.8.17)
- [0.8.16](https://github.com/nicholas-fedor/shoutrrr/compare/v0.8.15...v0.8.16)
- [0.8.15](https://github.com/nicholas-fedor/shoutrrr/compare/v0.8.14...v0.8.15)
- [0.8.14](https://github.com/nicholas-fedor/shoutrrr/compare/v0.8.13...v0.8.14)
- [0.8.13](https://github.com/nicholas-fedor/shoutrrr/compare/v0.8.11...v0.8.13)
- [0.8.11](https://github.com/nicholas-fedor/shoutrrr/compare/v0.8.10...v0.8.11)
- [0.8.10](https://github.com/nicholas-fedor/shoutrrr/compare/v0.8.9...v0.8.10)
- [0.8.9](https://github.com/nicholas-fedor/shoutrrr/compare/v0.8.8...v0.8.9)
- [0.8.8](https://github.com/nicholas-fedor/shoutrrr/compare/v0.8.7...v0.8.8)
- [0.8.7](https://github.com/nicholas-fedor/shoutrrr/compare/v0.8.6...v0.8.7)
- [0.8.6](https://github.com/nicholas-fedor/shoutrrr/compare/v0.8.5...v0.8.6)
- [0.8.5](https://github.com/nicholas-fedor/shoutrrr/compare/v0.8.4...v0.8.5)
- [0.8.4](https://github.com/nicholas-fedor/shoutrrr/compare/v0.8.3...v0.8.4)
- [0.8.3](https://github.com/nicholas-fedor/shoutrrr/compare/v0.8.2...v0.8.3)
- [0.8.2](https://github.com/nicholas-fedor/shoutrrr/compare/v0.8.1...v0.8.2)

<!-- generated by git-cliff -->
