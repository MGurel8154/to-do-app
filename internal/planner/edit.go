package planner

import (
	"encoding/json"
	"slices"
	"time"
)

type Scope string

const (
	ScopeThis      Scope = "this"
	ScopeFollowing Scope = "following"
	ScopeAll       Scope = "all"
)

// Patch yalnızca gönderilen alanları değiştirir. Recurrence için null, tekrarı kaldırır.
type Patch struct {
	Kind       *string         `json:"kind"`
	Title      *string         `json:"title"`
	Note       *string         `json:"note"`
	Priority   *int            `json:"priority"`
	CategoryID *string         `json:"categoryId"`
	Start      *string         `json:"start"`
	Duration   *int            `json:"duration"`
	AllDay     *bool           `json:"allDay"`
	Deadline   *string         `json:"deadline"`
	Subtasks   *[]Subtask      `json:"subtasks"`
	Recurrence json.RawMessage `json:"recurrence"`
	Reminders  *[]Reminder     `json:"reminders"`
}

func set[T any](target *T, value *T) {
	if value != nil {
		*target = *value
	}
}

// New, userTZ bölgesindeki kullanıcı için yeni öğe kurar.
func New(p Patch, userTZ string, newID func() string) (Item, error) {
	it := Item{ID: newID(), Kind: KindTask, TZ: userTZ, Reminders: DefaultReminders()}
	if err := it.apply(p, "", userTZ, newID); err != nil {
		return Item{}, err
	}
	return it, it.Normalize()
}

// Edit değişikliği kapsamına göre uygular ve yazılması gereken öğeleri döndürür.
func Edit(it Item, p Patch, scope Scope, date, userTZ string, newID func() string) ([]Item, error) {
	it = it.Clone()
	if it.Recurrence == nil {
		if err := it.apply(p, "", userTZ, newID); err != nil {
			return nil, err
		}
		return []Item{it}, it.Normalize()
	}
	if !it.hasOccurrence(date) {
		return nil, ErrOccurrence
	}
	if scope == ScopeFollowing && it.countBefore(date) == 0 {
		scope = ScopeAll
	}

	switch scope {
	case ScopeAll:
		if err := it.apply(p, date, userTZ, newID); err != nil {
			return nil, err
		}
		return []Item{it}, it.Normalize()

	case ScopeThis:
		if p.Recurrence != nil {
			return nil, ErrRepeatThis
		}
		single := it.detach(date, newID)
		if err := single.apply(p, "", userTZ, newID); err != nil {
			return nil, err
		}
		it.setOccurrence(date, Occurrence{Cancelled: true})
		return []Item{it, single}, single.Normalize()

	case ScopeFollowing:
		next := it.Clone()
		next.ID, next.ICalUID, next.Version = newID(), "", 0
		next.Start = date + it.Start[10:]
		if it.Recurrence.Count > 0 {
			next.Recurrence.Count -= it.countBefore(date)
		}
		for d := range it.Occurrences {
			if d < date {
				delete(next.Occurrences, d)
			} else {
				delete(it.Occurrences, d)
			}
		}
		it.Recurrence.Until, it.Recurrence.Count = shiftDate(date, -1), 0
		if err := next.apply(p, date, userTZ, newID); err != nil {
			return nil, err
		}
		return []Item{it, next}, next.Normalize()
	}
	return nil, ErrInvalid
}

// apply yamayı uygular. date doluysa Start o tekrarın yeni yeridir ve seri aynı miktarda kayar.
func (it *Item) apply(p Patch, date, userTZ string, newID func() string) error {
	set(&it.Kind, p.Kind)
	set(&it.Title, p.Title)
	set(&it.Note, p.Note)
	set(&it.Priority, p.Priority)
	set(&it.CategoryID, p.CategoryID)
	set(&it.Duration, p.Duration)
	set(&it.AllDay, p.AllDay)
	if p.Deadline != nil {
		if *p.Deadline != "" && !validDeadline(*p.Deadline) {
			return ErrInvalid
		}
		it.Deadline = Convert(*p.Deadline, userTZ, it.TZ)
	}
	if p.Subtasks != nil {
		it.Subtasks = slices.Clone(*p.Subtasks)
		for i := range it.Subtasks {
			if it.Subtasks[i].ID == "" {
				it.Subtasks[i].ID = newID()
			}
			if it.Recurrence != nil {
				it.Subtasks[i].Done = false // seride durum tekrar başına tutulur
			}
		}
	}
	if p.Reminders != nil {
		it.Reminders = slices.Clone(*p.Reminders)
		for i, r := range it.Reminders {
			it.Reminders[i].At = Convert(r.At, userTZ, it.TZ)
		}
	}
	if p.Start != nil {
		start := *p.Start
		if start != "" {
			if _, err := time.Parse(LocalLayout, start); err != nil {
				return ErrInvalid
			}
			if !it.AllDay {
				start = Convert(start, userTZ, it.TZ)
			}
		}
		if date != "" && start != "" {
			days := daysBetween(date, start[:10])
			it.shiftSeries(days)
			date = start[:10]
			start = it.Start[:10] + start[10:]
		}
		it.Start = start
	}
	if p.Recurrence != nil {
		return it.setRecurrence(p.Recurrence, date)
	}
	return nil
}

