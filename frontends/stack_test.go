package frontends

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	runewidth "github.com/mattn/go-runewidth"
	"github.com/schachmat/wego/iface"
)

var testANSI = regexp.MustCompile("\033.*?m")

func stripANSI(s string) string {
	return testANSI.ReplaceAllLiteralString(s, "")
}

func withTerminalWidth(t *testing.T, width int, ok bool) {
	t.Helper()
	orig := getTerminalWidth
	getTerminalWidth = func() (int, bool) {
		return width, ok
	}
	t.Cleanup(func() {
		getTerminalWidth = orig
	})
}

func sampleStackDay() iface.Day {
	day := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	temp := func(v float32) *float32 { return &v }
	pct := func(v int) *int { return &v }
	return iface.Day{
		Date: day,
		Slots: []iface.Cond{
			{
				Time:                day.Add(8 * time.Hour),
				Code:                iface.CodePartlyCloudy,
				Desc:                "Partly cloudy with sunny spells",
				TempC:               temp(16),
				FeelsLikeC:          temp(15),
				WindspeedKmph:       temp(10),
				WindGustKmph:        temp(18),
				WinddirDegree:       pct(180),
				VisibleDistM:        temp(10000),
				PrecipM:             temp(0.001),
				ChanceOfRainPercent: pct(20),
			},
			{
				Time:          day.Add(12 * time.Hour),
				Code:          iface.CodeSunny,
				Desc:          "Sunny",
				TempC:         temp(22),
				WindspeedKmph: temp(8),
				WinddirDegree: pct(90),
				VisibleDistM:  temp(15000),
			},
			{
				Time:          day.Add(19 * time.Hour),
				Code:          iface.CodeLightRain,
				Desc:          "Light rain",
				TempC:         temp(18),
				WindspeedKmph: temp(14),
				WinddirDegree: pct(270),
				PrecipM:       temp(0.002),
			},
			{
				Time:          day.Add(23 * time.Hour),
				Code:          iface.CodeCloudy,
				Desc:          "Cloudy",
				TempC:         temp(13),
				WindspeedKmph: temp(6),
				WinddirDegree: pct(0),
			},
		},
	}
}

func assertInOrder(t *testing.T, text string, tokens []string) {
	t.Helper()
	pos := 0
	for _, tok := range tokens {
		idx := strings.Index(text[pos:], tok)
		if idx < 0 {
			t.Errorf("expected token %q after offset %d in:\n%s", tok, pos, text)
			return
		}
		pos += idx + len(tok)
	}
}

func TestColsPerRow(t *testing.T) {
	tests := []struct {
		name      string
		cellWidth int
		termWidth int
		want      int
	}{
		{"aat unknown zero", 30, 0, 4},
		{"aat unknown negative", 30, -1, 4},
		{"aat exact 4 cols", 30, 125, 4},
		{"aat just under 4 cols", 30, 124, 2},
		{"aat exact 2 cols", 30, 63, 2},
		{"aat just under 2 cols", 30, 62, 1},
		{"aat tiny", 30, 1, 1},

		{"compact unknown zero", 17, 0, 4},
		{"compact exact 4 cols", 17, 73, 4},
		{"compact just under 4 cols", 17, 72, 2},
		{"compact exact 2 cols", 17, 37, 2},
		{"compact just under 2 cols", 17, 36, 1},
		{"compact tiny", 17, 1, 1},

		{"emoji unknown zero", 15, 0, 4},
		{"emoji exact 4 cols", 15, 65, 4},
		{"emoji just under 4 cols", 15, 64, 2},
		{"emoji exact 2 cols", 15, 33, 2},
		{"emoji just under 2 cols", 15, 32, 1},
		{"emoji tiny", 15, 1, 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := colsPerRow(tc.cellWidth, tc.termWidth); got != tc.want {
				t.Errorf("colsPerRow(%d, %d) = %d, want %d", tc.cellWidth, tc.termWidth, got, tc.want)
			}
		})
	}
}

func TestDetectTerminalWidthColumnsEnv(t *testing.T) {
	origStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() failed: %v", err)
	}
	os.Stdout = w
	t.Cleanup(func() {
		os.Stdout = origStdout
		_ = w.Close()
		_ = r.Close()
	})

	origCols, hadCols := os.LookupEnv("COLUMNS")
	t.Cleanup(func() {
		if hadCols {
			_ = os.Setenv("COLUMNS", origCols)
		} else {
			_ = os.Unsetenv("COLUMNS")
		}
	})

	t.Run("valid COLUMNS", func(t *testing.T) {
		t.Setenv("COLUMNS", "90")
		got, ok := detectTerminalWidth()
		if !ok || got != 90 {
			t.Errorf("detectTerminalWidth() = (%d, %v), want (90, true)", got, ok)
		}
	})

	for _, bad := range []string{"", "0", "-10", "abc"} {
		t.Run("invalid_"+bad, func(t *testing.T) {
			if bad == "" {
				_ = os.Unsetenv("COLUMNS")
			} else {
				t.Setenv("COLUMNS", bad)
			}
			got, ok := detectTerminalWidth()
			if ok || got != 0 {
				t.Errorf("COLUMNS=%q: detectTerminalWidth() = (%d, %v), want (0, false)", bad, got, ok)
			}
		})
	}
}

