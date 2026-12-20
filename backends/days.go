package backends

import (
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
