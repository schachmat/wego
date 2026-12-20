package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/muesli/mango"
	"github.com/muesli/mango/mflag"
	"github.com/muesli/roff"
	_ "github.com/schachmat/wego/backends"
	"github.com/schachmat/wego/frontends"
	"github.com/schachmat/wego/iface"
)

// resolveConfigPath determines the config file path following this priority:
//  1. $WEGORC environment variable (highest precedence)
//  2. os.UserConfigDir()/wego/wegorc (if it exists)
//  3. $HOME/.wegorc (backward compatibility, if it exists)
//  4. os.UserConfigDir()/wego/wegorc (new default, directory is created)
func resolveConfigPath() (string, error) {
	if p := os.Getenv("WEGORC"); p != "" {
		return p, nil
	}

	userConfigDir, userConfigDirErr := os.UserConfigDir()

	if userConfigDirErr == nil {
		xdgPath := filepath.Join(userConfigDir, "wego", "wegorc")
		if _, err := os.Stat(xdgPath); err == nil {
			return xdgPath, nil
		}
	}

	if home, err := os.UserHomeDir(); err == nil {
		legacyPath := filepath.Join(home, ".wegorc")
		if _, err := os.Stat(legacyPath); err == nil {
			return legacyPath, nil
		}
	}

	if userConfigDirErr != nil {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("could not determine config directory: %w", err)
		}
		return filepath.Join(home, ".wegorc"), nil
	}

	const configDirPermissions = 0755
	xdgPath := filepath.Join(userConfigDir, "wego", "wegorc")
	if err := os.MkdirAll(filepath.Dir(xdgPath), configDirPermissions); err != nil {
		return "", fmt.Errorf("could not create config directory %s: %w", filepath.Dir(xdgPath), err)
	}
	return xdgPath, nil
}

func writePluginLists(w io.Writer) {
	bEnds := make([]string, 0, len(iface.AllBackends))
	for name := range iface.AllBackends {
		bEnds = append(bEnds, name)
	}
	sort.Strings(bEnds)

	fEnds := make([]string, 0, len(iface.AllFrontends))
	for name := range iface.AllFrontends {
		fEnds = append(fEnds, name)
	}
	sort.Strings(fEnds)

	_, _ = fmt.Fprintln(w, "Available backends:", strings.Join(bEnds, ", "))
	_, _ = fmt.Fprintln(w, "Available frontends:", strings.Join(fEnds, ", "))
}

func buildManPage(fs *flag.FlagSet) string {
	manPage := mango.NewManPage(1, "wego", "display the weather in your terminal").
		WithLongDescription("wego is a weather client for the terminal that shows "+
			"the current and forecasted weather conditions using various backends.\n"+
			"Configuration is stored in a config file and can also be provided via command-line flags.\n"+
			"A backend API key is required for most backends.").
		WithSection("Configuration", "wego looks for its configuration file in the following order: "+
			"1. $WEGORC environment variable. "+
			"2. $XDG_CONFIG_HOME/wego/wegorc (or the OS equivalent via os.UserConfigDir). "+
			"3. $HOME/.wegorc (legacy location, for backward compatibility). "+
			"If no config file is found, a new one is created at $XDG_CONFIG_HOME/wego/wegorc. "+
			"The config file is created on the first run with default values and 0600 (owner read/write only) permissions. "+
			"Each flag listed below corresponds to a config file key. "+
			"Command-line flags take precedence over config file values.").
		WithSection("See Also", "User guide and documentation: https://schachmat.github.io/wego/\n"+
			"Source code and issue tracker: https://github.com/schachmat/wego").
		WithSection("Copyright", "(C) The wego contributors.\nReleased under ISC license.")
	fs.VisitAll(mflag.FlagVisitor(manPage))
	return manPage.Build(roff.NewDocument())
}

func applyPositionalArgs(args []string, location *string, numdays *int) bool {
	positionalLocation := false
	for _, arg := range args {
		if v, err := strconv.Atoi(arg); err == nil && len(arg) == 1 {
			*numdays = v
		} else {
			*location = arg
			positionalLocation = true
		}
	}
	return positionalLocation
}

