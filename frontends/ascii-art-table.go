package frontends

import (
	"flag"
	"fmt"
	"io"
	"math"
	"regexp"
	"strings"
	"time"

	runewidth "github.com/mattn/go-runewidth"
	"github.com/schachmat/wego/iface"
)

type aatConfig struct {
	coords  bool
	compact bool

	unit iface.UnitSystem
}

func timeOfDay(t time.Time) time.Duration {
	return time.Duration(t.Hour())*time.Hour +
		time.Duration(t.Minute())*time.Minute +
		time.Duration(t.Second())*time.Second +
		time.Duration(t.Nanosecond())
}

// TODO: replace s parameter with printf interface?
func aatPad(s string, mustLen int) (ret string) {
	ansiEsc := regexp.MustCompile("\033.*?m")
	ret = s
	realLen := runewidth.StringWidth(ansiEsc.ReplaceAllLiteralString(s, ""))
	delta := mustLen - realLen
	if delta > 0 {
		ret += "\033[0m" + strings.Repeat(" ", delta)
	} else if delta < 0 {
		toks := ansiEsc.Split(s, 2)
		tokLen := runewidth.StringWidth(toks[0])
		if tokLen > mustLen {
			ret = fmt.Sprintf("%.*s\033[0m", mustLen, toks[0])
		} else {
			esc := ansiEsc.FindString(s)
			ret = fmt.Sprintf("%s%s%s", toks[0], esc, aatPad(toks[1], mustLen-tokLen))
		}
	}
	return
}

func (c *aatConfig) formatTemp(cond iface.Cond) string {
	colmap := []struct {
		maxtemp float32
		color   int
	}{
		{-15, 21}, {-12, 27}, {-9, 33}, {-6, 39}, {-3, 45},
		{0, 51}, {2, 50}, {4, 49}, {6, 48}, {8, 47},
		{10, 46}, {13, 82}, {16, 118}, {19, 154}, {22, 190},
		{25, 226}, {28, 220}, {31, 214}, {34, 208}, {37, 202},
	}
	if darkBackground() {
		// On dark terminals the deep-blue palette entries (21, 27) have very
		// low contrast against the background and are nearly invisible.
		// Shift the cold-temperature entries to brighter cyan-blue shades.
		brightColdColors := []int{33, 39, 45, 51, 51}
		for i, c := range brightColdColors {
			colmap[i].color = c
		}
	}
	colorVal := func(tempForColor, val float32) string {
		col := 196
		for _, candidate := range colmap {
			if tempForColor < candidate.maxtemp {
				col = candidate.color
				break
			}
		}
		return fmt.Sprintf("\033[38;5;%03dm%d\033[0m", col, roundInt(val))
	}
	color := func(temp float32) string {
		t, _ := c.unit.Temp(temp)
		return colorVal(temp, t)
	}

	if dualTemp {
		if cond.TempC == nil {
			return aatPad("? °C / °F", 15)
		}
		t := *cond.TempC
		f := t*1.8 + 32
		return aatPad(fmt.Sprintf("%s°C / %s°F", colorVal(t, t), colorVal(t, f)), 15)
	}

	_, u := c.unit.Temp(0.0)

	if cond.TempC == nil {
		return aatPad(fmt.Sprintf("? %s", u), 15)
	}

	t := *cond.TempC
	if cond.FeelsLikeC != nil {
		fl := *cond.FeelsLikeC
		return aatPad(fmt.Sprintf("%s (%s) %s", color(t), color(fl), u), 15)
	}
	return aatPad(fmt.Sprintf("%s %s", color(t), u), 15)
}

