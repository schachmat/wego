package backends

import (
	"testing"
	"time"

	"github.com/schachmat/wego/iface"
)

func TestGroupSlotsByDay(t *testing.T) {
	loc := time.FixedZone("UTC+2", 2*3600)
	slots := []iface.Cond{
		{Time: time.Date(2026, 6, 1, 21, 0, 0, 0, time.UTC)}, // 23:00 UTC+2 -> June 1
		{Time: time.Date(2026, 6, 1, 23, 0, 0, 0, time.UTC)}, // 01:00 UTC+2 -> June 2
		{Time: time.Date(2026, 6, 2, 10, 0, 0, 0, time.UTC)}, // 12:00 UTC+2 -> June 2
		{Time: time.Date(2026, 6, 2, 23, 0, 0, 0, time.UTC)}, // 01:00 UTC+2 -> June 3
	}

	if got := groupSlotsByDay(slots, 0, loc); got != nil {
		t.Errorf("numdays=0: got %v, want nil", got)
	}
	if got := groupSlotsByDay(slots, -1, loc); got != nil {
		t.Errorf("numdays=-1: got %v, want nil", got)
	}
	if got := groupSlotsByDay(nil, 3, loc); got != nil {
		t.Errorf("empty slots: got %v, want nil", got)
	}

	all := groupSlotsByDay(slots, 5, loc)
	if len(all) != 3 {
		t.Fatalf("got %d days, want 3", len(all))
	}
	if all[0].Date.Format("2006-01-02") != "2026-06-01" || len(all[0].Slots) != 1 {
		t.Errorf("day 0: %v (%d slots)", all[0].Date, len(all[0].Slots))
	}
	if all[1].Date.Format("2006-01-02") != "2026-06-02" || len(all[1].Slots) != 2 {
		t.Errorf("day 1: %v (%d slots)", all[1].Date, len(all[1].Slots))
	}
	if all[2].Date.Format("2006-01-02") != "2026-06-03" || len(all[2].Slots) != 1 {
		t.Errorf("day 2: %v (%d slots)", all[2].Date, len(all[2].Slots))
	}

	capped := groupSlotsByDay(slots, 2, loc)
	if len(capped) != 2 {
		t.Fatalf("capped: got %d days, want 2", len(capped))
	}
}