var renamedBackends30 = map[string]string{
	"openweathermap":     "owm",
	"yr.no":              "yrno",
	"pirateweather.net":  "pirateweather",
	"caiyunapp.com":      "caiyun",
	"worldweatheronline": "wwo",
}

func unknownBackendMessage(name string) string {
	if renamed, ok := renamedBackends30[name]; ok {
		return fmt.Sprintf("Could not find selected backend %q (renamed to %q in wego 3.0)", name, renamed)
	}
	return fmt.Sprintf("Could not find selected backend %q", name)
}

var renamedFrontends30 = map[string]string{
	"ascii-art-table": "aat",
	"markdown":        "md",
}

func unknownFrontendMessage(name string) string {
	if renamed, ok := renamedFrontends30[name]; ok {
		return fmt.Sprintf("Could not find selected frontend %q (renamed to %q in wego 3.0)", name, renamed)
	}
	return fmt.Sprintf("Could not find selected frontend %q", name)
}

func resolveLanguage(globalLang, backendLang string, globalOnCLI, backendOnCLI bool) (uiLang, effBackendLang string) {
	globalLang = strings.TrimSpace(globalLang)
	backendLang = strings.TrimSpace(backendLang)

	switch {
	case globalLang != "":
		uiLang = globalLang
	case backendLang != "":
		uiLang = backendLang
	default:
		uiLang = "en"
	}

	switch {
	case backendOnCLI:
		effBackendLang = backendLang
	case globalOnCLI && globalLang != "":
		effBackendLang = globalLang
	case backendLang != "":
		effBackendLang = backendLang
	case globalLang != "":
		effBackendLang = globalLang
	default:
		effBackendLang = ""
	}
	return uiLang, effBackendLang
}

func run(args []string, stdout, stderr io.Writer) int {
	err := runApp(args, stdout, stderr)
	if err == nil || errors.Is(err, flag.ErrHelp) {
		return 0
	}
	_, _ = fmt.Fprintf(stderr, "%v\n", err)
	return 1
}

