package frontends

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	colorable "github.com/mattn/go-colorable"
)

var monochrome bool

// Setup registers global flags shared across frontends.
func Setup() {
	flag.BoolVar(&monochrome, "monochrome", false, "Monochrome output")
	flag.StringVar(&uiLang, "lang", "", "UI language (e.g. en, de, es, fr, it, pt, pt_br, nl, pl, sv, ru, zh, ja); defaults to backend *-lang or en")
	flag.BoolVar(&dualTemp, "dual-temp", false, "Display temperatures in both °C and °F")
}

// isMonochrome returns true if color output should be disabled, either because
// the --monochrome flag was set or because the NO_COLOR environment variable
// (https://no-color.org/) is present.
func isMonochrome() bool {
	_, noColorSet := os.LookupEnv("NO_COLOR")
	return monochrome || noColorSet
}

// darkBackground returns true if the terminal likely has a dark background.
// It checks the COLORFGBG environment variable which is set by some terminals
// (e.g. rxvt, xterm). The variable's format is "foreground;background" or
// "foreground;default;background" where the color numbers match the 16-color
// palette (0=black … 8=dark gray, 9-15=bright colors). Background colors 0-8
// indicate a dark background, 9-15 indicate a light background.
// Defaults to true (dark background) when the variable is absent or
// unrecognizable, since dark terminals are the most common use case.
func darkBackground() bool {
	colorfgbg := os.Getenv("COLORFGBG")
	if colorfgbg == "" {
		return true
	}
	parts := strings.Split(colorfgbg, ";")
	bg := parts[len(parts)-1]
	if bg == "default" {
		return true
	}
	bgNum, err := strconv.Atoi(bg)
	if err != nil {
		return true
	}
	// In the 16-color palette: 0-6 are dark colors (black through dark cyan),
	// 7 is white/light-gray (treated as light), 8 is dark gray (treated as dark),
	// and 9-15 are bright/light variants (treated as light).
	return bgNum < 7 || bgNum == 8
}

type captureWriter struct {
	w   io.Writer
	err error
}

func (cw *captureWriter) Write(p []byte) (int, error) {
	if cw.err != nil {
		return 0, cw.err
	}
	n, err := cw.w.Write(p)
	if err != nil {
		cw.err = err
	}
	return n, err
}

func renderWriter(w io.Writer, stripColor bool) io.Writer {
	if stripColor {
		return colorable.NewNonColorable(w)
	}
	if f, ok := w.(*os.File); ok {
		return colorable.NewColorable(f)
	}
	return w
}

type errWriter struct {
	w     io.Writer
	inner *captureWriter
	err   error
}

func newErrWriter(w io.Writer, stripColor bool) *errWriter {
	if stripColor {
		cw := &captureWriter{w: w}
		return &errWriter{w: colorable.NewNonColorable(cw), inner: cw}
	}
	return &errWriter{w: renderWriter(w, false)}
}

func (ew *errWriter) Err() error {
	if ew.err != nil {
		return ew.err
	}
	if ew.inner != nil {
		return ew.inner.err
	}
	return nil
}

func (ew *errWriter) printf(format string, args ...any) {
	if ew.Err() != nil {
		return
	}
	_, ew.err = fmt.Fprintf(ew.w, format, args...)
}

func (ew *errWriter) println(args ...any) {
	if ew.Err() != nil {
		return
	}
	_, ew.err = fmt.Fprintln(ew.w, args...)
}
