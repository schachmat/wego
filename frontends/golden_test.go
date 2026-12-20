package frontends

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/schachmat/wego/iface"
)

var updateGolden = flag.Bool("update", false, "update golden test files")

func TestGoldenFrontends(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "data.json"))
	if err != nil {
		t.Fatalf("read golden fixture: %v", err)
	}
	var data iface.Data
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("unmarshal golden fixture: %v", err)
	}

	origMono, origDual, origLang := monochrome, dualTemp, uiLang
	t.Cleanup(func() {
		monochrome = origMono
		dualTemp = origDual
		uiLang = origLang
	})
	dualTemp = false
	uiLang = ""
	t.Setenv("COLORFGBG", "15;0")
	unsetEnv(t, "NO_COLOR")
	withTerminalWidth(t, 140, true)

	units := []struct {
		name string
		unit iface.UnitSystem
	}{
		{"metric", iface.UnitsMetric},
		{"imperial", iface.UnitsImperial},
		{"si", iface.UnitsSi},
		{"metric-ms", iface.UnitsMetricMs},
		{"metric-bft", iface.UnitsMetricBft},
		{"imperial-bft", iface.UnitsImperialBft},
	}

	type goldenCase struct {
		name string
		fe   iface.Frontend
		unit iface.UnitSystem
		mono bool
	}

	var cases []goldenCase
	for _, u := range units {
		for _, mode := range []struct {
			name string
			mono bool
		}{{"color", false}, {"mono", true}} {
			cases = append(cases,
				goldenCase{"aat-" + u.name + "-" + mode.name, &aatConfig{coords: true}, u.unit, mode.mono},
				goldenCase{"emoji-" + u.name + "-" + mode.name, &emojiConfig{}, u.unit, mode.mono},
			)
		}
		cases = append(cases, goldenCase{"md-" + u.name, &mdConfig{coords: true}, u.unit, false})
	}
	cases = append(cases,
		goldenCase{"aat-compact-metric-color", &aatConfig{compact: true, coords: true}, iface.UnitsMetric, false},
		goldenCase{"aat-compact-metric-mono", &aatConfig{compact: true, coords: true}, iface.UnitsMetric, true},
		goldenCase{"json-indented", &jsnConfig{noIndent: false}, iface.UnitsMetric, false},
		goldenCase{"json-compact", &jsnConfig{noIndent: true}, iface.UnitsMetric, false},
	)

	goldenDir := filepath.Join("testdata", "golden")
	if *updateGolden {
		if err := os.MkdirAll(goldenDir, 0755); err != nil {
			t.Fatalf("mkdir golden dir: %v", err)
		}
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			monochrome = tc.mono
			got := captureStdout(t, func() { tc.fe.Render(data, tc.unit) })
			goldenPath := filepath.Join(goldenDir, tc.name+".txt")
			if *updateGolden {
				if err := os.WriteFile(goldenPath, []byte(got), 0644); err != nil {
					t.Fatalf("write golden %s: %v", goldenPath, err)
				}
				return
			}
			wantBytes, err := os.ReadFile(goldenPath)
			if err != nil {
				t.Fatalf("read golden %s: %v (run with -update to generate)", goldenPath, err)
			}
			if got != string(wantBytes) {
				t.Errorf("golden mismatch for %s:\n--- got ---\n%q\n--- want ---\n%q", tc.name, got, string(wantBytes))
			}
		})
	}
}
