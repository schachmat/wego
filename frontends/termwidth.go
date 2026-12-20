package frontends

import (
	"os"
	"strconv"
)

// getTerminalWidth returns the current terminal width in columns and whether
// it could be determined. It is a variable so tests can override it.
var getTerminalWidth = detectTerminalWidth

func detectTerminalWidth() (int, bool) {
	if w, ok := osTerminalWidth(os.Stdout.Fd()); ok && w > 0 {
		return w, true
	}
	if cols := os.Getenv("COLUMNS"); cols != "" {
		if w, err := strconv.Atoi(cols); err == nil && w > 0 {
			return w, true
		}
	}
	return 0, false
}

// colsPerRow returns how many of the 4 daily forecast cells fit side-by-side
// in termWidth columns, given each cell's inner display width.
// Only divisors of 4 (4, 2, 1) are returned so rows are always full.
// An unknown width (<= 0) keeps the default 4-column layout.
func colsPerRow(cellWidth, termWidth int) int {
	if termWidth <= 0 {
		return 4
	}
	for _, n := range []int{4, 2} {
		if n*(cellWidth+1)+1 <= termWidth {
			return n
		}
	}
	return 1
}
