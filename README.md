<p align="center">
  <img src="docs/logo.png" alt="wego raincoat gopher mascot" width="160">
</p>

<h1 align="center">wego</h1>

<p align="center">
  <a href="https://github.com/schachmat/wego/actions/workflows/go-build-test.yml"><img src="https://github.com/schachmat/wego/actions/workflows/go-build-test.yml/badge.svg" alt="Go Build and Test"></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white" alt="Go Version"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-ISC-blue.svg" alt="License: ISC"></a>
  <a href="https://schachmat.github.io/wego/"><img src="https://img.shields.io/badge/docs-User%20Guide-0b6bcb" alt="User Guide"></a>
</p>

**wego** is a fast, hackable weather client for the terminal written in Go. It separates weather providers (*backends*) from output renderers (*frontends*) behind two small interfaces, keeping the codebase easy to read, test offline, and extend.

![wego terminal weather screenshot](https://schachmat.github.io/wego/wego.gif)

> **Looking to install, configure, or troubleshoot `wego`?**
> Visit the **[User Guide & Support Site](https://schachmat.github.io/wego/)** for the interactive `wegorc` config builder, all backend setup guides, location aliases, unit systems, color options, and FAQs.

## Quick Start

Install from source (or install a [prepackaged Linux/BSD/Homebrew package](https://schachmat.github.io/wego/#installation)):

```shell
go install github.com/schachmat/wego@latest
wego London
```

Run `wego --man` for the built-in manual page, or head to **[schachmat.github.io/wego](https://schachmat.github.io/wego/)** for full setup and usage docs.

## Architecture

`wego` uses a lightweight compile-time plugin registry powered by `init()` side effects. `main.go` delegates to `run` / `runApp` in `app.go`, which blank-imports `backends` and `frontends`, calls `Setup()` on every registered plugin, parses config and flags natively via `config.go` (auto-migrating renamed 2.x keys/values), resolves location aliases, validates per-dimension units, wires global `--lang`, checks the atomic disk cache, calls `be.Fetch(ctx, ...)` with an overall 30-second deadline, and hands the canonical `iface.Data` struct to `fe.Render(w, data, units)`.

```text
wego/
├── main.go              # Thin entry point calling run(...)
├── app.go               # Isolated FlagSet runner, --man, --lang, units, fetch deadline
├── cache.go             # Language-aware atomic disk cache (0600)
├── config.go            # Native wegorc parser, 3.0 migration, CLI flag rewriter
├── aliases.go           # Location alias parsing and chain resolution
├── iface/
│   ├── iface.go         # Domain model, Backend/LangBackend/Frontend interfaces & registries
│   ├── units.go         # Per-dimension Units, Beaufort, parse/validation helpers
│   └── atomic.go        # Shared atomic file writer
├── backends/            # Weather providers: openmeteo, owm, smhi, yrno, weatherapi,
│   │                    # pirateweather, weatherxu, caiyun, wwo, json
│   ├── apikey.go        # ResolveAPIKey, requireAPIKey, RedactAPIKey
│   ├── httpclient.go    # Shared 15s-timeout HTTP client
│   ├── httpjson.go      # Shared fetchBytes / fetchJSON / debugf helpers
│   ├── location.go      # Strict lat,lon parser & cached Open-Meteo geocoder
│   ├── days.go          # Chronological slot-to-day grouping helper
│   └── convert.go       # Pointer and canonical unit conversion helpers
├── frontends/           # Renderers: aat, emoji, md, json
│   ├── colors.go        # --monochrome, --dual-temp, NO_COLOR, COLORFGBG, newErrWriter
│   ├── format.go        # Shared temp/wind/visibility/rain/geo formatters
│   ├── layout.go        # Slot selection, width-aware padding, row/day boxing
│   ├── icons.go         # WeatherCode icon maps (aatIcons, emojiIcons)
│   ├── i18n.go          # Localized UI strings via frontends.SetLang
│   ├── units.go         # Rounding helpers and dualTemp state
│   ├── astro.go         # Shared sunrise/sunset formatting
│   └── alerts.go        # Shared weather alert formatting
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
go run . --backend json --location backends/testdata/json/sample.json --cache-ttl 0 --frontend aat
NO_COLOR=1 go run . --backend json --location backends/testdata/json/sample.json --cache-ttl 0 --frontend emoji
go run . --man | head -n 40
```

## Adding a Backend

A backend implements `iface.Backend` and registers itself in `init()`:

```go
package backends

import (
	"context"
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

func (c *exampleConfig) Fetch(ctx context.Context, location string, numdays int) (iface.Data, error) {
	// apiKey, err := requireAPIKey(c.apiKey, c.apiKeyFile, "example", "https://example.com/")
	// coords, displayName, err := ResolveLatLon(ctx, location)
	// err = fetchJSON(ctx, reqURL, apiKey, c.debug, &resp)
	// ... normalize into iface.Cond canonical units, return iface.Data
	return iface.Data{}, nil
}

func init() {
	iface.AllBackends["example"] = &exampleConfig{}
}
```

Backend checklist:

* **Free tier required**: only add providers that offer at least a free tier (see [`CONTRIBUTING.md`](CONTRIBUTING.md)).
* **Unique flag prefixes**: `Setup()` runs for *all* plugins on every invocation, and every registered flag is persisted into `wegorc`. Keep the registry key, filename (`backends/<key>.go`), and flag prefix (`<key>-...`) identical.
* **Shared helpers & API key redaction**: use `requireAPIKey` / `ResolveAPIKey` and `RedactAPIKey` (`backends/apikey.go`), `fetchJSON` / `fetchJSONWithHeaders` / `debugf` (`backends/httpjson.go`), and `ResolveLatLon` (`backends/location.go`) when the upstream API requires `lat,lon`.
* **Optional localization**: backends that request localized descriptions from their upstream API should implement `iface.LangBackend` (`Lang() string`, `SetLang(string)`) and default `<key>-lang` to `""` so empty values inherit from global `--lang`.
* **Canonical `iface.Cond` units**: `TempC` / `FeelsLikeC` in `°C`, `PrecipM` in **meters/hour** (`mm/h / 1000`), `VisibleDistM` in **meters** (`km * 1000`), `WindspeedKmph` / `WindGustKmph` in `km/h`, `WinddirDegree` in `[0, 359]`, and `nil` pointers when a field is unavailable rather than fabricating zeros.
* **Offline tests**: add unit tests using `net/http/httptest` or JSON fixtures—never call live weather APIs from tests.
* **Docs**: add the new backend's exact registry key and flags to [`docs/index.html`](docs/index.html) and [`docs/app.js`](docs/app.js).

## Adding a Frontend

A frontend implements `iface.Frontend` (`Setup()` and `Render(w io.Writer, weather iface.Data, units iface.Units) error`) and registers itself in `init()` into `iface.AllFrontends["<name>"]`.

Frontend checklist:

* Prefix any plugin-specific flags (e.g. `<key>-coords`) in `Setup()`.
* Write to `w` and return errors rather than calling `log.Fatal` or writing directly to `os.Stdout`.
* Convert units via `iface.Units` helpers (`Temp`, `Speed`, `Distance`).
* **Nil-check** all optional pointer fields on `iface.Cond` before dereferencing.
* Map **every** `iface.WeatherCode` constant from `iface.AllWeatherCodes()` in `frontends/icons.go` (unmapped codes return an error from `Render`).
* Respect `isMonochrome()`, `darkBackground()`, and `newErrWriter` from `frontends/colors.go`, and compute terminal widths with `mattn/go-runewidth`.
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