func (c *aatConfig) formatWind(cond iface.Cond) string {
	windDir := func(deg *int) string {
		if deg == nil {
			return "?"
		}
		arrows := []string{"↓", "↙", "←", "↖", "↑", "↗", "→", "↘"}
		d := ((*deg % 360) + 360) % 360
		return "\033[1m" + arrows[((d+22)%360)/45] + "\033[0m"
	}
	color := func(spdKmph float32) string {
		colmap := []struct {
			maxtemp float32
			color   int
		}{
			{0, 46}, {4, 82}, {7, 118}, {10, 154}, {13, 190},
			{16, 226}, {20, 220}, {24, 214}, {28, 208}, {32, 202},
		}

		col := 196
		for _, candidate := range colmap {
			if spdKmph < candidate.maxtemp {
				col = candidate.color
				break
			}
		}

		s, _ := c.unit.Speed(spdKmph)
		return fmt.Sprintf("\033[38;5;%03dm%d\033[0m", col, roundInt(s))
	}

	_, u := c.unit.Speed(0.0)

	if cond.WindspeedKmph == nil {
		return aatPad(windDir(cond.WinddirDegree), 15)
	}
	s := *cond.WindspeedKmph

	if cond.WindGustKmph != nil {
		if g := *cond.WindGustKmph; g > s {
			return aatPad(fmt.Sprintf("%s %s – %s %s", windDir(cond.WinddirDegree), color(s), color(g), u), 15)
		}
	}

	return aatPad(fmt.Sprintf("%s %s %s", windDir(cond.WinddirDegree), color(s), u), 15)
}

func (c *aatConfig) formatVisibility(cond iface.Cond) string {
	if cond.VisibleDistM == nil {
		return aatPad("", 15)
	}
	v, u := c.unit.Distance(*cond.VisibleDistM)
	return aatPad(fmt.Sprintf("%d %s", roundInt(v), u), 15)
}

func (c *aatConfig) formatRain(cond iface.Cond) string {
	if cond.PrecipM != nil {
		v, u := c.unit.Distance(*cond.PrecipM)
		u += "/h" // it's the same in all unit systems
		if cond.ChanceOfRainPercent != nil {
			return aatPad(fmt.Sprintf("%.1f %s | %d%%", roundTenths(v), u, *cond.ChanceOfRainPercent), 15)
		}
		return aatPad(fmt.Sprintf("%.1f %s", roundTenths(v), u), 15)
	} else if cond.ChanceOfRainPercent != nil {
		return aatPad(fmt.Sprintf("%d%%", *cond.ChanceOfRainPercent), 15)
	}
	return aatPad("", 15)
}

