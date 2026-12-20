package frontends

import (
	"flag"
	"fmt"
	"io"
	"strings"

	runewidth "github.com/mattn/go-runewidth"
	"github.com/schachmat/wego/iface"
)

var aatDayBox = dayBoxSpec{
	cellWidth:    30,
	dateWidth:    13,
	top4RightPad: strings.Repeat(" ", 55),
	top2RightPad: strings.Repeat(" ", 24),
}

type aatConfig struct {
	coords  bool
	compact bool

	unit iface.UnitSystem
}

func (c *aatConfig) formatTemp(cond iface.Cond) string {
	return fmtTempColored(cond, c.unit, 15, " / ")
}

func (c *aatConfig) formatWind(cond iface.Cond) string {
	return padWidth(fmtWind(cond, c.unit, true), 15)
}

func (c *aatConfig) formatVisibility(cond iface.Cond) string {
	return padWidth(fmtVisibility(cond, c.unit), 15)
}

func (c *aatConfig) formatRain(cond iface.Cond) string {
	return padWidth(fmtRain(cond, c.unit, " | "), 15)
}

func (c *aatConfig) formatCond(cur []string, cond iface.Cond, current bool) ([]string, error) {
	icon := make([]string, 5)
	if !c.compact {
		var ok bool
		icon, ok = aatIcons[cond.Code]
		if !ok {
			return nil, fmt.Errorf("aat-frontend: unknown weather code %d", cond.Code)
		}
	}

	desc := cond.Desc
	if !current {
		desc = runewidth.Truncate(runewidth.FillRight(desc, 15), 15, "…")
	}

	var ret []string
	ret = append(ret, fmt.Sprintf("%v %v %v", cur[0], icon[0], desc))
	ret = append(ret, fmt.Sprintf("%v %v %v", cur[1], icon[1], c.formatTemp(cond)))
	ret = append(ret, fmt.Sprintf("%v %v %v", cur[2], icon[2], c.formatWind(cond)))
	ret = append(ret, fmt.Sprintf("%v %v %v", cur[3], icon[3], c.formatVisibility(cond)))
	ret = append(ret, fmt.Sprintf("%v %v %v", cur[4], icon[4], c.formatRain(cond)))
	return ret, nil
}

func (c *aatConfig) renderRow(rowSlots []iface.Cond) ([]string, error) {
	return renderRow(5, rowSlots, func(rows []string, s iface.Cond) ([]string, error) {
		return c.formatCond(rows, s, false)
	})
}

func (c *aatConfig) printDay(day iface.Day) ([]string, error) {
	selected := selectSlots(day.Slots)
	cols := selected[:]

	termWidth, _ := getTerminalWidth()
	cellWidth := 30
	if c.compact {
		cellWidth = 17
	}
	perRow := colsPerRow(cellWidth, termWidth)

	tr := currentTranslations()
	dateStr := formatDateAAT(day.Date, tr)

	var ret []string
	var err error
	if !c.compact {
		ret, err = boxDay(aatDayBox, dateStr, tr, cols, perRow, c.renderRow)
		if err != nil {
			return nil, err
		}
	} else {
		merge := func(src string, width int) string {
			label := runewidth.Truncate(src, width, "")
			rem := width - runewidth.StringWidth(label)
			if rem < 0 {
				rem = 0
			}
			return label + strings.Repeat("─", rem)
		}

		slotNames := []string{tr.Morning, tr.Noon, tr.Evening, tr.Night}
		bar := strings.Repeat("─", cellWidth)
		ret = []string{dateStr}
		for r := 0; r < len(cols); r += perRow {
			left, sep, right := "┌", "┬", "┐"
			if r > 0 {
				left, sep, right = "├", "┼", "┤"
			}
			segs := make([]string, perRow)
			for j := range perRow {
				segs[j] = merge(slotNames[r+j], cellWidth)
			}
			row, err := c.renderRow(cols[r : r+perRow])
			if err != nil {
				return nil, err
			}
			ret = append(ret, left+strings.Join(segs, sep)+right)
			ret = append(ret, row...)
		}
		bars := make([]string, perRow)
		for j := range perRow {
			bars[j] = bar
		}
		ret = append(ret, "└"+strings.Join(bars, "┴")+"┘")
	}

	if astroLine := formatSunAstroPlain(day.Astronomy); astroLine != "" {
		ret = append(ret, astroLine)
	}

	return ret, nil
}

func (c *aatConfig) Setup() {
	flag.BoolVar(&c.coords, "aat-coords", false, "aat-frontend: Show geo coordinates")
	flag.BoolVar(&c.compact, "aat-compact", false, "aat-frontend: Compact output")
}

func (c *aatConfig) Render(w io.Writer, r iface.Data, unitSystem iface.UnitSystem) error {
	c.unit = unitSystem

	tr := currentTranslations()
	ew := newErrWriter(w, isMonochrome())
	ew.printf("%s %s%s\n\n", tr.WeatherFor, r.Location, fmtGeo(r.GeoLoc, c.coords))

	out, err := c.formatCond(make([]string, 5), r.Current, true)
	if err != nil {
		return err
	}
	for _, val := range out {
		ew.println(val)
	}

	if len(r.Alerts) > 0 {
		ew.println()
		for _, a := range r.Alerts {
			ew.println(formatAlertLine(a, !isMonochrome()))
		}
	}

	if len(r.Forecast) == 0 {
		return ew.Err()
	}
	for _, d := range r.Forecast {
		lines, err := c.printDay(d)
		if err != nil {
			return err
		}
		for _, val := range lines {
			ew.println(val)
		}
	}
	return ew.Err()
}

func init() {
	iface.AllFrontends["ascii-art-table"] = &aatConfig{}
}
