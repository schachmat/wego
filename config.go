package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"unicode/utf8"
)

const configUpdateWarning = `!!!!!!!!!!
! WARNING: wego was probably updated,
! Check and update %s as necessary
! and remove the last "deprecated" paragraph to disable this message!
!!!!!!!!!!
`

const configHeader = `# wego configuration
#
# Empty lines or lines starting with # will be ignored.
# All other lines must look like "KEY=VALUE" (without the quotes).
# The VALUE must not be enclosed in quotes as well!
`

const configFilePermissions = 0600

var renamedConfigKeys30 = map[string]string{
	"weather-api-key":      "weatherapi-api-key",
	"weather-api-key-file": "weatherapi-api-key-file",
	"weather-api-lang":     "weatherapi-lang",
	"weather-api-debug":    "weatherapi-debug",
	"jsn-no-indent":        "json-no-indent",
}

// parseFlagsWithConfig loads persisted defaults from configPath, rewrites the
// config file only when it differs from the canonical format, and then parses
// os.Args[1:] into flag.CommandLine.
func parseFlagsWithConfig(configPath string) error {
	return parseConfigAndFlags(flag.CommandLine, configPath, os.Args[1:], os.Stderr)
}

func parseConfigAndFlags(fs *flag.FlagSet, configPath string, args []string, stderr io.Writer) error {
	if fs.Parsed() {
		return fmt.Errorf("flags have been parsed already")
	}

	cf, err := os.OpenFile(configPath, os.O_RDWR|os.O_CREATE, configFilePermissions)
	if err != nil {
		return fmt.Errorf("unable to open wego config file %s for reading and writing: %w", configPath, err)
	}
	closed := false
	defer func() {
		if !closed {
			_ = cf.Close()
		}
	}()

	var oldConf bytes.Buffer
	obsoleteKeys, err := parseConfig(fs, io.TeeReader(cf, &oldConf))
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", configPath, err)
	}
	if len(obsoleteKeys) > 0 && stderr != nil {
		_, _ = fmt.Fprintf(stderr, configUpdateWarning, configPath)
		keys := make([]string, 0, len(obsoleteKeys))
		for key := range obsoleteKeys {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if newKey, ok := renamedConfigKeys30[key]; ok {
				_, _ = fmt.Fprintf(stderr, "! Note: %q was renamed to %q in wego 3.0\n", key, newKey)
			}
		}
	}

	var newConf bytes.Buffer
	_, _ = newConf.WriteString(configHeader)
	writeConfig(fs, &newConf, obsoleteKeys)

	// Only rewrite in place when contents changed so symlinked dotfiles keep
	// their symlinks intact and unchanged configs are not touched unnecessarily.
	if !bytes.Equal(oldConf.Bytes(), newConf.Bytes()) {
		if ofs, err := cf.Seek(0, io.SeekStart); err != nil || ofs != 0 {
			return fmt.Errorf("failed to seek to beginning of %s: %w", configPath, err)
		}
		if err := cf.Truncate(0); err != nil {
			return fmt.Errorf("failed to truncate %s: %w", configPath, err)
		}
		if _, err := newConf.WriteTo(cf); err != nil {
			return fmt.Errorf("failed to write %s: %w", configPath, err)
		}
	}

	closed = true
	if err := cf.Close(); err != nil {
		return fmt.Errorf("failed to close %s: %w", configPath, err)
	}

	// Parse CLI flags after loading the config file. Because parseConfig sets
	// values via f.Value.Set (not fs.Set), fs.Visit only observes flags passed on
	// the command line.
	return fs.Parse(args)
}

func parseConfig(fs *flag.FlagSet, r io.Reader) (map[string]string, error) {
	obsKeys := make(map[string]string)
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		i := strings.IndexAny(line, "=:")
		if i == -1 {
			continue
		}
		key := strings.TrimSpace(line[:i])
		val := strings.TrimSpace(line[i+1:])
		if key == "" {
			continue
		}

		f := fs.Lookup(key)
		if f == nil {
			obsKeys[key] = val
			continue
		}
		prev := f.Value.String()
		if err := f.Value.Set(val); err != nil {
			_ = f.Value.Set(prev)
			obsKeys[key] = val
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return obsKeys, nil
}

func formatUsageComment(f *flag.Flag) string {
	_, usage := flag.UnquoteUsage(f)
	lines := strings.Split(usage, "\n")
	for i := 1; i < len(lines); i++ {
		lines[i] = strings.TrimPrefix(lines[i], "    \t")
	}
	return strings.Join(lines, "\n# ")
}

func writeConfig(fs *flag.FlagSet, w io.Writer, obsoleteKeys map[string]string) {
	// Deduplicate flags pointing to the same underlying flag.Value, keeping the
	// longest name so shorthand aliases are omitted from the config file.
	deduped := make(map[flag.Value]*flag.Flag)
	fs.VisitAll(func(f *flag.Flag) {
		if cur, ok := deduped[f.Value]; !ok || utf8.RuneCountInString(f.Name) > utf8.RuneCountInString(cur.Name) {
			deduped[f.Value] = f
		}
	})
	fs.VisitAll(func(f *flag.Flag) {
		if cur, ok := deduped[f.Value]; ok && cur.Name == f.Name {
			_, _ = fmt.Fprintf(w, "\n# %s (default %v)\n", formatUsageComment(f), f.DefValue)
			_, _ = fmt.Fprintf(w, "%s=%v\n", f.Name, f.Value.String())
		}
	})

	if len(obsoleteKeys) > 0 {
		keys := make([]string, 0, len(obsoleteKeys))
		for key := range obsoleteKeys {
			keys = append(keys, key)
		}
		sort.Strings(keys)

		_, _ = fmt.Fprintln(w, "\n\n# The following options are probably deprecated and not used currently!")
		for _, key := range keys {
			if newKey, ok := renamedConfigKeys30[key]; ok {
				_, _ = fmt.Fprintf(w, "# renamed to %s in wego 3.0\n", newKey)
			}
			_, _ = fmt.Fprintf(w, "%s=%s\n", key, obsoleteKeys[key])
		}
	}
}
