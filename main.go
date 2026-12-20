package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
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

type cacheEntry struct {
	Expires time.Time  `json:"expires"`
	Data    iface.Data `json:"data"`
}

// resolveConfigPath determines the config file path following this priority:
//  1. $WEGORC environment variable (highest precedence)
//  2. os.UserConfigDir()/wego/wegorc (if it exists)
//  3. $HOME/.wegorc (backward compatibility, if it exists)
//  4. os.UserConfigDir()/wego/wegorc (new default, directory is created)
func resolveConfigPath() (string, error) {
	// 1. $WEGORC env variable takes highest precedence
	if p := os.Getenv("WEGORC"); p != "" {
		return p, nil
	}

	// Get UserConfigDir for steps 2 and 4
	userConfigDir, userConfigDirErr := os.UserConfigDir()

	// 2. Try os.UserConfigDir()/wego/wegorc if it exists
	if userConfigDirErr == nil {
		xdgPath := filepath.Join(userConfigDir, "wego", "wegorc")
		if _, err := os.Stat(xdgPath); err == nil {
			return xdgPath, nil
		}
	}

	// 3. Try $HOME/.wegorc for backward compatibility
	if home, err := os.UserHomeDir(); err == nil {
		legacyPath := filepath.Join(home, ".wegorc")
		if _, err := os.Stat(legacyPath); err == nil {
			return legacyPath, nil
		}
	}

	// 4. Neither found - use os.UserConfigDir()/wego/wegorc as the new default
	if userConfigDirErr != nil {
		// Fall back to $HOME/.wegorc if UserConfigDir is unavailable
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

func cacheFilePath(backend, location string, numdays int) string {
	key := fmt.Sprintf("%s|%s|%d", backend, location, numdays)
	hash := sha256.Sum256([]byte(key))
	return filepath.Join(os.TempDir(), fmt.Sprintf("wego-cache-%x.json", hash))
}

func loadCache(path string) (iface.Data, bool) {
	f, err := os.Open(path)
	if err != nil {
		return iface.Data{}, false
	}
	defer func() { _ = f.Close() }()

	var entry cacheEntry
	if err := json.NewDecoder(f).Decode(&entry); err != nil {
		return iface.Data{}, false
	}
	if time.Now().After(entry.Expires) {
		return iface.Data{}, false
	}
	return entry.Data, true
}

func saveCache(path string, data iface.Data, ttl time.Duration) {
	entry := cacheEntry{
		Expires: time.Now().Add(ttl),
		Data:    data,
	}
	f, err := os.Create(path)
	if err != nil {
		log.Printf("Warning: could not write cache file %s: %v", path, err)
		return
	}
	encErr := json.NewEncoder(f).Encode(entry)
	closeErr := f.Close()
	if encErr != nil || closeErr != nil {
		if encErr != nil {
			log.Printf("Warning: could not encode cache data to %s: %v", path, encErr)
		} else {
			log.Printf("Warning: could not close cache file %s: %v", path, closeErr)
		}
		if removeErr := os.Remove(path); removeErr != nil {
			log.Printf("Warning: could not remove corrupt cache file %s: %v", path, removeErr)
		}
	}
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

func pluginLists() {
	writePluginLists(os.Stderr)
}

func buildManPage() string {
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
	flag.VisitAll(mflag.FlagVisitor(manPage))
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

func parseUnitSystem(name string) iface.UnitSystem {
	switch name {
	case "imperial":
		return iface.UnitsImperial
	case "si":
		return iface.UnitsSi
	case "metric-ms":
		return iface.UnitsMetricMs
	case "metric-bft":
		return iface.UnitsMetricBft
	case "imperial-bft":
		return iface.UnitsImperialBft
	default:
		return iface.UnitsMetric
	}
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

func main() {
	// initialize backends and frontends (flags and default config)
	frontends.Setup()
	for _, be := range iface.AllBackends {
		be.Setup()
	}
	for _, fe := range iface.AllFrontends {
		fe.Setup()
	}

	// initialize global flags and default config
	location := flag.String("location", "40.748,-73.985", "`LOCATION` to be queried")
	flag.StringVar(location, "l", "40.748,-73.985", "`LOCATION` to be queried (shorthand)")
	alias := flag.String("alias", "", "`ALIAS` for location to be queried")
	flag.StringVar(alias, "a", "", "`ALIAS` for location to be queried (shorthand)")
	locationAliases := flag.String("location-aliases", "", "comma or semicolon-separated list of `ALIAS=LOCATION` pairs")
	flag.StringVar(locationAliases, "aliases", "", "comma or semicolon-separated list of `ALIAS=LOCATION` pairs (shorthand)")
	numdays := flag.Int("days", 3, "`NUMBER` of days of weather forecast to be displayed")
	flag.IntVar(numdays, "d", 3, "`NUMBER` of days of weather forecast to be displayed (shorthand)")
	unitSystem := flag.String("units", "metric", "`UNITSYSTEM` to use for output.\n    \tChoices are: metric, imperial, si, metric-ms, metric-bft, imperial-bft")
	flag.StringVar(unitSystem, "u", "metric", "`UNITSYSTEM` to use for output. (shorthand)\n    \tChoices are: metric, imperial, si, metric-ms, metric-bft, imperial-bft")
	selectedBackend := flag.String("backend", "owm", "`BACKEND` to be used")
	flag.StringVar(selectedBackend, "b", "owm", "`BACKEND` to be used (shorthand)")
	selectedFrontend := flag.String("frontend", "aat", "`FRONTEND` to be used")
	flag.StringVar(selectedFrontend, "f", "aat", "`FRONTEND` to be used (shorthand)")
	flag.Bool("man", false, "Generate man page and print to stdout")
	cacheTTL := flag.Duration("cache-ttl", time.Hour, "`DURATION` to cache weather data on disk (0 to disable)")

	// print out a list of all backends and frontends in the usage
	tmpUsage := flag.Usage
	flag.Usage = func() {
		tmpUsage()
		pluginLists()
	}

	// generate and print man page if requested, before config parsing so that
	// a missing or malformed config file does not prevent the man page from showing
	for _, arg := range os.Args[1:] {
		if arg == "-man" || arg == "--man" {
			fmt.Println(buildManPage())
			os.Exit(0)
		}
	}

	// read/write config and parse flags
	configPath, err := resolveConfigPath()
	if err != nil {
		log.Fatalf("Error determining config file path: %v", err)
	}
	if err := parseFlagsWithConfig(configPath); err != nil {
		log.Fatalf("Error parsing config: %v", err)
	}

	// Track flags explicitly passed on the CLI so a persisted alias= in wegorc
	// does not override an explicit -l/--location or positional location argument.
	var aliasFlagSet, locationFlagSet bool
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "a", "alias":
			aliasFlagSet = true
		case "l", "location":
			locationFlagSet = true
		}
	})

	// non-flag shortcut arguments overwrite possible flag arguments
	positionalLocation := applyPositionalArgs(flag.Args(), location, numdays)
	if (positionalLocation || locationFlagSet) && !aliasFlagSet {
		*alias = ""
	}

	// resolve location aliases (from alias file and config/flags)
	aliases := loadAliasesFile(resolveAliasesPath(configPath))
	for k, v := range parseAliases(*locationAliases) {
		aliases[k] = v
	}
	*location, err = resolveLocation(*location, *alias, aliases)
	if err != nil {
		log.Fatalf("Error: %v", err)
	}

	// get selected backend and fetch the weather data from it
	be, ok := iface.AllBackends[*selectedBackend]
	if !ok {
		log.Fatal(unknownBackendMessage(*selectedBackend))
	}

	var r iface.Data
	cachePath := cacheFilePath(*selectedBackend, *location, *numdays)
	if *cacheTTL > 0 {
		if cached, hit := loadCache(cachePath); hit {
			r = cached
		} else {
			r, err = be.Fetch(*location, *numdays)
			if err != nil {
				log.Fatalf("Error fetching weather data: %v", err)
			}
			saveCache(cachePath, r, *cacheTTL)
		}
	} else {
		r, err = be.Fetch(*location, *numdays)
		if err != nil {
			log.Fatalf("Error fetching weather data: %v", err)
		}
	}

	// set unit system
	unit := parseUnitSystem(*unitSystem)

	// get selected frontend and render the weather data with it
	fe, ok := iface.AllFrontends[*selectedFrontend]
	if !ok {
		log.Fatal(unknownFrontendMessage(*selectedFrontend))
	}
	if err := fe.Render(os.Stdout, r, unit); err != nil {
		log.Fatalf("Error rendering weather data: %v", err)
	}
}
