package frontends

import (
	"flag"
	"fmt"
	"io"
	"strings"

	runewidth "github.com/mattn/go-runewidth"
	"github.com/schachmat/wego/iface"
)

type mdConfig struct {
	coords bool
	unit   iface.UnitSystem
}

func mdCell(s string, width int) string {
	escaped := strings.ReplaceAll(s, "|", `\|`)
	padded := padPlain(escaped, width)
	if strings.HasSuffix(padded, `\`) && !strings.HasSuffix(padded, `\\`) {
		padded = padded[:len(padded)-1] + " "
	}
	return padded
}

func (c *mdConfig) formatTemp(cond iface.Cond) string {
	return fmtTempPlain(cond, c.unit)
}

func (c *mdConfig) formatWind(cond iface.Cond) string {
	return fmtWind(cond, c.unit, false)
}

func (c *mdConfig) formatVisibility(cond iface.Cond) string {
	return fmtVisibility(cond, c.unit)
}

func (c *mdConfig) formatRain(cond iface.Cond) string {
	return fmtRain(cond, c.unit, " ")
}

func (c *mdConfig) formatCond(cond iface.Cond, current bool) ([]string, string, error) {
	icon, ok := emojiIcons[cond.Code]
	if !ok {
		return nil, "", fmt.Errorf("markdown-frontend: unknown weather code %d", cond.Code)
	}

	desc := cond.Desc
	if !current {
		desc = runewidth.Truncate(runewidth.FillRight(desc, 25), 25, "…")
	}

	contentStrings := []string{
		desc,
		c.formatTemp(cond),
		c.formatWind(cond),
		c.formatVisibility(cond),
		c.formatRain(cond),
	}
	return contentStrings, icon, nil
}

func (c *mdConfig) printDay(day iface.Day) ([]string, error) {
	rows := make([]string, 5)
	for i := range rows {
		rows[i] = "|"
	}

	cols := selectSlots(day.Slots)
	for _, s := range cols {
		contentStrings, icon, err := c.formatCond(s, false)
		if err != nil {
			return nil, err
		}

		rows[0] += mdCell(fmt.Sprintf(" %s ", contentStrings[0]), 25) + "|"
		rows[1] += mdCell(fmt.Sprintf(" %s %s ", icon, contentStrings[1]), 25) + "|"
		rows[2] += mdCell(fmt.Sprintf(" 🌬️ %s ", contentStrings[2]), 25) + "|"
		rows[3] += mdCell(fmt.Sprintf(" 👁️ %s ", contentStrings[3]), 25) + "|"
		rows[4] += mdCell(fmt.Sprintf(" 💦  %s ", contentStrings[4]), 26) + "|"
	}
	tr := currentTranslations()
	dateFmt := formatDateMD(day.Date, tr)
	header := []string{"\n### " + tr.ForecastFor + " " + dateFmt + "\n"}
	if astroLine := formatSunAstroMarkdown(day.Astronomy); astroLine != "" {
		header = append(header, astroLine+"\n")
	}
	header = append(header,
		fmt.Sprintf("|%s|%s|%s|%s|",
			mdCell(" "+tr.Morning+" ", 25),
			mdCell(" "+tr.Noon+" ", 25),
			mdCell(" "+tr.Evening+" ", 25),
			mdCell(" "+tr.Night+" ", 25)),
		fmt.Sprintf("| %s | %s | %s | %s |",
			strings.Repeat("-", 23),
			strings.Repeat("-", 23),
			strings.Repeat("-", 23),
			strings.Repeat("-", 23)))
	return append(header, rows...), nil
}

func (c *mdConfig) Setup() {
	flag.BoolVar(&c.coords, "md-coords", false, "md-frontend: Show geo coordinates")
}

func (c *mdConfig) Render(w io.Writer, r iface.Data, unitSystem iface.UnitSystem) error {
	c.unit = unitSystem
	tr := currentTranslations()
	ew := newErrWriter(w, true)
	ew.printf("## %s %s%s\n\n", tr.WeatherFor, r.Location, fmtGeo(r.GeoLoc, c.coords))

	contentStrings, icon, err := c.formatCond(r.Current, true)
	if err != nil {
		return err
	}

	ew.println(" " + padPlain(contentStrings[0], 25))
	ew.println(" " + padPlain(fmt.Sprintf("%s %s", icon, contentStrings[1]), 25))
	ew.println(" " + padPlain(fmt.Sprintf("🌬️ %s", contentStrings[2]), 25))
	ew.println(" " + padPlain(fmt.Sprintf("👁️ %s", contentStrings[3]), 25))
	ew.println(" " + padPlain(fmt.Sprintf("💧 %s", contentStrings[4]), 25))

	if len(r.Alerts) > 0 {
		ew.println()
		for _, a := range r.Alerts {
			ew.println(formatAlertMarkdown(a))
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
	iface.AllFrontends["markdown"] = &mdConfig{}
}