func (it *Item) setRecurrence(raw json.RawMessage, date string) error {
	var next *Recurrence
	if err := json.Unmarshal(raw, &next); err != nil {
		return ErrInvalid
	}
	switch {
	case next == nil && it.Recurrence != nil && date != "":
		// Tekrar kalkınca kullanıcının baktığı gün kalır.
		o := it.Occurrences[date]
		if it.Start != "" {
			it.Start = date + it.Start[10:]
		}
		it.DoneAt = o.DoneAt
		it.markSubtasks(o.DoneSubtasks)
	case next != nil && it.Recurrence == nil && it.Start != "":
		var done []string
		for i := range it.Subtasks {
			if it.Subtasks[i].Done {
				done = append(done, it.Subtasks[i].ID)
				it.Subtasks[i].Done = false
			}
		}
		if it.DoneAt != 0 || done != nil {
			it.setOccurrence(it.Start[:10], Occurrence{DoneAt: it.DoneAt, DoneSubtasks: done})
		}
	}
	it.Recurrence = next
	return nil
}

func (it *Item) shiftSeries(days int) {
	if days == 0 {
		return
	}
	it.Start = shiftDate(it.Start[:10], days) + it.Start[10:]
	r := it.Recurrence
	if r.Until != "" {
		r.Until = shiftDate(r.Until, days)
	}
	for i, d := range r.Weekdays {
		r.Weekdays[i] = ((d+days)%7 + 7) % 7
	}
	moved := make(map[string]Occurrence, len(it.Occurrences))
	for d, o := range it.Occurrences {
		moved[shiftDate(d, days)] = o
	}
	it.Occurrences = moved
}

// detach serinin bir gününü bağımsız öğeye dönüştürür.
func (it Item) detach(date string, newID func() string) Item {
	single := it.Clone()
	o := it.Occurrences[date]
	single.ID, single.ICalUID, single.Version = newID(), "", 0
	single.Start = date + it.Start[10:]
	single.Recurrence, single.Occurrences = nil, nil
	single.DoneAt = o.DoneAt
	single.markSubtasks(o.DoneSubtasks)
	return single
}

func (it *Item) markSubtasks(done []string) {
	for i := range it.Subtasks {
		it.Subtasks[i].Done = slices.Contains(done, it.Subtasks[i].ID)
	}
}

func (it *Item) setOccurrence(date string, o Occurrence) {
	if it.Occurrences == nil {
		it.Occurrences = map[string]Occurrence{}
	}
	it.Occurrences[date] = o
}

// SetDone görevi veya serinin tek gününü tamamlar ya da yeniden açar.
func SetDone(it Item, date string, done bool, now time.Time) ([]Item, error) {
	if it.Kind != KindTask {
		return nil, ErrNotTask
	}
	it = it.Clone()
	var at int64
	if done {
		at = now.Unix()
	}
	if it.Recurrence == nil {
		it.DoneAt = at
		return []Item{it}, nil
	}
	if !it.hasOccurrence(date) {
		return nil, ErrOccurrence
	}
	o := it.Occurrences[date]
	o.DoneAt = at
	it.setOccurrence(date, o)
	return []Item{it}, nil
}

func SetSubtaskDone(it Item, date, subtaskID string, done bool) ([]Item, error) {
	it = it.Clone()
	i := slices.IndexFunc(it.Subtasks, func(s Subtask) bool { return s.ID == subtaskID })
	if i < 0 {
		return nil, ErrInvalid
	}
	if it.Recurrence == nil {
		it.Subtasks[i].Done = done
		return []Item{it}, nil
	}
	if !it.hasOccurrence(date) {
		return nil, ErrOccurrence
	}
	o := it.Occurrences[date]
	o.DoneSubtasks = slices.DeleteFunc(o.DoneSubtasks, func(id string) bool { return id == subtaskID })
	if done {
		o.DoneSubtasks = append(o.DoneSubtasks, subtaskID)
	}
	it.setOccurrence(date, o)
	return []Item{it}, nil
}

func Delete(it Item, scope Scope, date string, now time.Time) ([]Item, error) {
	it = it.Clone()
	if it.Recurrence != nil && scope != ScopeAll {
		if !it.hasOccurrence(date) {
			return nil, ErrOccurrence
		}
		if scope == ScopeThis {
			it.setOccurrence(date, Occurrence{Cancelled: true})
			return []Item{it}, nil
		}
		if scope != ScopeFollowing {
			return nil, ErrInvalid
		}
		if it.countBefore(date) > 0 {
			it.Recurrence.Until, it.Recurrence.Count = shiftDate(date, -1), 0
			return []Item{it}, nil
		}
	}
	it.DeletedAt = now.Unix()
	return []Item{it}, nil
}