func (c *aatConfig) formatCond(cur []string, cond iface.Cond, current bool) (ret []string, err error) {
	codes := map[iface.WeatherCode][]string{
		iface.CodeUnknown: {
			"    .-.      ",
			"     __)     ",
			"    (        ",
			"     `-᾿     ",
			"      •      ",
		},
		iface.CodeCloudy: {
			"             ",
			"\033[38;5;250m     .--.    \033[0m",
			"\033[38;5;250m  .-(    ).  \033[0m",
			"\033[38;5;250m (___.__)__) \033[0m",
			"             ",
		},
		iface.CodeFog: {
			"             ",
			"\033[38;5;251m _ - _ - _ - \033[0m",
			"\033[38;5;251m  _ - _ - _  \033[0m",
			"\033[38;5;251m _ - _ - _ - \033[0m",
			"             ",
		},
		iface.CodeHeavyRain: {
			"\033[38;5;244;1m     .-.     \033[0m",
			"\033[38;5;244;1m    (   ).   \033[0m",
			"\033[38;5;244;1m   (___(__)  \033[0m",
			"\033[38;5;33;1m  ‚ʻ‚ʻ‚ʻ‚ʻ   \033[0m",
			"\033[38;5;33;1m  ‚ʻ‚ʻ‚ʻ‚ʻ   \033[0m",
		},
		iface.CodeHeavyShowers: {
			"\033[38;5;226m _`/\"\"\033[38;5;244;1m.-.    \033[0m",
			"\033[38;5;226m  ,\\_\033[38;5;244;1m(   ).  \033[0m",
			"\033[38;5;226m   /\033[38;5;244;1m(___(__) \033[0m",
			"\033[38;5;33;1m   ‚ʻ‚ʻ‚ʻ‚ʻ  \033[0m",
			"\033[38;5;33;1m   ‚ʻ‚ʻ‚ʻ‚ʻ  \033[0m",
		},
		iface.CodeHeavySnow: {
			"\033[38;5;244;1m     .-.     \033[0m",
			"\033[38;5;244;1m    (   ).   \033[0m",
			"\033[38;5;244;1m   (___(__)  \033[0m",
			"\033[38;5;255;1m   * * * *   \033[0m",
			"\033[38;5;255;1m  * * * *    \033[0m",
		},
		iface.CodeHeavySnowShowers: {
			"\033[38;5;226m _`/\"\"\033[38;5;244;1m.-.    \033[0m",
			"\033[38;5;226m  ,\\_\033[38;5;244;1m(   ).  \033[0m",
			"\033[38;5;226m   /\033[38;5;244;1m(___(__) \033[0m",
			"\033[38;5;255;1m    * * * *  \033[0m",
			"\033[38;5;255;1m   * * * *   \033[0m",
		},
		iface.CodeLightRain: {
			"\033[38;5;250m     .-.     \033[0m",
			"\033[38;5;250m    (   ).   \033[0m",
			"\033[38;5;250m   (___(__)  \033[0m",
			"\033[38;5;111m    ʻ ʻ ʻ ʻ  \033[0m",
			"\033[38;5;111m   ʻ ʻ ʻ ʻ   \033[0m",
		},
		iface.CodeLightShowers: {
			"\033[38;5;226m _`/\"\"\033[38;5;250m.-.    \033[0m",
			"\033[38;5;226m  ,\\_\033[38;5;250m(   ).  \033[0m",
			"\033[38;5;226m   /\033[38;5;250m(___(__) \033[0m",
			"\033[38;5;111m     ʻ ʻ ʻ ʻ \033[0m",
			"\033[38;5;111m    ʻ ʻ ʻ ʻ  \033[0m",
		},
		iface.CodeLightSleet: {
			"\033[38;5;250m     .-.     \033[0m",
			"\033[38;5;250m    (   ).   \033[0m",
			"\033[38;5;250m   (___(__)  \033[0m",
			"\033[38;5;111m    ʻ \033[38;5;255m*\033[38;5;111m ʻ \033[38;5;255m*  \033[0m",
			"\033[38;5;255m   *\033[38;5;111m ʻ \033[38;5;255m*\033[38;5;111m ʻ   \033[0m",
		},
		iface.CodeLightSleetShowers: {
			"\033[38;5;226m _`/\"\"\033[38;5;250m.-.    \033[0m",
			"\033[38;5;226m  ,\\_\033[38;5;250m(   ).  \033[0m",
			"\033[38;5;226m   /\033[38;5;250m(___(__) \033[0m",
			"\033[38;5;111m     ʻ \033[38;5;255m*\033[38;5;111m ʻ \033[38;5;255m* \033[0m",
			"\033[38;5;255m    *\033[38;5;111m ʻ \033[38;5;255m*\033[38;5;111m ʻ  \033[0m",
		},
		iface.CodeLightSnow: {
			"\033[38;5;250m     .-.     \033[0m",
			"\033[38;5;250m    (   ).   \033[0m",
			"\033[38;5;250m   (___(__)  \033[0m",
			"\033[38;5;255m    *  *  *  \033[0m",
			"\033[38;5;255m   *  *  *   \033[0m",
		},
		iface.CodeLightSnowShowers: {
			"\033[38;5;226m _`/\"\"\033[38;5;250m.-.    \033[0m",
			"\033[38;5;226m  ,\\_\033[38;5;250m(   ).  \033[0m",
			"\033[38;5;226m   /\033[38;5;250m(___(__) \033[0m",
			"\033[38;5;255m     *  *  * \033[0m",
			"\033[38;5;255m    *  *  *  \033[0m",
		},
		iface.CodePartlyCloudy: {
			"\033[38;5;226m   \\__/\033[0m      ",
			"\033[38;5;226m __/  \033[38;5;250m.-.    \033[0m",
			"\033[38;5;226m   \\_\033[38;5;250m(   ).  \033[0m",
			"\033[38;5;226m   /\033[38;5;250m(___(__) \033[0m",
			"             ",
		},
		iface.CodeSunny: {
			"\033[38;5;226m    \\ . /    \033[0m",
			"\033[38;5;226m   - .-. -   \033[0m",
			"\033[38;5;226m  ‒ (   ) ‒  \033[0m",
			"\033[38;5;226m   . `-᾿ .   \033[0m",
			"\033[38;5;226m    / ' \\    \033[0m",
		},
		iface.CodeThunderyHeavyRain: {
			"\033[38;5;244;1m     .-.     \033[0m",
			"\033[38;5;244;1m    (   ).   \033[0m",
			"\033[38;5;244;1m   (___(__)  \033[0m",
			"\033[38;5;33;1m  ‚ʻ\033[38;5;228;5m⚡\033[38;5;33;25mʻ‚\033[38;5;228;5m⚡\033[38;5;33;25m‚ʻ   \033[0m",
			"\033[38;5;33;1m  ‚ʻ‚ʻ\033[38;5;228;5m⚡\033[38;5;33;25mʻ‚ʻ   \033[0m",
		},
		iface.CodeThunderyShowers: {
			"\033[38;5;226m _`/\"\"\033[38;5;250m.-.    \033[0m",
			"\033[38;5;226m  ,\\_\033[38;5;250m(   ).  \033[0m",
			"\033[38;5;226m   /\033[38;5;250m(___(__) \033[0m",
			"\033[38;5;228;5m    ⚡\033[38;5;111;25mʻ ʻ\033[38;5;228;5m⚡\033[38;5;111;25mʻ ʻ \033[0m",
			"\033[38;5;111m    ʻ ʻ ʻ ʻ  \033[0m",
		},
		iface.CodeThunderySnowShowers: {
			"\033[38;5;226m _`/\"\"\033[38;5;250m.-.    \033[0m",
			"\033[38;5;226m  ,\\_\033[38;5;250m(   ).  \033[0m",
			"\033[38;5;226m   /\033[38;5;250m(___(__) \033[0m",
			"\033[38;5;255m     *\033[38;5;228;5m⚡\033[38;5;255;25m *\033[38;5;228;5m⚡\033[38;5;255;25m * \033[0m",
			"\033[38;5;255m    *  *  *  \033[0m",
		},
		iface.CodeVeryCloudy: {
			"             ",
			"\033[38;5;244;1m     .--.    \033[0m",
			"\033[38;5;244;1m  .-(    ).  \033[0m",
			"\033[38;5;244;1m (___.__)__) \033[0m",
			"             ",
		},
	}

	icon := make([]string, 5)
	if !c.compact {
		var ok bool
		icon, ok = codes[cond.Code]
		if !ok {
			return nil, fmt.Errorf("aat-frontend: unknown weather code %d", cond.Code)
		}
	}

	desc := cond.Desc
	if !current {
		desc = runewidth.Truncate(runewidth.FillRight(desc, 15), 15, "…")
	}

	ret = append(ret, fmt.Sprintf("%v %v %v", cur[0], icon[0], desc))
	ret = append(ret, fmt.Sprintf("%v %v %v", cur[1], icon[1], c.formatTemp(cond)))
	ret = append(ret, fmt.Sprintf("%v %v %v", cur[2], icon[2], c.formatWind(cond)))
	ret = append(ret, fmt.Sprintf("%v %v %v", cur[3], icon[3], c.formatVisibility(cond)))
	ret = append(ret, fmt.Sprintf("%v %v %v", cur[4], icon[4], c.formatRain(cond)))
	return ret, nil
}

