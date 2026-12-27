# AGENTS.md

Guidance for coding agents working in `github.com/schachmat/wego` (a terminal weather client written in Go).

## Project Rules & Constraints

- **No new Go dependencies**: Do not add external Go modules to `go.mod` (`CONTRIBUTING.md` explicitly forbids new dependencies to keep OS distro packaging simple). Stick to the Go standard library and existing dependencies (`go-colorable`, `go-runewidth`, `mango`, `roff`, `golang.org/x/sys`).
- **New backends require a free tier**: Per `CONTRIBUTING.md`, only add weather backends that offer at least a free tier.
- **Go version**: `go.mod` targets Go `1.27`. License is ISC.

## Architecture & Repository Layout

`wego` uses a lightweight compile-time plugin registry via `init()` side effects:

- `main.go` — Thin entry point: `os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))`.
- `app.go` — Application runner (`run`, `runApp`) with an isolated `flag.FlagSet` per invocation, returning errors (no `log.Fatal`). Scopes `flag.CommandLine` only around `frontends.Setup()`, `backends.Setup()` and plugin `Setup()` calls, defines global flags (including `--lang`), handles `--man` man-page generation (`mango`/`roff`), resolves config path, parses config + flags (via `config.go`), validates `--units` presets and `--temp-unit` / `--wind-unit` / `--dist-unit` overrides via `iface.ResolveUnits`, applies positional shortcut args, resolves location aliases (via `aliases.go`), resolves effective UI and backend language (`resolveLanguage` → `frontends.SetLang` / `iface.LangBackend`), checks/writes disk cache (via `cache.go`), calls `be.Fetch(ctx, ...)` with a 30-second overall deadline covering geocoding and weather requests, and calls `fe.Render(stdout, r, units)`.
- `cache.go` — Weather disk cache (`os.TempDir()/wego-cache-<sha256>.json`, default `--cache-ttl=1h`, `0` disables) keyed by backend, location, days, and language (for `iface.LangBackend`), using atomic `0600` writes via `iface.WriteFileAtomic`.
- `config.go` — Native `wegorc` config and flag parser (`parseConfigAndFlags`, `parseConfig`, `writeConfig`, `migrateFlagArgs`). Loads persisted defaults before `fs.Parse` so `fs.Visit` only sees explicit CLI flags, deduplicates shorthand flags, automatically migrates renamed 3.0 config keys (`weather-api-*`, `jsn-no-indent`) and plugin values (`backend`/`frontend`) in place, rewrites renamed CLI flags with deprecation warnings on stderr, preserves obsolete keys with a warning, and rewrites the file in place only when changed.
- `aliases.go` — Location alias parsing and resolution (`parseAliases`, `resolveAliasesPath`, `loadAliasesFile`, `lookupAlias`, `resolveLocation`). Supports `-a`/`--alias` (errors if unknown) and `-location-aliases`/`-aliases` flags, plus reading an `aliases` file in the config directory (or `.wego-aliases` for legacy dotfiles like `~/.wegorc`).
- `iface/iface.go` — Shared domain model (`Data`, `Day`, `Cond`, `Astro`, `LatLon`, `Alert`, `WeatherCode`, `AllWeatherCodes`), `Backend` (`Fetch(ctx context.Context, location string, numdays int) (Data, error)`) / optional `LangBackend` (`Lang()`, `SetLang(lang)`) / `Frontend` (`Render(w io.Writer, weather Data, units Units) error`) interfaces, and global plugin maps (`iface.AllBackends`, `iface.AllFrontends`).
- `iface/units.go` — Per-dimension unit types (`Units`, `TempUnit`, `SpeedUnit`, `DistUnit`), presets (`UnitsMetric`, `UnitsImperial`, `UnitsSi`, `UnitsMetricMs`, `UnitsMetricBft`, `UnitsImperialBft`), `Beaufort(kmph)`, conversion methods (`Temp`, `Speed`, `Distance`), and parse/validation helpers (`ParseUnits`, `ParseTempUnit`, `ParseSpeedUnit`, `ParseDistUnit`, `ResolveUnits`).
- `iface/atomic.go` — Shared `WriteFileAtomic(path, data, perm)` helper used by both `cache.go` and `backends/location.go`.
- `backends/` — Weather data providers. Each file registers itself in `init()` into `iface.AllBackends["<name>"]` and declares its flags in `Setup()`.
  - `backends/apikey.go` — Shared `ResolveAPIKey(key, keyFile)` and `requireAPIKey(key, keyFile, backend, signupURL)` helpers supporting `*-api-key-file` with inline `*-api-key` precedence and whitespace trimming, plus `RedactAPIKey(s, apiKey)` for redacting API keys in logs and errors.
  - `backends/httpclient.go` — Shared `httpClient` with a 15-second timeout used across network backends.
  - `backends/httpjson.go` — Shared HTTP/JSON helpers (`debugf`, `httpStatusError`, `fetchBytes`, `fetchJSONWithHeaders`, `fetchJSON`) with 2xx validation, 512-byte error body snippets, API key redaction, and stderr debug logging.
  - `backends/days.go` — Shared `groupSlotsByDay(slots, numdays, loc)` helper for chronologically grouping hourly slots into forecast days.
  - `backends/convert.go` — Shared unit/pointer conversion helpers (`ptr`, `mmToM`, `msToKmh`, `kmToM`, `fracToPct`).
  - `backends/location.go` — Strict `lat,lon` parser (`parseLatLon`, `latLonQuery`, `isLatLon`) and keyless Open-Meteo geocoder (`GeocodeLocation(ctx, ...)`, `ResolveLatLon(ctx, ...)`) with a 30-day disk cache under `os.UserCacheDir()/wego` for `lat,lon`-only backends. `ResolveLatLonZone(ctx, location)` additionally returns the place's time zone for APIs that only report UTC times (`yrno`, `smhi`): city names use the zone from the geocoding answer (no extra request), `lat,lon` locations call `ResolveTimezone(ctx, coords)` (Open-Meteo lookup with coordinates rounded to 0.1°, cached 30 days) unless the global `--timezone-lookup=false` flag (registered by `backends.Setup()`) selects the system time zone.
