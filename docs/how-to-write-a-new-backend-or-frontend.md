# How to Write a New Backend or Frontend

## Introduction

wego supports a flexible plugin system. There are two types of plugins: Backends and Frontends. Each has to implement a specific interface to be usable by wego. This is a short tutorial on how to create a new frontend which just writes JSON formatted data to stdout. Writing backends is quite similar, you just have to fill the `iface.Data` struct instead of rendering it.

## Naming

Choose a single short, dot-free, lowercase registry key for the plugin (digits and dashes are allowed if needed, though simple lowercase names are preferred). That same key is used for:

- the map key in `iface.AllFrontends` or `iface.AllBackends`,
- the source filename (`frontends/<key>.go` or `backends/<key>.go`),
- the flag prefix (`<key>-...`), and
- package-level declarations (`<key>Config`, `<key>Codes`, etc.) to avoid collisions across the package.

In this example we use `json`.

## Basic file structure

Now we create a file under the `frontends/` folder named after the long name: `frontends/json.go` with the following basic structure:

```go
package frontends

import (
	"github.com/schachmat/wego/iface"
)

type jsonConfig struct {
}

func (c *jsonConfig) Setup() {
}

func (c *jsonConfig) Render(w io.Writer, r iface.Data, units iface.Units) error {
	return nil
}

func init() {
	iface.AllFrontends["json"] = &jsonConfig{}
}
```

In the `github.com/schachmat/wego/iface` package you can find the current plugin interfaces:

```go
type Backend interface {
	Setup()
	Fetch(ctx context.Context, location string, numdays int) (Data, error)
}

type Frontend interface {
	Setup()
	Render(w io.Writer, weather Data, units Units) error
}
```

A frontend has to implement `Setup()` and `Render(w io.Writer, weather Data, units Units) error`, and register itself in `init()` via `iface.AllFrontends["<name>"]` to be usable.

## Setup()

In this function we have to setup all our flags and they must begin with the plugin key and a `-`, so in our case `json-`. For the example frontend we only need one flag to decide if we want to indent the json output or not. We add a variable to the config struct and bind the flag to it in the `Setup()` function:

```go
type jsonConfig struct {
	noIndent bool
}

func (c *jsonConfig) Setup() {
	flag.BoolVar(&c.noIndent, "json-no-indent", false, "json frontend: do not indent the output")
}
```

You can also add other initialization here, but you will probably only need to setup flags here.

## Render()

In this function it is our job to render the data we get in `r`. We ignore the `units` parameter for this interface, but it should be used to convert the values to the user desired scales with functions like `units.Temp(temperatureC)` defined in `iface/units.go`.

We fill the function with our json marshalling:

```go
func (c *jsonConfig) Render(w io.Writer, r iface.Data, units iface.Units) error {
	var b []byte
	var err error
	if c.noIndent {
		b, err = json.Marshal(r)
	} else {
		b, err = json.MarshalIndent(r, "", "\t")
	}
	if err != nil {
		return fmt.Errorf("json frontend: %w", err)
	}
	b = append(b, '\n')
	if _, err := w.Write(b); err != nil {
		return fmt.Errorf("json frontend: %w", err)
	}
	return nil
}
```

Do not call `log.Fatal` or `os.Exit` from plugins. Backends **must** return errors from `Fetch` (wrapped with `%w`), and frontends **must** write to `w` and return errors rather than writing directly to `os.Stdout` or terminating the process.

## The end result

Here is the complete `frontends/json.go` file:

```go
package frontends

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/schachmat/wego/iface"
)

type jsonConfig struct {
	noIndent bool
}

func (c *jsonConfig) Setup() {
	flag.BoolVar(&c.noIndent, "json-no-indent", false, "json frontend: do not indent the output")
}

func (c *jsonConfig) Render(w io.Writer, r iface.Data, units iface.Units) error {
	var b []byte
	var err error
	if c.noIndent {
		b, err = json.Marshal(r)
	} else {
		b, err = json.MarshalIndent(r, "", "\t")
	}
	if err != nil {
		return fmt.Errorf("json frontend: %w", err)
	}
	b = append(b, '\n')
	if _, err := w.Write(b); err != nil {
		return fmt.Errorf("json frontend: %w", err)
	}
	return nil
}

func init() {
	iface.AllFrontends["json"] = &jsonConfig{}
}
```

## Writing a Backend

Backends live under `backends/` and register themselves in `init()` via `iface.AllBackends["<name>"]`. They follow the same flag-prefixing convention as frontends:

```go
package backends

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"

	"github.com/schachmat/wego/iface"
)

type exampleConfig struct {
	apiKey     string
	apiKeyFile string
}

func (c *exampleConfig) Setup() {
	flag.StringVar(&c.apiKey, "example-api-key", "", "example backend: the api `KEY` to use")
	flag.StringVar(&c.apiKeyFile, "example-api-key-file", "", "example backend: the path to a `FILE` containing the api key")
}

func (c *exampleConfig) Fetch(ctx context.Context, location string, numdays int) (iface.Data, error) {
	key, err := ResolveAPIKey(c.apiKey, c.apiKeyFile)
	if err != nil {
		return iface.Data{}, err
	}
	if key == "" {
		return iface.Data{}, fmt.Errorf("example: missing api key")
	}

	coords, displayName, err := ResolveLatLon(ctx, location)
	if err != nil {
		return iface.Data{}, fmt.Errorf("example: %w", err)
	}

	reqURL := fmt.Sprintf("https://api.example.com/weather?loc=%s&key=%s", coords, key)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return iface.Data{}, fmt.Errorf("example: create request: %s", RedactAPIKey(err.Error(), key))
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return iface.Data{}, fmt.Errorf("example: request failed: %s", RedactAPIKey(err.Error(), key))
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return iface.Data{}, fmt.Errorf("example: http status %d: %s", res.StatusCode, RedactAPIKey(string(body), key))
	}

	// Decode JSON, normalize to canonical iface.Cond units, and leave unknown
	// optional pointer fields nil rather than fabricating zeros.
	return iface.Data{Location: displayName}, nil
}

func init() {
	iface.AllBackends["example"] = &exampleConfig{}
}
```

Key requirements for backends:
- **Return errors, never exit**: return wrapped errors (`%w`) from `Fetch` and never call `log.Fatal` or `os.Exit`.
- **Use shared helpers**: resolve API keys with `ResolveAPIKey` and redact them in logs and errors with `RedactAPIKey` (`backends/apikey.go`), make requests with `httpClient` (`backends/httpclient.go`), and use `ResolveLatLon` (`backends/location.go`) when the upstream API requires `lat,lon`.
- **Check HTTP status and close bodies**: verify non-2xx responses and always `defer func() { _ = res.Body.Close() }()`.
- **Language support (optional)**: backends that request localized weather descriptions from their upstream API should implement `iface.LangBackend` (`Lang() string`, `SetLang(lang string)`) and default their `<key>-lang` flag to `""` so empty values inherit from the global `--lang` flag (falling back to `"en"`).
- **Canonical units & optional pointers**: normalize `TempC`/`FeelsLikeC` to `°C`, `PrecipM` to `m/h`, `VisibleDistM` to `m`, and `WindspeedKmph`/`WindGustKmph` to `km/h`. Leave unknown `*float32`/`*int` fields `nil` instead of fabricating zeros.

## Next steps

See [`README.md`](../README.md) for current contributor checklists—including canonical `iface.Cond` units, `ResolveAPIKey` for API-key files, `WeatherCode` exhaustiveness for frontends, and offline testing—and [`CONTRIBUTING.md`](../CONTRIBUTING.md) before opening a pull request.
