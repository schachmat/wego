package frontends

import (
	"math"
	"regexp"
	"strings"
	"time"

	runewidth "github.com/mattn/go-runewidth"
	"github.com/schachmat/wego/iface"
)

var ansiEscapeRe = regexp.MustCompile("\033.*?m")

// displayWidth uses EastAsianWidth=false so box-drawing characters, arrows,
// degree signs, and dashes always measure as 1 column regardless of host
// locale (e.g. LANG=ja_JP.UTF-8 or RUNEWIDTH_EASTASIAN=1), while full-width
// CJK ideographs still measure as 2 columns.
var displayWidth = &runewidth.Condition{
	EastAsianWidth:     false,
	StrictEmojiNeutral: true,
}

var desiredTimesOfDay = [4]time.Duration{
	8 * time.Hour,
	12 * time.Hour,
	19 * time.Hour,
	23 * time.Hour,
}

func timeOfDay(t time.Time) time.Duration {
	return time.Duration(t.Hour())*time.Hour +
		time.Duration(t.Minute())*time.Minute +
		time.Duration(t.Second())*time.Second +
		time.Duration(t.Nanosecond())
}

func selectSlots(slots []iface.Cond) [4]iface.Cond {
	var cols [4]iface.Cond
	for _, candidate := range slots {
		cand := timeOfDay(candidate.Time)
		for i, col := range cols {
			cur := timeOfDay(col.Time)
			if col.Time.IsZero() || math.Abs(float64(cand-desiredTimesOfDay[i])) < math.Abs(float64(cur-desiredTimesOfDay[i])) {
				cols[i] = candidate
			}
		}
	}
	return cols
}

func padWidth(s string, mustLen int) string {
	realLen := displayWidth.StringWidth(ansiEscapeRe.ReplaceAllLiteralString(s, ""))
	delta := mustLen - realLen
	if delta == 0 {
		return s
	}
	if delta > 0 {
		return s + "\033[0m" + strings.Repeat(" ", delta)
	}
	toks := ansiEscapeRe.Split(s, 2)
	tokLen := displayWidth.StringWidth(toks[0])
	if tokLen > mustLen {
		trunc := displayWidth.Truncate(toks[0], mustLen, "")
		if rem := mustLen - displayWidth.StringWidth(trunc); rem > 0 {
			trunc += strings.Repeat(" ", rem)
		}
		return trunc + "\033[0m"
	}
	esc := ansiEscapeRe.FindString(s)
	return toks[0] + esc + padWidth(toks[1], mustLen-tokLen)
}

func padPlain(s string, mustLen int) string {
	realLen := displayWidth.StringWidth(s)
	if realLen == mustLen {
		return s
	}
	if realLen < mustLen {
		return s + strings.Repeat(" ", mustLen-realLen)
	}
	trunc := displayWidth.Truncate(s, mustLen, "")
	if rem := mustLen - displayWidth.StringWidth(trunc); rem > 0 {
		trunc += strings.Repeat(" ", rem)
	}
	return trunc
}

func padMinPlain(s string, minLen int) string {
	realLen := displayWidth.StringWidth(s)
	if realLen < minLen {
		return s + strings.Repeat(" ", minLen-realLen)
	}
	return s
}

func maxPlainWidth(minLen int, items []string) int {
	w := minLen
	for _, s := range items {
		if sw := displayWidth.StringWidth(s); sw > w {
			w = sw
		}
	}
	return w
}

func renderRow(height int, slots []iface.Cond, formatCell func([]string, iface.Cond) ([]string, error)) ([]string, error) {
	rows := make([]string, height)
	for i := range rows {
		rows[i] = "│"
	}
	for _, s := range slots {
		var err error
		rows, err = formatCell(rows, s)
		if err != nil {
			return nil, err
		}
		for i := range rows {
			rows[i] += "│"
		}
	}
	return rows, nil
}

type dayBoxSpec struct {
	cellWidth    int
	dateWidth    int
	top4RightPad string
	top2RightPad string
	trailingLine string
}

func boxDay(spec dayBoxSpec, dateStr string, tr uiStrings, cols []iface.Cond, perRow int, render func([]iface.Cond) ([]string, error)) ([]string, error) {
	cw := spec.cellWidth
	dw := spec.dateWidth
	side := cw - (dw+1)/2
	capLen := (dw - 1) / 2
	bar := strings.Repeat("─", cw)
	sideBar := strings.Repeat("─", side)
	capBar := strings.Repeat("─", capLen)
	dateBoxTop := "┌" + strings.Repeat("─", dw) + "┐"
	dateFmt := "┤" + centerText(dateStr, dw) + "├"
	dateCap := "└" + capBar + "┬" + capBar + "┘"

	var ret []string
	switch perRow {
	case 4:
		row, err := render(cols)
		if err != nil {
			return nil, err
		}
		ret = append([]string{
			strings.Repeat(" ", cw+1+side+1) + dateBoxTop + spec.top4RightPad,
			"┌" + bar + "┬" + sideBar + dateFmt + sideBar + "┬" + bar + "┐",
			"│" + centerText(tr.Morning, cw) + "│" + centerText(tr.Noon, side) + dateCap + centerText(tr.Evening, side) + "│" + centerText(tr.Night, cw) + "│",
			"├" + bar + "┼" + bar + "┼" + bar + "┼" + bar + "┤"},
			row...)
		ret = append(ret, "└"+bar+"┴"+bar+"┴"+bar+"┴"+bar+"┘")
	case 2:
		row1, err := render(cols[0:2])
		if err != nil {
			return nil, err
		}
		row2, err := render(cols[2:4])
		if err != nil {
			return nil, err
		}
		ret = append([]string{
			strings.Repeat(" ", side+1) + dateBoxTop + spec.top2RightPad,
			"┌" + sideBar + dateFmt + sideBar + "┐",
			"│" + centerText(tr.Morning, side) + dateCap + centerText(tr.Noon, side) + "│",
			"├" + bar + "┼" + bar + "┤"},
			row1...)
		ret = append(ret,
			"├"+bar+"┼"+bar+"┤",
			"│"+centerText(tr.Evening, cw)+"│"+centerText(tr.Night, cw)+"│",
			"├"+bar+"┼"+bar+"┤")
		ret = append(ret, row2...)
		ret = append(ret, "└"+bar+"┴"+bar+"┘")
	default:
		headers := []string{
			"│" + centerText(tr.Morning, cw) + "│",
			"│" + centerText(tr.Noon, cw) + "│",
			"│" + centerText(tr.Evening, cw) + "│",
			"│" + centerText(tr.Night, cw) + "│",
		}
		ret = []string{
			"┌" + bar + "┐",
			"│" + centerText(dateStr, cw) + "│",
		}
		for i, h := range headers {
			row, err := render(cols[i : i+1])
			if err != nil {
				return nil, err
			}
			ret = append(ret, "├"+bar+"┤", h, "├"+bar+"┤")
			ret = append(ret, row...)
		}
		ret = append(ret, "└"+bar+"┘")
	}
	if spec.trailingLine != "" {
		ret = append(ret, spec.trailingLine)
	}
	return ret, nil
}