- `frontends/` — Output renderers. Each file registers itself in `init()` into `iface.AllFrontends["<name>"]` and declares its flags in `Setup()`.
  - `frontends/colors.go` — Shared terminal color utilities, `frontends.Setup()` (registering global `--monochrome` and `--dual-temp`), `renderWriter` / `newErrWriter` (honoring `isMonochrome()` / `NO_COLOR` and preserving write errors even through `colorable.NewNonColorable`), and `darkBackground()` (`COLORFGBG`).
  - `frontends/format.go` — Shared value formatters (`fmtTempColored`, `fmtTempPlain`, `fmtWind`, `windArrow`, `tempColor`, `windColor`, `fmtVisibility`, `fmtRain`, `fmtGeo`).
  - `frontends/layout.go` — Shared ANSI regexp (`ansiEscapeRe`), `selectSlots`, `padWidth`, `padPlain`, `renderRow`, and `boxDay`.
  - `frontends/icons.go` — Package-level `aatIcons` and `emojiIcons` maps.
  - `frontends/i18n.go` — Localized UI strings for headers, dates, and astronomy, configured via `frontends.SetLang` (no `flag.Lookup`).
  - `frontends/units.go` — Rounding helpers (`roundInt`, `roundTenths`) and `dualTemp` state.
  - `frontends/astro.go`, `frontends/alerts.go` — Shared sunrise/sunset and weather alert formatting helpers.
  - `frontends/termwidth*.go` — Terminal width detection for narrow-terminal cell stacking.

### Registered Backends

All backend registry keys, flag prefixes, and filenames match (`backends/<key>.go`):

| Registry key (`--backend`) | File | Auth / Location | Flags |
|---|---|---|---|
| `openmeteo` *(default)* | `backends/openmeteo.go` | Keyless (commercial key optional); `lat,lon` or city (via geocoder) | `-openmeteo-api-key`, `-openmeteo-api-key-file`, `-openmeteo-debug` |
| `owm` | `backends/owm.go` | API key; city or `lat,lon` | `-owm-api-key`, `-owm-api-key-file`, `-owm-lang`, `-owm-debug` |
| `smhi` | `backends/smhi.go` | Keyless; `lat,lon` or city (via geocoder; Nordics only; SNOW v1 API) | *(none)* |
| `yrno` | `backends/yrno.go` | Keyless (custom `User-Agent` required); `lat,lon` or city (via geocoder) | `-yrno-user-agent`, `-yrno-debug` |
| `weatherapi` | `backends/weatherapi.go` | API key; city or `lat,lon` | `-weatherapi-api-key`, `-weatherapi-api-key-file`, `-weatherapi-lang`, `-weatherapi-debug` |
| `pirateweather` | `backends/pirateweather.go` | API key; `lat,lon` or city (via geocoder) | `-pirateweather-api-key`, `-pirateweather-api-key-file`, `-pirateweather-debug` |
| `weatherxu` | `backends/weatherxu.go` | API key; `lat,lon` or city (via geocoder) | `-weatherxu-api-key`, `-weatherxu-api-key-file`, `-weatherxu-debug` |
| `caiyun` | `backends/caiyun.go` | API key; `lat,lon` or city (via geocoder; China-focused) | `-caiyun-api-key`, `-caiyun-api-key-file`, `-caiyun-lang`, `-caiyun-debug` |
| `wwo` | `backends/wwo.go` | Legacy/paid API key (`wwoConditionCodes.txt` is reference data) | `-wwo-api-key`, `-wwo-api-key-file`, `-wwo-lang`, `-wwo-debug` |
| `json` | `backends/json.go` | Local file path to serialized `iface.Data` JSON | *(none)* |

