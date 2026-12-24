// Package planner, veritabanından ve HTTP'den bağımsız takvim kurallarını içerir.
package planner

import (
	"maps"
	"slices"
	"strings"
	"time"
)

const (
	DateLayout  = "2006-01-02"
	LocalLayout = "2006-01-02T15:04"

	KindTask  = "task"
	KindEvent = "event"

	DefaultDuration = 60
	maxDuration     = 60 * 24 * 60
)

// Error, istemcinin metne çevirdiği sabit bir hata kodudur.
type Error string

func (e Error) Error() string { return string(e) }

const (
	ErrTitle          = Error("title_required")
	ErrInvalid        = Error("invalid_field")
	ErrDuration       = Error("invalid_duration")
	ErrEventStart     = Error("event_needs_start")
	ErrRepeatStart    = Error("repeat_needs_start")
	ErrRepeatDeadline = Error("repeat_with_deadline")
	ErrRepeatThis     = Error("repeat_change_needs_wider_scope")
	ErrOccurrence     = Error("occurrence_not_found")
	ErrNotTask        = Error("not_a_task")
)

// Item bir görev veya etkinliktir. Saatler, TZ bölgesindeki duvar saatidir;
// böylece "her salı 10:00" yaz saati değişince de 10:00 kalır.
type Item struct {
	ID         string      `json:"id"`
	Kind       string      `json:"kind"`
	Title      string      `json:"title"`
	Note       string      `json:"note"`
	Priority   int         `json:"priority"` // 0 yok, 1 düşük, 2 orta, 3 yüksek
	CategoryID string      `json:"categoryId"`
	Start      string      `json:"start"`    // LocalLayout; boşsa öğe saatsizdir
	Duration   int         `json:"duration"` // dakika
	AllDay     bool        `json:"allDay"`
	Deadline   string      `json:"deadline"` // DateLayout veya LocalLayout
	TZ         string      `json:"tz"`
	DoneAt     int64       `json:"doneAt"`
	Subtasks   []Subtask   `json:"subtasks"`
	Recurrence *Recurrence `json:"recurrence"`
	Reminders  []Reminder  `json:"reminders"`
	// Occurrences, tekrarların tek tek değişen durumunu tarih anahtarıyla tutar.
	Occurrences map[string]Occurrence `json:"occurrences"`
	ICalUID     string                `json:"icalUid"`
	Version     int                   `json:"version"`
	DeletedAt   int64                 `json:"deletedAt"`
}

type Subtask struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

type Occurrence struct {
	Cancelled    bool     `json:"cancelled"`
	DoneAt       int64    `json:"doneAt"`
	DoneSubtasks []string `json:"doneSubtasks"`
}

// Reminder.Anchor: "start" ve "deadline" için Minutes önce, "at" için At anında.
type Reminder struct {
	Anchor  string `json:"anchor"`
	Minutes int    `json:"minutes"`
	At      string `json:"at"`
}

func DefaultReminders() []Reminder {
	return []Reminder{
		{Anchor: "start", Minutes: 60},
		{Anchor: "deadline", Minutes: 2 * 24 * 60},
		{Anchor: "deadline", Minutes: 24 * 60},
	}
}

func (it Item) Clone() Item {
	it.Subtasks = slices.Clone(it.Subtasks)
	it.Reminders = slices.Clone(it.Reminders)
	if it.Recurrence != nil {
		r := *it.Recurrence
		r.Weekdays = slices.Clone(r.Weekdays)
		it.Recurrence = &r
	}
	it.Occurrences = maps.Clone(it.Occurrences)
	for key, o := range it.Occurrences {
		o.DoneSubtasks = slices.Clone(o.DoneSubtasks)
		it.Occurrences[key] = o
	}
	return it
}

