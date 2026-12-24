package planner

import (
	"slices"
	"time"
)

// Entry, istemcinin gösterdiği tek kutucuk veya listedeki tek satırdır.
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
	Position   float64     `json:"position"`
	Version    int         `json:"version"`
}

// Entries öğeleri [from, to) aralığı için açar. Seriler yalnızca aralıktaki günlerini verir.
func Entries(items []Item, from, to, now time.Time) []Entry {
	entries := []Entry{}
	for _, it := range items {
		if it.Recurrence == nil {
			e := it.entry()
			e.Done = it.DoneAt != 0
			e.Overdue = it.overdue(now)
			entries = append(entries, e)
			continue
		}
		through := to.In(Zone).AddDate(0, 0, 1).Format(DateLayout)
		for date := range it.Dates(through) {
			o := it.Occurrences[date]
			if o.Cancelled {
				continue
			}
			start := instant(date + it.Start[10:])
			if !start.Before(to) || !start.Add(time.Duration(it.Duration)*time.Minute).After(from) {
				continue
			}
			entries = append(entries, it.occurrence(date))
		}
	}
	return entries
}

// occurrence serinin tek gününü verir.
func (it Item) occurrence(date string) Entry {
	o := it.Occurrences[date]
	day := it.Clone()
	day.Start = date + it.Start[10:]
	day.markSubtasks(o.DoneSubtasks)
	e := day.entry()
	e.Occurrence, e.Done = date, o.DoneAt != 0
	return e
}

func (it Item) entry() Entry {
	e := Entry{
		ID: it.ID, Kind: it.Kind, Title: it.Title, Note: it.Note, Priority: it.Priority,
		CategoryID: it.CategoryID, Start: it.Start, Duration: it.Duration, AllDay: it.AllDay,
		Deadline: it.Deadline, Subtasks: it.Subtasks,
		Recurrence: it.Recurrence, Reminders: slices.Clone(it.Reminders), Version: it.Version, Position: it.Position,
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
