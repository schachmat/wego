package frontends

import (
	"fmt"
	"io"
	"math"
	"time"

	runewidth "github.com/mattn/go-runewidth"
	"github.com/schachmat/wego/iface"
)

type emojiConfig struct {
	unit iface.UnitSystem
}

func (c *emojiConfig) formatTemp(cond iface.Cond) string {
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
			return aatPad("? °C/°F", 12)
		}
		t := *cond.TempC
		f := t*1.8 + 32
		return aatPad(fmt.Sprintf("%s°C/%s°F", colorVal(t, t), colorVal(t, f)), 12)
	}

	_, u := c.unit.Temp(0.0)

	if cond.TempC == nil {
		return aatPad(fmt.Sprintf("? %s", u), 12)
	}

	t := *cond.TempC
	if cond.FeelsLikeC != nil {
		fl := *cond.FeelsLikeC
		return aatPad(fmt.Sprintf("%s (%s) %s", color(t), color(fl), u), 12)
	}
	return aatPad(fmt.Sprintf("%s %s", color(t), u), 12)
}

func (c *emojiConfig) formatCond(cur []string, cond iface.Cond, current bool) (ret []string, err error) {
	codes := map[iface.WeatherCode]string{
		iface.CodeUnknown:             "✨",
		iface.CodeCloudy:              "☁️",
		iface.CodeFog:                 "🌫",
		iface.CodeHeavyRain:           "🌧",
		iface.CodeHeavyShowers:        "🌧",
		iface.CodeHeavySnow:           "❄️",
		iface.CodeHeavySnowShowers:    "❄️",
		iface.CodeLightRain:           "🌦",
		iface.CodeLightShowers:        "🌦",
		iface.CodeLightSleet:          "🌧",
		iface.CodeLightSleetShowers:   "🌧",
		iface.CodeLightSnow:           "🌨",
		iface.CodeLightSnowShowers:    "🌨",
		iface.CodePartlyCloudy:        "⛅️",
		iface.CodeSunny:               "☀️",
		iface.CodeThunderyHeavyRain:   "🌩",
		iface.CodeThunderyShowers:     "⛈",
		iface.CodeThunderySnowShowers: "⛈",
		iface.CodeVeryCloudy:          "☁️",
	}

	icon, ok := codes[cond.Code]
	if !ok {
		return nil, fmt.Errorf("emoji-frontend: unknown weather code %d", cond.Code)
	}
	if runewidth.StringWidth(icon) == 1 {
		icon += " "
	}

	desc := cond.Desc
	if !current {
		desc = runewidth.Truncate(runewidth.FillRight(desc, 13), 13, "…")
	}

	ret = append(ret, fmt.Sprintf("%v %v %v", cur[0], "", desc))
	ret = append(ret, fmt.Sprintf("%v%v %v", cur[1], icon, c.formatTemp(cond)))
	return ret, nil
}

func (c *emojiConfig) printAstro(w io.Writer, astro iface.Astro) error {
	ew := &errWriter{w: w}
	tr := currentTranslations()
	// print sun astronomy data if present
	if !astro.Sunrise.IsZero() && !astro.Sunset.IsZero() && !astro.Sunrise.Equal(astro.Sunset) {
		// time for solar noon
		noon := astro.Sunrise.Add(astro.Sunset.Sub(astro.Sunrise) / 2)

		// the actual print statement
		ew.printf("🌞 %s↗ %s %s↑ %s %s↘ %s\n", tr.Rise, astro.Sunrise.Format(time.Kitchen), tr.SolarNoon, noon.Format(time.Kitchen), tr.Set, astro.Sunset.Format(time.Kitchen))
	}
	// print moon astronomy data if present
	if !astro.Moonrise.IsZero() && !astro.Moonset.IsZero() && !astro.Moonrise.Equal(astro.Moonset) {
		ew.printf("🌚 %s↗ %s %s↘ %s\n", tr.Rise, astro.Moonrise.Format(time.Kitchen), tr.Set, astro.Moonset.Format(time.Kitchen))
	}
	return ew.err
}

func (c *emojiConfig) renderRow(rowSlots []iface.Cond) ([]string, error) {
	rows := make([]string, 2)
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

func (c *emojiConfig) printDay(day iface.Day) (ret []string, err error) {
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
	perRow := colsPerRow(15, termWidth)

	tr := currentTranslations()
	dayName := formatDateShortDay(day.Date, tr)
	dateFmt := "┤" + centerText(dayName, 7) + "├"
	switch perRow {
	case 4:
		row, err := c.renderRow(cols)
		if err != nil {
			return nil, err
		}
		ret = append([]string{
			"                            ┌───────┐ ",
			"┌───────────────┬───────────" + dateFmt + "───────────┬───────────────┐",
			"│" + centerText(tr.Morning, 15) + "│" + centerText(tr.Noon, 11) + "└───┬───┘" + centerText(tr.Evening, 11) + "│" + centerText(tr.Night, 15) + "│",
			"├───────────────┼───────────────┼───────────────┼───────────────┤"},
			row...)
		ret = append(ret,
			"└───────────────┴───────────────┴───────────────┴───────────────┘",
			" ")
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
			"            ┌───────┐",
			"┌───────────" + dateFmt + "───────────┐",
			"│" + centerText(tr.Morning, 11) + "└───┬───┘" + centerText(tr.Noon, 11) + "│",
			"├───────────────┼───────────────┤"},
			row1...)
		ret = append(ret,
			"├───────────────┼───────────────┤",
			"│"+centerText(tr.Evening, 15)+"│"+centerText(tr.Night, 15)+"│",
			"├───────────────┼───────────────┤")
		ret = append(ret, row2...)
		ret = append(ret,
			"└───────────────┴───────────────┘",
			" ")
	default:
		headers := []string{
			"│" + centerText(tr.Morning, 15) + "│",
			"│" + centerText(tr.Noon, 15) + "│",
			"│" + centerText(tr.Evening, 15) + "│",
			"│" + centerText(tr.Night, 15) + "│",
		}
		ret = []string{
			"┌───────────────┐",
			"│" + centerText(dayName, 15) + "│",
		}
		for i, h := range headers {
			row, err := c.renderRow(cols[i : i+1])
			if err != nil {
				return nil, err
			}
			ret = append(ret,
				"├───────────────┤",
				h,
				"├───────────────┤")
			ret = append(ret, row...)
		}
		ret = append(ret,
			"└───────────────┘",
			" ")
	}
	return ret, nil
}

func (c *emojiConfig) Setup() {
}

func (c *emojiConfig) Render(w io.Writer, r iface.Data, unitSystem iface.UnitSystem) error {
	c.unit = unitSystem

	tr := currentTranslations()
	ew := newErrWriter(w, isMonochrome())
	ew.printf("%s %s\n\n", tr.WeatherFor, r.Location)

	out, err := c.formatCond(make([]string, 2), r.Current, true)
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
	ew.println()
	for _, d := range r.Forecast {
		if ew.Err() != nil {
			return ew.Err()
		}
		if err := c.printAstro(ew.w, d.Astronomy); err != nil {
			return err
		}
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
	iface.AllFrontends["emoji"] = &emojiConfig{}
}
