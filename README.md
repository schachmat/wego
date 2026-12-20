# wego

[![Go Build and Test](https://github.com/schachmat/wego/actions/workflows/go-build-test.yml/badge.svg)](https://github.com/schachmat/wego/actions/workflows/go-build-test.yml)
[![Go Version](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License: ISC](https://img.shields.io/badge/License-ISC-blue.svg)](LICENSE)
[![User Guide](https://img.shields.io/badge/docs-User%20Guide-0b6bcb)](https://schachmat.github.io/wego/)

**wego** is a fast, hackable weather client for the terminal written in Go. It separates weather providers (*backends*) from output renderers (*frontends*) behind two small interfaces, keeping the codebase easy to read, test offline, and extend.

![wego terminal weather screenshot](https://schachmat.github.io/wego/wego.gif)

> **Looking to install, configure, or troubleshoot `wego`?**
> Visit the **[User Guide & Support Site](https://schachmat.github.io/wego/)** for the interactive `wegorc` config builder, all backend setup guides, location aliases, unit systems, color options, and FAQs.

## Quick Start

Install from source (or install a [prepackaged Linux/BSD/Homebrew package](https://schachmat.github.io/wego/#installation)):

```shell
go install github.com/schachmat/wego@latest
wego -b openmeteo -l 40.71,-74.01
```

Run `wego --man` for the built-in manual page, or head to **[schachmat.github.io/wego](https://schachmat.github.io/wego/)** for full setup and usage docs.

## Architecture

`wego` uses a lightweight compile-time plugin registry powered by `init()` side effects. `main.go` blank-imports `backends` and `frontends`, calls `Setup()` on every registered plugin, parses config and flags natively via `config.go`, resolves location aliases, checks the disk cache, calls `be.Fetch(...)`, and hands the canonical `iface.Data` struct to `fe.Render(...)`.

```text
wego/
├── main.go              # Entry point, flags, config resolution, caching, --man
├── config.go            # Native wegorc config and flag parser
├── aliases.go           # Location alias parsing and chain resolution
├── iface/
│   └── iface.go         # Domain model (Data, Day, Cond, Astro, WeatherCode),
│                        # unit conversions, Backend/Frontend interfaces & registries
├── backends/            # Weather data providers (10 built-in, incl. local json)
│   └── apikey.go        # Shared ResolveAPIKey(key, keyFile) helper
├── frontends/           # Renderers: ascii-art-table, emoji, markdown, json
│   └── colors.go        # --monochrome, NO_COLOR, COLORFGBG helpers
└── docs/                # Static GitHub Pages user & support site
```

## Development & Testing

No API keys or network access are needed to build, lint, or run the test suite:

```shell
go build -v ./...
go test -v ./...
golangci-lint run
```

### Offline smoke testing

Combine the `json` backend with `--cache-ttl 0` to iterate on frontends, unit systems, or color handling locally using a serialized `iface.Data` file:

```shell
go run . --backend json --location path/to/fixture.json --cache-ttl 0 --frontend ascii-art-table
NO_COLOR=1 go run . --backend json --location path/to/fixture.json --cache-ttl 0 --frontend emoji
go run . --man | head -n 40
```

## Adding a Backend

A backend implements `iface.Backend` and registers itself in `init()`:

```go
package backends

import (
	"flag"

	"github.com/schachmat/wego/iface"
)

type exampleConfig struct {
	apiKey     string
	apiKeyFile string
	debug      bool
}

func (c *exampleConfig) Setup() {
	flag.StringVar(&c.apiKey, "example-api-key", "", "example backend: API `KEY`")
	flag.StringVar(&c.apiKeyFile, "example-api-key-file", "", "example backend: path to `FILE` containing the API key")
	flag.BoolVar(&c.debug, "example-debug", false, "example backend: print raw requests and responses")
}

func (c *exampleConfig) Fetch(location string, numdays int) iface.Data {
	// apiKey := ResolveAPIKey(c.apiKey, c.apiKeyFile)
	// ... fetch, normalize into iface.Cond canonical units, return iface.Data
	return iface.Data{}
}

func init() {
	iface.AllBackends["example"] = &exampleConfig{}
}
```

Backend checklist:

* **Free tier required**: only add providers that offer at least a free tier (see [`CONTRIBUTING.md`](CONTRIBUTING.md)).
* **Unique flag prefixes**: `Setup()` runs for *all* plugins on every invocation, and every registered flag is persisted into `wegorc`.
* **API key files**: support both `<name>-api-key` and `<name>-api-key-file` using `ResolveAPIKey` from `backends/apikey.go`, and **redact keys** in debug logs (see `safeURI` in `backends/pirateweather.net.go`).
* **Canonical `iface.Cond` units**: `TempC` / `FeelsLikeC` in `°C`, `PrecipM` in **meters/hour** (`mm/h / 1000`), `VisibleDistM` in **meters** (`km * 1000`), `WindspeedKmph` / `WindGustKmph` in `km/h`, `WinddirDegree` in `[0, 359]`, and `nil` pointers when a field is unavailable rather than fabricating zeros.
* **Offline tests**: add unit tests using `net/http/httptest` or JSON fixtures—never call live weather APIs from tests.
* **Docs**: add the new backend's exact registry key and flags to [`docs/index.html`](docs/index.html) and [`docs/app.js`](docs/app.js).

## Adding a Frontend

A frontend implements `iface.Frontend` and registers itself in `init()` into `iface.AllFrontends["<name>"]`.

Frontend checklist:

* Prefix any plugin-specific flags (e.g. `<short>-coords`) in `Setup()`.
* Convert units via `iface.UnitSystem` helpers (`Temp`, `Speed`, `Distance`).
* **Nil-check** all optional pointer fields on `iface.Cond` before dereferencing.
* Map **every** `iface.WeatherCode` constant in `iface/iface.go` (unmapped codes terminate rendering).
* Respect `isMonochrome()` and `darkBackground()` from `frontends/colors.go`, and compute terminal widths with `mattn/go-runewidth`.
* Add offline tests in `frontends/` and update [`docs/index.html`](docs/index.html).

## Contributing

Contributions of all sizes are welcome—bug fixes, new backends, frontend polish, tests, and documentation improvements!

* **Adding a plugin**: walk through the step-by-step tutorial in [`docs/how-to-write-a-new-backend-or-frontend.md`](docs/how-to-write-a-new-backend-or-frontend.md).
* Start with [`CONTRIBUTING.md`](CONTRIBUTING.md) and browse open [`pull-requests-welcome` issues](https://github.com/schachmat/wego/issues?q=is%3Aissue+is%3Aopen+label%3Apull-requests-welcome).
* **No new external Go dependencies**: keep `go.mod` minimal so OS distribution packaging stays simple. Stick to the Go standard library and existing dependencies.
* **Keep docs in `docs/`**: end-user documentation lives in [`docs/`](docs/) (plain HTML/CSS/JS, no build step) and deploys automatically to GitHub Pages on merge to `master`.
* For contributor conventions and PR details, see [`AGENTS.md`](AGENTS.md) and [`.github/pull_request_template.md`](.github/pull_request_template.md).

## License

`wego` is released under the [ISC License](LICENSE).
