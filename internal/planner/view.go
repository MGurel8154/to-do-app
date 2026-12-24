package planner

import (
	"slices"
	"time"
)

// Entry, istemcinin gösterdiği tek kutucuk veya listedeki tek satırdır.
// Bütün saatler kullanıcının bölgesindedir.
type Entry struct {
	ID         string      `json:"id"`
	Occurrence string      `json:"occurrence"` // serideki gün; tek öğede boş
	Kind       string      `json:"kind"`
	Title      string      `json:"title"`
	Note       string      `json:"note"`
	Priority   int         `json:"priority"`
	CategoryID string      `json:"categoryId"`
	Start      string      `json:"start"`
	Duration   int         `json:"duration"`
	AllDay     bool        `json:"allDay"`
	Deadline   string      `json:"deadline"`
	Done       bool        `json:"done"`
	Overdue    bool        `json:"overdue"`
	Subtasks   []Subtask   `json:"subtasks"`
	Recurrence *Recurrence `json:"recurrence"`
	Reminders  []Reminder  `json:"reminders"`
	Version    int         `json:"version"`
}

// Entries öğeleri [from, to) aralığı için açar. Seriler yalnızca aralıktaki günlerini verir.
func Entries(items []Item, from, to, now time.Time, userTZ string) []Entry {
	entries := []Entry{}
	for _, it := range items {
		if it.Recurrence == nil {
			e := it.entry(userTZ)
			e.Done = it.DoneAt != 0
			e.Overdue = it.overdue(now)
			entries = append(entries, e)
			continue
		}
		through := to.In(location(it.TZ)).AddDate(0, 0, 1).Format(DateLayout)
		for date := range it.Dates(through) {
			o := it.Occurrences[date]
			if o.Cancelled {
				continue
			}
			day := it.Clone()
			day.Start = date + it.Start[10:]
			start := day.StartsAt()
			if it.AllDay {
				start = instant(day.Start, userTZ)
			}
			if !start.Before(to) || !start.Add(time.Duration(it.Duration)*time.Minute).After(from) {
				continue
			}
			day.markSubtasks(o.DoneSubtasks)
			e := day.entry(userTZ)
			e.Occurrence = date
			e.Done = o.DoneAt != 0
			entries = append(entries, e)
		}
	}
	return entries
}

func (it Item) entry(userTZ string) Entry {
	e := Entry{
		ID: it.ID, Kind: it.Kind, Title: it.Title, Note: it.Note, Priority: it.Priority,
		CategoryID: it.CategoryID, Start: it.Start, Duration: it.Duration, AllDay: it.AllDay,
		Deadline: Convert(it.Deadline, it.TZ, userTZ), Subtasks: it.Subtasks,
		Recurrence: it.Recurrence, Reminders: slices.Clone(it.Reminders), Version: it.Version,
	}
	if !it.AllDay {
		e.Start = Convert(it.Start, it.TZ, userTZ)
	}
	for i, r := range e.Reminders {
		e.Reminders[i].At = Convert(r.At, it.TZ, userTZ)
	}
	if e.Subtasks == nil {
		e.Subtasks = []Subtask{}
	}
	if e.Reminders == nil {
		e.Reminders = []Reminder{}
	}
	return e
}

func (it Item) overdue(now time.Time) bool {
	if it.Kind != KindTask || it.DoneAt != 0 {
		return false
	}
	planPassed := it.Start != "" && !it.StartsAt().Add(time.Duration(it.Duration)*time.Minute).After(now)
	return planPassed || it.Deadline != "" && !it.DeadlineAt().After(now)
}
