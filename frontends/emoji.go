package frontends

import (
	"fmt"
	"io"
	"time"

	runewidth "github.com/mattn/go-runewidth"
	"github.com/schachmat/wego/iface"
)

var emojiDayBox = dayBoxSpec{
	cellWidth:    15,
	dateWidth:    7,
	top4RightPad: " ",
	trailingLine: " ",
}

type emojiConfig struct {
	unit iface.UnitSystem
}

func (c *emojiConfig) formatTemp(cond iface.Cond) string {
	return fmtTempColored(cond, c.unit, 12, "/")
}

func (c *emojiConfig) formatCond(cur []string, cond iface.Cond, current bool) ([]string, error) {
	icon, ok := emojiIcons[cond.Code]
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

	return []string{
		fmt.Sprintf("%v %v %v", cur[0], "", desc),
		fmt.Sprintf("%v%v %v", cur[1], icon, c.formatTemp(cond)),
	}, nil
}

func (c *emojiConfig) printAstro(w io.Writer, astro iface.Astro) error {
	ew := &errWriter{w: w}
	tr := currentTranslations()
	if hasSunAstro(astro) {
		noon := astro.Sunrise.Add(astro.Sunset.Sub(astro.Sunrise) / 2)
		ew.printf("🌞 %s↗ %s %s↑ %s %s↘ %s\n", tr.Rise, astro.Sunrise.Format(time.Kitchen), tr.SolarNoon, noon.Format(time.Kitchen), tr.Set, astro.Sunset.Format(time.Kitchen))
	}
	if !astro.Moonrise.IsZero() && !astro.Moonset.IsZero() && !astro.Moonrise.Equal(astro.Moonset) {
		ew.printf("🌚 %s↗ %s %s↘ %s\n", tr.Rise, astro.Moonrise.Format(time.Kitchen), tr.Set, astro.Moonset.Format(time.Kitchen))
	}
	return ew.Err()
}

func (c *emojiConfig) renderRow(rowSlots []iface.Cond) ([]string, error) {
	return renderRow(2, rowSlots, func(rows []string, s iface.Cond) ([]string, error) {
		return c.formatCond(rows, s, false)
	})
}

func (c *emojiConfig) printDay(day iface.Day) ([]string, error) {
	selected := selectSlots(day.Slots)
	termWidth, _ := getTerminalWidth()
	perRow := colsPerRow(15, termWidth)
	tr := currentTranslations()
	dayName := formatDateShortDay(day.Date, tr)
	return boxDay(emojiDayBox, dayName, tr, selected[:], perRow, c.renderRow)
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
