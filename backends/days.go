package backends

import (
	"strings"
	"time"

	"github.com/schachmat/wego/iface"
)

// groupSlotsByDay groups chronologically ordered condition slots into days
// using the calendar date (Year, YearDay) in loc (or each slot's own location
// when loc is nil). It returns at most numdays days, returning nil when
// numdays <= 0 or slots is empty.
func groupSlotsByDay(slots []iface.Cond, numdays int, loc *time.Location) []iface.Day {
	if numdays <= 0 || len(slots) == 0 {
		return nil
	}
	var days []iface.Day
	var cur *iface.Day
	var curYear, curYearDay int

	for _, slot := range slots {
		if loc != nil {
			slot.Time = slot.Time.In(loc)
		}
		y, yd := slot.Time.Year(), slot.Time.YearDay()
		if cur == nil {
			cur = &iface.Day{Date: slot.Time}
			curYear, curYearDay = y, yd
		} else if y != curYear || yd != curYearDay {
			days = append(days, *cur)
			if len(days) >= numdays {
				return days
			}
			cur = &iface.Day{Date: slot.Time}
			curYear, curYearDay = y, yd
		}
		cur.Slots = append(cur.Slots, slot)
	}
	if cur != nil && len(cur.Slots) > 0 && len(days) < numdays {
		days = append(days, *cur)
	}
	return days
}

// WeatherAPI and World Weather Online return local clock times without a date.
type astroTimes struct {
	Sunrise  string `json:"sunrise"`
	Sunset   string `json:"sunset"`
	Moonrise string `json:"moonrise"`
	Moonset  string `json:"moonset"`
}

func (a astroTimes) onDate(date time.Time) iface.Astro {
	return iface.Astro{
		Sunrise:  parseAstroTime(date, a.Sunrise),
		Sunset:   parseAstroTime(date, a.Sunset),
		Moonrise: parseAstroTime(date, a.Moonrise),
		Moonset:  parseAstroTime(date, a.Moonset),
	}
}

func parseAstroTime(date time.Time, raw string) time.Time {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{"03:04 PM", "3:04 PM"} {
		if t, err := time.Parse(layout, s); err == nil {
			return time.Date(date.Year(), date.Month(), date.Day(), t.Hour(), t.Minute(), 0, 0, date.Location())
		}
	}
	return time.Time{}
}
