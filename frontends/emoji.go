package frontends

import (
	"fmt"
	"log"
	"math"
	"os"
	"time"

	colorable "github.com/mattn/go-colorable"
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
		return fmt.Sprintf("\033[38;5;%03dm%d\033[0m", col, int(val))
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

func (c *emojiConfig) formatCond(cur []string, cond iface.Cond, current bool) (ret []string) {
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
		log.Fatalln("emoji-frontend: The following weather code has no icon:", cond.Code)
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
	return
}

func (c *emojiConfig) printAstro(astro iface.Astro) {
	tr := currentTranslations()
	// print sun astronomy data if present
	if astro.Sunrise != astro.Sunset {
		// half the distance between sunrise and sunset
		noon_distance := time.Duration(int64(float32(astro.Sunset.UnixNano()-astro.Sunrise.UnixNano()) * 0.5))
		// time for solar noon
		noon := astro.Sunrise.Add(noon_distance)

		// the actual print statement
		fmt.Printf("🌞 %s↗ %s %s↑ %s %s↘ %s\n", tr.Rise, astro.Sunrise.Format(time.Kitchen), tr.SolarNoon, noon.Format(time.Kitchen), tr.Set, astro.Sunset.Format(time.Kitchen))
	}
	// print moon astronomy data if present
	if astro.Moonrise != astro.Moonset {
		fmt.Printf("🌚 %s↗ %s %s↘ %s\n", tr.Rise, astro.Moonrise.Format(time.Kitchen), tr.Set, astro.Moonset.Format(time.Kitchen))
	}
}

func (c *emojiConfig) renderRow(rowSlots []iface.Cond) []string {
	rows := make([]string, 2)
	for i := range rows {
		rows[i] = "│"
	}
	for _, s := range rowSlots {
		rows = c.formatCond(rows, s, false)
		for i := range rows {
			rows[i] += "│"
		}
	}
	return rows
}

func (c *emojiConfig) printDay(day iface.Day) (ret []string) {
	desiredTimesOfDay := []time.Duration{
		8 * time.Hour,
		12 * time.Hour,
		19 * time.Hour,
		23 * time.Hour,
	}

	c.printAstro(day.Astronomy)

	// save our selected elements from day.Slots in this array
	cols := make([]iface.Cond, len(desiredTimesOfDay))
	// find hourly data which fits the desired times of day best
	for _, candidate := range day.Slots {
		cand := candidate.Time.UTC().Sub(candidate.Time.Truncate(24 * time.Hour))
		for i, col := range cols {
			cur := col.Time.Sub(col.Time.Truncate(24 * time.Hour))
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
		ret = append([]string{
			"                            ┌───────┐ ",
			"┌───────────────┬───────────" + dateFmt + "───────────┬───────────────┐",
			"│" + centerText(tr.Morning, 15) + "│" + centerText(tr.Noon, 11) + "└───┬───┘" + centerText(tr.Evening, 11) + "│" + centerText(tr.Night, 15) + "│",
			"├───────────────┼───────────────┼───────────────┼───────────────┤"},
			c.renderRow(cols)...)
		ret = append(ret,
			"└───────────────┴───────────────┴───────────────┴───────────────┘",
			" ")
	case 2:
		ret = append([]string{
			"            ┌───────┐",
			"┌───────────" + dateFmt + "───────────┐",
			"│" + centerText(tr.Morning, 11) + "└───┬───┘" + centerText(tr.Noon, 11) + "│",
			"├───────────────┼───────────────┤"},
			c.renderRow(cols[0:2])...)
		ret = append(ret,
			"├───────────────┼───────────────┤",
			"│"+centerText(tr.Evening, 15)+"│"+centerText(tr.Night, 15)+"│",
			"├───────────────┼───────────────┤")
		ret = append(ret, c.renderRow(cols[2:4])...)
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
			ret = append(ret,
				"├───────────────┤",
				h,
				"├───────────────┤")
			ret = append(ret, c.renderRow(cols[i:i+1])...)
		}
		ret = append(ret,
			"└───────────────┘",
			" ")
	}
	return ret
}

func (c *emojiConfig) Setup() {
}

func (c *emojiConfig) Render(r iface.Data, unitSystem iface.UnitSystem) {
	c.unit = unitSystem

	tr := currentTranslations()
	fmt.Printf("%s %s\n\n", tr.WeatherFor, r.Location)
	stdout := colorable.NewColorableStdout()
	if isMonochrome() {
		stdout = colorable.NewNonColorable(os.Stdout)
	}

	out := c.formatCond(make([]string, 5), r.Current, true)
	for _, val := range out {
		_, _ = fmt.Fprintln(stdout, val)
	}

	if len(r.Alerts) > 0 {
		_, _ = fmt.Fprintln(stdout)
		for _, a := range r.Alerts {
			_, _ = fmt.Fprintln(stdout, formatAlertLine(a, !isMonochrome()))
		}
	}

	if len(r.Forecast) == 0 {
		return
	}
	if r.Forecast == nil {
		log.Fatal("No detailed weather forecast available.")
	}
	fmt.Printf("\n")
	for _, d := range r.Forecast {
		for _, val := range c.printDay(d) {
			_, _ = fmt.Fprintln(stdout, val)
		}
	}
}

func init() {
	iface.AllFrontends["emoji"] = &emojiConfig{}
}