### Registered Frontends

All frontend registry keys, flag prefixes, and filenames match (`frontends/<key>.go`):

| Registry key (`--frontend`) | File | Flags |
|---|---|---|
| `aat` *(default)* | `frontends/aat.go` | `-aat-coords`, `-aat-compact` |
| `emoji` | `frontends/emoji.go` | *(none)* |
| `md` | `frontends/md.go` | `-md-coords` |
| `json` | `frontends/json.go` | `-json-no-indent` |

## Critical Invariants & Pitfalls

### Canonical Units in `iface.Cond`

All backends **must** normalize API responses into `iface.Cond`'s canonical units; frontends convert via `iface.Units`:

- `TempC`, `FeelsLikeC`: degrees Celsius (`°C`).
- `PrecipM`: **meters per hour** (`m/h`) — *not* millimeters (divide `mm/h` by `1000`).
- `VisibleDistM`: **meters** (`m`) — *not* kilometers (multiply `km` by `1000`).
- `WindspeedKmph`, `WindGustKmph`: **km/h** (multiply `m/s` by `3.6`).
- `WinddirDegree`: `[0, 359]` (direction wind blows *from*: `0`=N, `90`=E, `180`=S, `270`=W).
- `ChanceOfRainPercent`, `Humidity`: `[0, 100]`.
- Optional numeric fields on `iface.Cond` are pointers (`*float32`, `*int`). Frontends **must** nil-check before dereferencing; backends should leave unknown values `nil` rather than fabricating zeros.
- `Day.Slots` should be ordered chronologically by `Time`. Table frontends (`aat`, `emoji`, `md`) select the slot closest to `08:00`, `12:00`, `19:00`, and `23:00`.
- When `numdays <= 0`, every backend returns current conditions with an empty `Forecast` slice and no error.

### `WeatherCode` Exhaustiveness

Every `iface.WeatherCode` constant in `iface.AllWeatherCodes()` (`iface/iface.go`) **must** have an entry in `aatIcons` and `emojiIcons` (`frontends/icons.go`). An unmapped `WeatherCode` returns an error from `Frontend.Render(w io.Writer, weather Data, units Units) error` (verified by `TestAllWeatherCodesSupported`).

### Flags, Config, & Man Page

- Config file resolution order (`resolveConfigPath` in `app.go`): `$WEGORC` → `os.UserConfigDir()/wego/wegorc` (if exists) → `$HOME/.wegorc` (legacy, if exists) → create `os.UserConfigDir()/wego/wegorc`.
- `parseConfigAndFlags` (in `config.go`) automatically persists and reads **every** registered Go `flag` as a key in `wegorc`, and `--man` walks `fs.VisitAll`.
- Because `Setup()` runs for *all* backends and frontends on every invocation, always prefix plugin-specific flags (e.g., `<plugin>-api-key`, `<plugin>-api-key-file`, `<plugin>-debug`, `<plugin>-...`) to avoid flag collisions.
- API-key backends should also register a `<plugin>-api-key-file` flag and resolve keys with `ResolveAPIKey` from `backends/apikey.go`.
- Redact API keys in debug logging and errors using `RedactAPIKey` from `backends/apikey.go`, and use the shared `httpClient` from `backends/httpclient.go` for outbound HTTP requests.
- Color frontends should respect `isMonochrome()` (via `newErrWriter(w, isMonochrome())`) and `darkBackground()` from `frontends/colors.go`, and compute display widths with `mattn/go-runewidth` (stripping ANSI escapes where needed).

## Build, Lint, & Test

CI workflows (`.github/workflows/go-build-test.yml`, `.github/workflows/golangci-lint.yml`) run:

```sh
go build -v ./...
go test -v -race -cover ./...
golangci-lint run   # CI uses golangci-lint v2.14 with only-new-issues: true
```

- **Current test coverage**: Offline unit tests live in `main_test.go`, `config_test.go`, `aliases_test.go`, `iface/iface_test.go`, `frontends/*_test.go`, and `backends/*_test.go`. When adding or modifying logic, add focused unit tests that run completely offline (use `net/http/httptest` or JSON fixtures — never live weather API calls).
- **Offline smoke testing**: Combine `--backend json` with a local `iface.Data` JSON fixture and `--cache-ttl 0` to verify frontends, unit systems, and `--monochrome` / `NO_COLOR` without API keys or network access. Also verify `wego --man` when changing flags.
- **PRs**: Follow `.github/pull_request_template.md` (Motivation and Context, Description, Steps for Testing, Screenshots for UI/frontend changes).
