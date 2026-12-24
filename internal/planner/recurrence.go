package planner

import (
	"iter"
	"slices"
	"time"
)

// Recurrence günde en çok bir tekrar üretir; bu yüzden bir tekrarın kimliği tarihidir.
type Recurrence struct {
	Freq     string `json:"freq"` // daily, weekly, monthly
	Interval int    `json:"interval"`
	Weekdays []int  `json:"weekdays"` // yalnızca haftalık; 0 pazartesi
	Until    string `json:"until"`    // DateLayout, bu gün dahil
	Count    int    `json:"count"`    // 0 sınırsız
}

func (r *Recurrence) normalize() error {
	if r.Interval == 0 {
		r.Interval = 1
	}
	if r.Interval < 1 || r.Interval > 999 || r.Count < 0 {
		return ErrInvalid
	}
	if r.Until != "" {
		if _, err := time.Parse(DateLayout, r.Until); err != nil {
			return ErrInvalid
		}
	}
	switch r.Freq {
	case "daily", "monthly":
		r.Weekdays = nil
	case "weekly":
		slices.Sort(r.Weekdays)
		r.Weekdays = slices.Compact(r.Weekdays)
		for _, d := range r.Weekdays {
			if d < 0 || d > 6 {
				return ErrInvalid
			}
		}
	default:
		return ErrInvalid
	}
	return nil
}

func weekday(t time.Time) int { return (int(t.Weekday()) + 6) % 7 }

// Dates, serinin tarihlerini through dahil sırayla üretir. İptal edilenler de sayılır.
func (it Item) Dates(through string) iter.Seq[string] {
	return func(yield func(string) bool) {
		r := it.Recurrence
		start, _ := time.Parse(DateLayout, it.Start[:10])
		end, _ := time.Parse(DateLayout, through)
		if r.Until != "" {
			if until, _ := time.Parse(DateLayout, r.Until); until.Before(end) {
				end = until
			}
		}
		count := 0
		emit := func(t time.Time) bool {
			count++
			return yield(t.Format(DateLayout)) && (r.Count == 0 || count < r.Count)
		}

		switch r.Freq {
		case "daily":
			for t := start; !t.After(end); t = t.AddDate(0, 0, r.Interval) {
				if !emit(t) {
					return
				}
			}
		case "weekly":
			days := r.Weekdays
			if len(days) == 0 {
				days = []int{weekday(start)}
			}
			monday := start.AddDate(0, 0, -weekday(start))
			for week := monday; !week.After(end); week = week.AddDate(0, 0, 7*r.Interval) {
				for _, d := range days {
					t := week.AddDate(0, 0, d)
					if t.Before(start) {
						continue
					}
					if t.After(end) || !emit(t) {
						return
					}
				}
			}
		case "monthly":
			first := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC)
			for month := first; !month.After(end); month = month.AddDate(0, r.Interval, 0) {
				t := month.AddDate(0, 0, start.Day()-1)
				if t.Month() != month.Month() {
					continue // 31 çekmeyen ay atlanır
				}
				if t.After(end) || !emit(t) {
					return
				}
			}
		}
	}
}

func (it Item) hasOccurrence(date string) bool {
	if _, err := time.Parse(DateLayout, date); err != nil || it.Occurrences[date].Cancelled {
		return false
	}
	for d := range it.Dates(date) {
		if d == date {
			return true
		}
	}
	return false
}

func (it Item) countBefore(date string) int {
	n := 0
	for range it.Dates(shiftDate(date, -1)) {
		n++
	}
	return n
}
