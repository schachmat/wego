# How to Write a New Backend or Frontend

## Introduction

wego supports a flexible plugin system. There are two types of plugins: Backends and Frontends. Each has to implement a specific interface to be usable by wego. This is a short tutorial on how to create a new frontend which just writes JSON formatted data to stdout. Writing backends is quite similar, you just have to fill the `iface.Data` struct instead of rendering it.

## Naming

First you have to choose two names for the frontend. One long version, which is used as the name of the frontend itself and one short name, which is used as a unique prefix among all the frontends to ensure the namespaces don't overlap.

The long name must be used as an index to the `iface.AllFrontends` map and also as the filename with the usual `.go` extension.

The short name must be used for any declarations (structs, variables, consts, functions) which are visible in the whole package. Object methods, local variables and struct members are exceptions, because they are only visible with a given context other than the package.

Both names must only consist of lower case letters and the long name may use dashes `-` to separate words. The long name may also contain dots `.` as domain separators for backends. In our case we will choose `json` for the long name and `jsn` for the short prefix.

## Basic file structure

Now we create a file under the `frontends/` folder named after the long name: `frontends/json.go` with the following basic structure:

```go
package frontends

import (
	"github.com/schachmat/wego/iface"
)

type jsnConfig struct {
}

func (c *jsnConfig) Setup() {
}

func (c *jsnConfig) Render(w io.Writer, r iface.Data, unitSystem iface.UnitSystem) error {
	return nil
}

func init() {
	iface.AllFrontends["json"] = &jsnConfig{}
}
```

In the `github.com/schachmat/wego/iface` package you can find the current plugin interfaces:

```go
type Backend interface {
	Setup()
	Fetch(location string, numdays int) (Data, error)
}

type Frontend interface {
	Setup()
	Render(w io.Writer, weather Data, unitSystem UnitSystem) error
}
```

A frontend has to implement `Setup()` and `Render(w io.Writer, weather Data, unitSystem UnitSystem) error`, and register itself in `init()` via `iface.AllFrontends["<name>"]` to be usable.

## Setup()

In this function we have to setup all our flags and they must begin with the short prefix and a `-`, so in our case `jsn-`. For the example frontend we only need one flag to decide if we want to indent the json output or not. We add a variable to the config struct and bind the flag to it in the `Setup()` function:

```go
type jsnConfig struct {
	noIndent bool
}

func (c *jsnConfig) Setup() {
	flag.BoolVar(&c.noIndent, "jsn-no-indent", false, "json frontend: do not indent the output")
}
```

You can also add other initialization here, but you will probably only need to setup flags here.

## Render()

In this function it is our job to render the data we get in `r`. We ignore the `unitSystem` parameter for this interface, but it should be used to convert the values to the user desired scales with functions like `unitSystem.Temp(temperatureC)` defined in `iface/iface.go`.

We fill the function with our json marshalling:

```go
func (c *jsnConfig) Render(w io.Writer, r iface.Data, unitSystem iface.UnitSystem) error {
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

type jsnConfig struct {
	noIndent bool
}

func (c *jsnConfig) Setup() {
	flag.BoolVar(&c.noIndent, "jsn-no-indent", false, "json frontend: do not indent the output")
}

func (c *jsnConfig) Render(w io.Writer, r iface.Data, unitSystem iface.UnitSystem) error {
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
	iface.AllFrontends["json"] = &jsnConfig{}
}
```

## Writing a Backend

Backends live under `backends/` and register themselves in `init()` via `iface.AllBackends["<name>"]`. They follow the same flag-prefixing convention as frontends:

```go
package backends

import (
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

func (c *exampleConfig) Fetch(location string, numdays int) (iface.Data, error) {
	key, err := ResolveAPIKey(c.apiKey, c.apiKeyFile)
	if err != nil {
		return iface.Data{}, err
	}
	if key == "" {
		return iface.Data{}, fmt.Errorf("example: missing api key")
	}

	coords, displayName, err := ResolveLatLon(location)
	if err != nil {
		return iface.Data{}, fmt.Errorf("example: %w", err)
	}

	reqURL := fmt.Sprintf("https://api.example.com/weather?loc=%s&key=%s", coords, key)
	res, err := httpClient.Get(reqURL)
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
- **Canonical units & optional pointers**: normalize `TempC`/`FeelsLikeC` to `°C`, `PrecipM` to `m/h`, `VisibleDistM` to `m`, and `WindspeedKmph`/`WindGustKmph` to `km/h`. Leave unknown `*float32`/`*int` fields `nil` instead of fabricating zeros.

## Next steps

See [`README.md`](../README.md) for current contributor checklists—including canonical `iface.Cond` units, `ResolveAPIKey` for API-key files, `WeatherCode` exhaustiveness for frontends, and offline testing—and [`CONTRIBUTING.md`](../CONTRIBUTING.md) before opening a pull request.