func runApp(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("wego", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Usage of wego:")
		fs.PrintDefaults()
		writePluginLists(stderr)
	}

	// Bind flag.CommandLine to fs only while plugin Setup() methods register
	// their flags on this invocation's isolated FlagSet.
	func() {
		origCL := flag.CommandLine
		flag.CommandLine = fs
		defer func() { flag.CommandLine = origCL }()
		frontends.Setup()
		for _, be := range iface.AllBackends {
			be.Setup()
		}
		for _, fe := range iface.AllFrontends {
			fe.Setup()
		}
	}()

	lang := fs.String("lang", "", "`LANGUAGE` for UI and backend weather descriptions (e.g. en, de, es, fr, it, pt, pt_br, nl, pl, sv, ru, zh, ja); per-backend *-lang overrides backend requests")

	location := fs.String("location", "40.748,-73.985", "`LOCATION` to be queried")
	fs.StringVar(location, "l", "40.748,-73.985", "`LOCATION` to be queried (shorthand)")
	alias := fs.String("alias", "", "`ALIAS` for location to be queried")
	fs.StringVar(alias, "a", "", "`ALIAS` for location to be queried (shorthand)")
	locationAliases := fs.String("location-aliases", "", "comma or semicolon-separated list of `ALIAS=LOCATION` pairs")
	fs.StringVar(locationAliases, "aliases", "", "comma or semicolon-separated list of `ALIAS=LOCATION` pairs (shorthand)")
	numdays := fs.Int("days", 3, "`NUMBER` of days of weather forecast to be displayed")
	fs.IntVar(numdays, "d", 3, "`NUMBER` of days of weather forecast to be displayed (shorthand)")
	unitSystem := fs.String("units", "metric", "`UNITSYSTEM` preset to use for output.\n    \tChoices are: metric, imperial, si, metric-ms, metric-bft, imperial-bft")
	fs.StringVar(unitSystem, "u", "metric", "`UNITSYSTEM` preset to use for output. (shorthand)\n    \tChoices are: metric, imperial, si, metric-ms, metric-bft, imperial-bft")
	tempUnit := fs.String("temp-unit", "", "Override temperature `UNIT` (c, f, k); empty uses --units preset")
	windUnit := fs.String("wind-unit", "", "Override wind speed `UNIT` (kmh, mph, ms, bft); empty uses --units preset")
	distUnit := fs.String("dist-unit", "", "Override distance and precipitation `UNIT` (metric, imperial); empty uses --units preset")
	selectedBackend := fs.String("backend", "owm", "`BACKEND` to be used")
	fs.StringVar(selectedBackend, "b", "owm", "`BACKEND` to be used (shorthand)")
	selectedFrontend := fs.String("frontend", "aat", "`FRONTEND` to be used")
	fs.StringVar(selectedFrontend, "f", "aat", "`FRONTEND` to be used (shorthand)")
	fs.Bool("man", false, "Generate man page and print to stdout")
	cacheTTL := fs.Duration("cache-ttl", time.Hour, "`DURATION` to cache weather data on disk (0 to disable)")

	// Generate man page before config parsing so a missing or malformed config
	// file does not prevent --man from working.
	for _, arg := range args {
		if arg == "-man" || arg == "--man" {
			_, err := fmt.Fprintln(stdout, buildManPage(fs))
			return err
		}
	}

	configPath, err := resolveConfigPath()
	if err != nil {
		return fmt.Errorf("error determining config file path: %w", err)
	}
	if err := parseConfigAndFlags(fs, configPath, args, stderr); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return fmt.Errorf("error parsing config: %w", err)
	}

	units, err := iface.ResolveUnits(*unitSystem, *tempUnit, *windUnit, *distUnit)
	if err != nil {
		return fmt.Errorf("error: %w", err)
	}

	// Track flags explicitly passed on the CLI so persisted wegorc defaults do
	// not override explicit CLI flags (e.g. alias vs -l, or --lang vs *-lang).
	visitedFlags := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		visitedFlags[f.Name] = true
	})

	positionalLocation := applyPositionalArgs(fs.Args(), location, numdays)
	if (positionalLocation || visitedFlags["l"] || visitedFlags["location"]) && !visitedFlags["a"] && !visitedFlags["alias"] {
		*alias = ""
	}

	aliases := loadAliasesFile(resolveAliasesPath(configPath))
	for k, v := range parseAliases(*locationAliases) {
		aliases[k] = v
	}
	*location, err = resolveLocation(*location, *alias, aliases)
	if err != nil {
		return fmt.Errorf("error: %w", err)
	}

	be, ok := iface.AllBackends[*selectedBackend]
	if !ok {
		return errors.New(unknownBackendMessage(*selectedBackend))
	}

	var backendLang string
	var backendLangFlagSet bool
	lb, isLangBackend := be.(iface.LangBackend)
	if isLangBackend {
		backendLang = lb.Lang()
		backendLangFlagSet = visitedFlags[*selectedBackend+"-lang"]
	}
	uiLang, effBackendLang := resolveLanguage(*lang, backendLang, visitedFlags["lang"], backendLangFlagSet)
	if isLangBackend {
		lb.SetLang(effBackendLang)
	}
	frontends.SetLang(uiLang)

	cacheLang := ""
	if isLangBackend {
		cacheLang = effBackendLang
		if cacheLang == "" {
			cacheLang = "en"
		}
	}

	const fetchTimeout = 30 * time.Second
	fetchWeather := func() (iface.Data, error) {
		ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
		defer cancel()
		return be.Fetch(ctx, *location, *numdays)
	}

	var r iface.Data
	cachePath := cacheFilePath(*selectedBackend, *location, *numdays, cacheLang)
	if *cacheTTL > 0 {
		if cached, hit := loadCache(cachePath); hit {
			r = cached
		} else {
			r, err = fetchWeather()
			if err != nil {
				return fmt.Errorf("error fetching weather data: %w", err)
			}
			if err := saveCache(cachePath, r, *cacheTTL); err != nil {
				_, _ = fmt.Fprintf(stderr, "Warning: %v\n", err)
			}
		}
	} else {
		r, err = fetchWeather()
		if err != nil {
			return fmt.Errorf("error fetching weather data: %w", err)
		}
	}

	fe, ok := iface.AllFrontends[*selectedFrontend]
	if !ok {
		return errors.New(unknownFrontendMessage(*selectedFrontend))
	}
	if err := fe.Render(stdout, r, units); err != nil {
		return fmt.Errorf("error rendering weather data: %w", err)
	}
	return nil
}
