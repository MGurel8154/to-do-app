package planner

import (
	"slices"
	"testing"
	"time"
)

func TestDue(t *testing.T) {
	hourBefore := []Reminder{{Anchor: "start", Minutes: 60}}
	dayBefore := []Reminder{{Anchor: "deadline", Minutes: 24 * 60}}
	daily := &Recurrence{Freq: "daily", Interval: 1}
	for _, c := range []struct {
		name string
		item Item
		at   string // hatırlatmanın beklendiği an; boşsa hiç gelmemeli
		day  string // seride beklenen gün
	}{
		{"plandan önce", Item{Start: "2026-12-28T14:00", Reminders: hourBefore}, "2026-12-28T13:00", ""},
		{"gece yarısını aşar", Item{Start: "2026-12-28T00:30", Reminders: hourBefore}, "2026-12-27T23:30", ""},
		{"tüm gün 09:00'dan sayılır", Item{Start: "2026-12-28T00:00", AllDay: true, Reminders: hourBefore}, "2026-12-28T08:00", ""},
		{"saatli deadline", Item{Deadline: "2026-12-29T17:00", Reminders: dayBefore}, "2026-12-28T17:00", ""},
		{"saatsiz deadline 09:00'da", Item{Deadline: "2026-12-29", Reminders: dayBefore}, "2026-12-28T09:00", ""},
		{"belirli an", Item{Reminders: []Reminder{{Anchor: "at", At: "2026-12-28T11:11"}}}, "2026-12-28T11:11", ""},
		{"seri", Item{Start: "2026-12-01T14:00", Recurrence: daily, Reminders: []Reminder{{Anchor: "start", Minutes: 2 * 24 * 60}},
			Occurrences: map[string]Occurrence{"2026-12-29": {DoneAt: 1}, "2026-12-31": {Cancelled: true}}}, "2026-12-28T14:00", "2026-12-30"},
		{"tamamlanmış", Item{Start: "2026-12-28T14:00", DoneAt: 1, Reminders: hourBefore}, "", ""},
		{"saatsiz görevde plan hatırlatması", Item{Reminders: hourBefore}, "", ""},
	} {
		// Dakika dakika ilerleyince her hatırlatma tam bir kez ve tam zamanında çıkar.
		var got []string
		end := instant("2026-12-29T00:00")
		for now := instant("2026-12-27T20:00"); now.Before(end); now = now.Add(time.Minute) {
			for _, n := range Due([]Item{c.item}, now.Add(-time.Minute), now) {
				got = append(got, now.Format(LocalLayout)+"/"+n.Entry.Occurrence)
			}
		}
		var want []string
		if c.at != "" {
			want = []string{c.at + "/" + c.day}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, beklenen %v", c.name, got, want)
		}
	}
}