func (c *aatConfig) formatGeo(coords *iface.LatLon) (ret string) {
	if !c.coords || coords == nil {
		return ""
	}

	lat, lon := "N", "E"
	if coords.Latitude < 0 {
		lat = "S"
	}
	if coords.Longitude < 0 {
		lon = "W"
	}
	ret = " "
	ret += fmt.Sprintf("(%.1f°%s", math.Abs(float64(coords.Latitude)), lat)
	ret += fmt.Sprintf(" %.1f°%s)", math.Abs(float64(coords.Longitude)), lon)
	return
}

func (c *aatConfig) renderRow(rowSlots []iface.Cond) ([]string, error) {
	rows := make([]string, 5)
	for i := range rows {
		rows[i] = "│"
	}
	for _, s := range rowSlots {
		var err error
		rows, err = c.formatCond(rows, s, false)
		if err != nil {
			return nil, err
		}
		for i := range rows {
			rows[i] += "│"
		}
	}
	return rows, nil
}

func (c *aatConfig) printDay(day iface.Day) (ret []string, err error) {
	desiredTimesOfDay := []time.Duration{
		8 * time.Hour,
		12 * time.Hour,
		19 * time.Hour,
		23 * time.Hour,
	}

	// save our selected elements from day.Slots in this array
	cols := make([]iface.Cond, len(desiredTimesOfDay))
	// find hourly data which fits the desired times of day best
	for _, candidate := range day.Slots {
		cand := timeOfDay(candidate.Time)
		for i, col := range cols {
			cur := timeOfDay(col.Time)
			if col.Time.IsZero() || math.Abs(float64(cand-desiredTimesOfDay[i])) < math.Abs(float64(cur-desiredTimesOfDay[i])) {
				cols[i] = candidate
			}
		}
	}

	termWidth, _ := getTerminalWidth()
	cellWidth := 30
	if c.compact {
		cellWidth = 17
	}
	perRow := colsPerRow(cellWidth, termWidth)

	tr := currentTranslations()
	dateStr := formatDateAAT(day.Date, tr)
	dateFmt := "┤" + centerText(dateStr, 13) + "├"
	if !c.compact {
		switch perRow {
		case 4:
			row, err := c.renderRow(cols)
			if err != nil {
				return nil, err
			}
			ret = append([]string{
				"                                                       ┌─────────────┐                                                       ",
				"┌──────────────────────────────┬───────────────────────" + dateFmt + "───────────────────────┬──────────────────────────────┐",
				"│" + centerText(tr.Morning, 30) + "│" + centerText(tr.Noon, 23) + "└──────┬──────┘" + centerText(tr.Evening, 23) + "│" + centerText(tr.Night, 30) + "│",
				"├──────────────────────────────┼──────────────────────────────┼──────────────────────────────┼──────────────────────────────┤"},
				row...)
			ret = append(ret,
				"└──────────────────────────────┴──────────────────────────────┴──────────────────────────────┴──────────────────────────────┘")
		case 2:
			row1, err := c.renderRow(cols[0:2])
			if err != nil {
				return nil, err
			}
			row2, err := c.renderRow(cols[2:4])
			if err != nil {
				return nil, err
			}
			ret = append([]string{
				"                        ┌─────────────┐                        ",
				"┌───────────────────────" + dateFmt + "───────────────────────┐",
				"│" + centerText(tr.Morning, 23) + "└──────┬──────┘" + centerText(tr.Noon, 23) + "│",
				"├──────────────────────────────┼──────────────────────────────┤"},
				row1...)
			ret = append(ret,
				"├──────────────────────────────┼──────────────────────────────┤",
				"│"+centerText(tr.Evening, 30)+"│"+centerText(tr.Night, 30)+"│",
				"├──────────────────────────────┼──────────────────────────────┤")
			ret = append(ret, row2...)
			ret = append(ret,
				"└──────────────────────────────┴──────────────────────────────┘")
		default:
			headers := []string{
				"│" + centerText(tr.Morning, 30) + "│",
				"│" + centerText(tr.Noon, 30) + "│",
				"│" + centerText(tr.Evening, 30) + "│",
				"│" + centerText(tr.Night, 30) + "│",
			}
			ret = []string{
				"┌──────────────────────────────┐",
				"│" + centerText(dateStr, 30) + "│",
			}
			for i, h := range headers {
				row, err := c.renderRow(cols[i : i+1])
				if err != nil {
					return nil, err
				}
				ret = append(ret,
					"├──────────────────────────────┤",
					h,
					"├──────────────────────────────┤")
				ret = append(ret, row...)
			}
			ret = append(ret,
				"└──────────────────────────────┘")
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
	ew.printf("%s %s%s\n\n", tr.WeatherFor, r.Location, c.formatGeo(r.GeoLoc))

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