func TestAatPrintDayStacking(t *testing.T) {
	day := sampleStackDay()
	c := &aatConfig{unit: iface.UnitsMetric}

	tests := []struct {
		name      string
		termWidth int
		ok        bool
		wantWidth int
		wantLines int
	}{
		{"unknown width uses 4 cols", 0, false, 125, 10},
		{"width 125 uses 4 cols", 125, true, 125, 10},
		{"width 90 uses 2 cols", 90, true, 63, 18},
		{"width 63 uses 2 cols", 63, true, 63, 18},
		{"width 62 uses 1 col", 62, true, 32, 35},
		{"width 32 uses 1 col", 32, true, 32, 35},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			withTerminalWidth(t, tc.termWidth, tc.ok)
			lines, err := c.printDay(day)
			if err != nil {
				t.Fatalf("printDay failed: %v", err)
			}
			if len(lines) != tc.wantLines {
				t.Errorf("got %d lines, want %d:\n%s", len(lines), tc.wantLines, strings.Join(lines, "\n"))
			}
			for i, line := range lines {
				visible := stripANSI(line)
				if w := runewidth.StringWidth(visible); w != tc.wantWidth {
					t.Errorf("line %d width = %d, want %d: %q", i, w, tc.wantWidth, visible)
				}
			}
			if tc.wantLines == 10 || tc.wantLines == 18 {
				top := lines[0]
				dateLine := lines[1]
				topIdx := strings.Index(top, "┌")
				dateIdx := strings.Index(dateLine, "┤")
				if topIdx < 0 || dateIdx < 0 {
					t.Fatalf("missing expected date box characters in %q / %q", top, dateLine)
				}
				topCol := runewidth.StringWidth(top[:topIdx])
				dateCol := runewidth.StringWidth(dateLine[:dateIdx])
				if topCol != dateCol {
					t.Errorf("date box top ┌ column %d != ┤ column %d", topCol, dateCol)
				}
			}
			joined := stripANSI(strings.Join(lines, "\n"))
			assertInOrder(t, joined, []string{"Mon 15. Jun", "Morning", "Noon", "Evening", "Night"})
		})
	}
}

func TestAatCompactPrintDayStacking(t *testing.T) {
	day := sampleStackDay()
	c := &aatConfig{compact: true, unit: iface.UnitsMetric}

	tests := []struct {
		name      string
		termWidth int
		ok        bool
		wantWidth int
		wantLines int
	}{
		{"unknown width uses 4 cols", 0, false, 73, 8},
		{"width 73 uses 4 cols", 73, true, 73, 8},
		{"width 72 uses 2 cols", 72, true, 37, 14},
		{"width 37 uses 2 cols", 37, true, 37, 14},
		{"width 36 uses 1 col", 36, true, 19, 26},
		{"width 20 uses 1 col", 20, true, 19, 26},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			withTerminalWidth(t, tc.termWidth, tc.ok)
			lines, err := c.printDay(day)
			if err != nil {
				t.Fatalf("printDay failed: %v", err)
			}
			if len(lines) != tc.wantLines {
				t.Errorf("got %d lines, want %d:\n%s", len(lines), tc.wantLines, strings.Join(lines, "\n"))
			}
			if lines[0] != "Mon 15. Jun" {
				t.Errorf("line 0 = %q, want %q", lines[0], "Mon 15. Jun")
			}
			for i, line := range lines[1:] {
				visible := stripANSI(line)
				if w := runewidth.StringWidth(visible); w != tc.wantWidth {
					t.Errorf("line %d width = %d, want %d: %q", i+1, w, tc.wantWidth, visible)
				}
			}
			joined := stripANSI(strings.Join(lines, "\n"))
			assertInOrder(t, joined, []string{"Mon 15. Jun", "Morning", "Noon", "Evening", "Night"})
		})
	}
}

func TestEmojiPrintDayStacking(t *testing.T) {
	day := sampleStackDay()
	c := &emojiConfig{unit: iface.UnitsMetric}

	tests := []struct {
		name      string
		termWidth int
		ok        bool
		wantWidth int
		wantLines int
	}{
		{"unknown width uses 4 cols", 0, false, 65, 8},
		{"width 65 uses 4 cols", 65, true, 65, 8},
		{"width 64 uses 2 cols", 64, true, 33, 13},
		{"width 33 uses 2 cols", 33, true, 33, 13},
		{"width 32 uses 1 col", 32, true, 17, 24},
		{"width 20 uses 1 col", 20, true, 17, 24},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			withTerminalWidth(t, tc.termWidth, tc.ok)
			lines, err := c.printDay(day)
			if err != nil {
				t.Fatalf("printDay failed: %v", err)
			}
			if len(lines) != tc.wantLines {
				t.Errorf("got %d lines, want %d:\n%s", len(lines), tc.wantLines, strings.Join(lines, "\n"))
			}
			for i, line := range lines {
				visible := stripANSI(line)
				w := runewidth.StringWidth(visible)
				if w > tc.wantWidth {
					t.Errorf("line %d width = %d exceeds max %d: %q", i, w, tc.wantWidth, visible)
				}
				isBorder := strings.HasPrefix(visible, "┌") ||
					strings.HasPrefix(visible, "├") ||
					strings.HasPrefix(visible, "└") ||
					strings.Contains(visible, "Morning") ||
					strings.Contains(visible, "Noon") ||
					strings.Contains(visible, "Evening") ||
					strings.Contains(visible, "Night")
				if isBorder && w != tc.wantWidth {
					t.Errorf("border/header line %d width = %d, want %d: %q", i, w, tc.wantWidth, visible)
				}
			}
			joined := stripANSI(strings.Join(lines, "\n"))
			assertInOrder(t, joined, []string{"Mon", "Morning", "Noon", "Evening", "Night"})
		})
	}
}
