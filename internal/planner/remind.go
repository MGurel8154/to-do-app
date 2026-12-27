package planner

import "time"

// untimedHour, saati olmayan deadline ve tüm gün öğelerinde hatırlatmanın sayıldığı saattir.
const untimedHour = "T09:00"

// Notice zamanı gelmiş tek hatırlatmadır.
type Notice struct {
	Entry  Entry
	Anchor string // "start", "deadline" veya "at"
}

// Due, (after, until] aralığında zamanı gelen hatırlatmaları verir. Tamamlanan ve iptal edilen günler atlanır.
func Due(items []Item, after, until time.Time) []Notice {
	var due []Notice
	for _, it := range items {
		if it.DoneAt != 0 {
			continue
		}
		for _, r := range it.Reminders {
			before := time.Duration(r.Minutes) * time.Minute
			falls := func(at time.Time) bool { return at.After(after) && !at.After(until) }
			add := func(e Entry, ok bool) {
				if ok && !e.Done {
					due = append(due, Notice{e, r.Anchor})
				}
			}
			switch {
			case r.Anchor == "at" && falls(instant(r.At)):
				add(it.nearest(until))
			case r.Anchor == "deadline" && it.Deadline != "" && falls(remindFrom(it.Deadline, false).Add(-before)):
				add(it.nearest(until))
			case r.Anchor == "start" && it.Start != "" && it.Recurrence == nil:
				if falls(remindFrom(it.Start, it.AllDay).Add(-before)) {
					add(it.nearest(until))
				}
			case r.Anchor == "start" && it.Start != "":
				for date := range it.Dates(until.Add(before).In(Zone).Format(DateLayout)) {
					if !it.Occurrences[date].Cancelled && falls(remindFrom(date+it.Start[10:], it.AllDay).Add(-before)) {
						add(it.occurrence(date), true)
					}
				}
			}
		}
	}
	return due
}

func remindFrom(local string, allDay bool) time.Time {
	if allDay || len(local) == len(DateLayout) {
		return instant(local[:10] + untimedHour)
	}
	return instant(local)
}

// EntryOn öğenin istenen gününü verir. Gün artık seride yoksa en yakın günü döner.
func (it Item) EntryOn(occurrence string, now time.Time) (Entry, bool) {
	if it.Recurrence != nil && it.hasOccurrence(occurrence) {
		return it.occurrence(occurrence), true
	}
	return it.nearest(now)
}