// Normalize alanları tutarlı hale getirir ve geçersiz öğeyi reddeder.
func (it *Item) Normalize() error {
	it.Title = strings.TrimSpace(it.Title)
	if it.Title == "" {
		return ErrTitle
	}
	if len(it.Title) > 1000 || len(it.Note) > 50_000 || len(it.Subtasks) > 200 || len(it.Reminders) > 20 {
		return ErrInvalid
	}
	if it.Kind != KindTask && it.Kind != KindEvent || it.Priority < 0 || it.Priority > 3 {
		return ErrInvalid
	}
	if _, err := time.LoadLocation(it.TZ); err != nil || it.TZ == "" {
		return ErrInvalid
	}
	if it.Duration == 0 {
		it.Duration = DefaultDuration
	}
	if it.Duration < 5 || it.Duration > maxDuration {
		return ErrDuration
	}
	if it.Start == "" {
		it.AllDay = false
	} else {
		if _, err := time.Parse(LocalLayout, it.Start); err != nil {
			return ErrInvalid
		}
		if it.AllDay {
			it.Start = it.Start[:10] + "T00:00"
			it.Duration = max(1, (it.Duration+1439)/1440) * 1440
		}
	}
	if it.Kind == KindEvent {
		if it.Start == "" {
			return ErrEventStart
		}
		it.Deadline, it.DoneAt = "", 0
	}
	if it.Deadline != "" && !validDeadline(it.Deadline) {
		return ErrInvalid
	}
	for i := range it.Subtasks {
		it.Subtasks[i].Title = strings.TrimSpace(it.Subtasks[i].Title)
		if it.Subtasks[i].Title == "" || it.Subtasks[i].ID == "" {
			return ErrInvalid
		}
	}
	for _, r := range it.Reminders {
		switch r.Anchor {
		case "start", "deadline":
			if r.Minutes < 0 || r.Minutes > 366*24*60 {
				return ErrInvalid
			}
		case "at":
			if _, err := time.Parse(LocalLayout, r.At); err != nil {
				return ErrInvalid
			}
		default:
			return ErrInvalid
		}
	}
	if it.Recurrence == nil {
		it.Occurrences = nil
		return nil
	}
	if it.Start == "" {
		return ErrRepeatStart
	}
	if it.Deadline != "" {
		return ErrRepeatDeadline
	}
	it.DoneAt = 0
	return it.Recurrence.normalize()
}

func validDeadline(s string) bool {
	_, dateErr := time.Parse(DateLayout, s)
	_, localErr := time.Parse(LocalLayout, s)
	return dateErr == nil || localErr == nil
}

// Convert duvar saatini bir bölgeden diğerine çevirir. Yalnız tarih olan değerler değişmez.
func Convert(local, fromTZ, toTZ string) string {
	if fromTZ == toTZ || len(local) != len(LocalLayout) {
		return local
	}
	return instant(local, fromTZ).In(location(toTZ)).Format(LocalLayout)
}

func location(tz string) *time.Location {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.UTC
	}
	return loc
}

func instant(local, tz string) time.Time {
	t, _ := time.ParseInLocation(LocalLayout, local, location(tz))
	return t
}

// StartsAt saatli öğenin (seride ilk günün) gerçek zamandaki başlangıcıdır.
func (it Item) StartsAt() time.Time { return instant(it.Start, it.TZ) }

// DeadlineAt teslim anıdır. Saatsiz deadline gün sonunda dolar.
func (it Item) DeadlineAt() time.Time {
	if len(it.Deadline) == len(DateLayout) {
		return instant(shiftDate(it.Deadline, 1)+"T00:00", it.TZ)
	}
	return instant(it.Deadline, it.TZ)
}

func shiftDate(date string, days int) string {
	t, _ := time.Parse(DateLayout, date)
	return t.AddDate(0, 0, days).Format(DateLayout)
}

func daysBetween(from, to string) int {
	a, _ := time.Parse(DateLayout, from)
	b, _ := time.Parse(DateLayout, to)
	return int(b.Sub(a).Hours() / 24)
}
