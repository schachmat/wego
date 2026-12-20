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

var renamedBackends30 = map[string]string{
	"openweathermap":     "owm",
	"yr.no":              "yrno",
	"pirateweather.net":  "pirateweather",
	"caiyunapp.com":      "caiyun",
	"worldweatheronline": "wwo",
}

var renamedFrontends30 = map[string]string{
	"ascii-art-table": "aat",
	"markdown":        "md",
}

var renamedValueFlags30 = map[string]struct {
	label string
	names map[string]string
}{
	"backend":  {label: "backend", names: renamedBackends30},
	"b":        {label: "backend", names: renamedBackends30},
	"frontend": {label: "frontend", names: renamedFrontends30},
	"f":        {label: "frontend", names: renamedFrontends30},
}

func isBoolFlag(f *flag.Flag) bool {
	bf, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && bf.IsBoolFlag()
}

func migrateFlagArgs(fs *flag.FlagSet, args []string, stderr io.Writer) []string {
	out := make([]string, len(args))
	copy(out, args)
	for i := 0; i < len(out); i++ {
		arg := out[i]
		if arg == "--" || len(arg) < 2 || arg[0] != '-' {
			break
		}
		prefix := "-"
		rest := arg[1:]
		if strings.HasPrefix(rest, "-") {
			prefix = "--"
			rest = rest[1:]
		}
		if rest == "" || rest[0] == '-' || rest[0] == '=' {
			break
		}
		name, val, hasEq := strings.Cut(rest, "=")
		if newName, ok := renamedConfigKeys30[name]; ok && fs.Lookup(newName) != nil {
			if hasEq {
				out[i] = prefix + newName + "=" + val
			} else {
				out[i] = prefix + newName
			}
			if stderr != nil {
				_, _ = fmt.Fprintf(stderr, "Warning: flag %s%s was renamed to %s%s in wego 3.0; please update your invocation\n", prefix, name, prefix, newName)
			}
			name = newName
		}
		if !hasEq {
			if f := fs.Lookup(name); f != nil && !isBoolFlag(f) {
				i++
			}
		}
	}
	return out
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
	obsoleteKeys, migrations, err := parseConfig(fs, io.TeeReader(cf, &oldConf))
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", configPath, err)
	}
	if len(migrations) > 0 && stderr != nil {
		_, _ = fmt.Fprintf(stderr, "Note: migrated wego 3.0 config in %s:\n", configPath)
		for _, m := range migrations {
			_, _ = fmt.Fprintf(stderr, "  %s\n", m)
		}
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
	args = migrateFlagArgs(fs, args, stderr)
	return fs.Parse(args)
}

func parseConfig(fs *flag.FlagSet, r io.Reader) (map[string]string, []string, error) {
	obsKeys := make(map[string]string)
	directVals := make(map[string]string)
	pendingOld := make(map[string]string)
	var migrations []string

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
			if newKey, ok := renamedConfigKeys30[key]; ok && fs.Lookup(newKey) != nil {
				pendingOld[key] = val
				continue
			}
			obsKeys[key] = val
			continue
		}
		if vm, ok := renamedValueFlags30[key]; ok {
			if newVal, renamed := vm.names[val]; renamed {
				migrations = append(migrations, fmt.Sprintf("%s %q -> %q", vm.label, val, newVal))
				val = newVal
			}
		}
		prev := f.Value.String()
		if err := f.Value.Set(val); err != nil {
			_ = f.Value.Set(prev)
			obsKeys[key] = val
			continue
		}
		directVals[f.Name] = f.Value.String()
	}
	if err := scanner.Err(); err != nil {
		return nil, nil, err
	}

	if len(pendingOld) > 0 {
		oldKeys := make([]string, 0, len(pendingOld))
		for k := range pendingOld {
			oldKeys = append(oldKeys, k)
		}
		sort.Strings(oldKeys)
		for _, oldKey := range oldKeys {
			newKey := renamedConfigKeys30[oldKey]
			oldVal := pendingOld[oldKey]
			f := fs.Lookup(newKey)
			directVal, hadDirect := directVals[newKey]
			if hadDirect && directVal != f.DefValue {
				migrations = append(migrations, fmt.Sprintf("removed %q (already set via %q)", oldKey, newKey))
				continue
			}
			prev := f.Value.String()
			if err := f.Value.Set(oldVal); err != nil {
				_ = f.Value.Set(prev)
				obsKeys[oldKey] = oldVal
				continue
			}
			migrations = append(migrations, fmt.Sprintf("%q -> %q", oldKey, newKey))
		}
	}

	sort.Strings(migrations)
	return obsKeys, migrations, nil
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
