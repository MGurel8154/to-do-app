package planner

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// Day, verilen günün başı ve sonudur.
func Day(now time.Time) (from, to time.Time) {
	y, m, d := now.In(Zone).Date()
	from = time.Date(y, m, d, 0, 0, 0, 0, Zone)
	return from, from.AddDate(0, 0, 1)
}

// Upcoming bitmemiş her şeyi verir: açık görevler (geciken ve saatsizler dahil) ve henüz bitmemiş etkinlikler.
// Seri, yapılmamış ilk günüyle bir kez geçer.
func Upcoming(items []Item, now time.Time) []Entry {
	ahead := func(e Entry) bool {
		return !e.Done && (e.Kind == "task" || instant(e.Start).Add(time.Duration(e.Duration)*time.Minute).After(now))
	}
	today := now.In(Zone).Format(DateLayout)
	entries := []Entry{}
	for _, it := range items {
		if it.Recurrence == nil {
			if e, _ := it.nearest(now); ahead(e) {
				entries = append(entries, e)
			}
			continue
		}
		for date := range it.Dates(shiftDate(today, horizon)) {
			if date < today || it.Occurrences[date].Cancelled {
				continue
			}
			if e := it.occurrence(date); ahead(e) {
				entries = append(entries, e)
				break
			}
		}
	}
	return entries
}

// horizon serinin sıradaki gününün en çok kaç gün ileride aranacağıdır.
const horizon = 5 * 366

// Planned verilen güne düşen planlı öğeleri verir; başka güne planlanmış ama o gün teslim edilecekler de girer.
func Planned(items []Item, day, now time.Time) []Entry {
	from, to := Day(day)
	return slices.DeleteFunc(Entries(items, from, to, now), func(e Entry) bool {
		if e.Start == "" {
			return true
		}
		start := instant(e.Start)
		overlaps := start.Before(to) && start.Add(time.Duration(e.Duration)*time.Minute).After(from)
		return !overlaps && !strings.HasPrefix(e.Deadline, from.Format(DateLayout))
	})
}

const maxResults = 50

// fold aramada büyük/küçük harfi ve Türkçe işaretleri yok sayar: "dis" yazınca "Diş" bulunur.
var folder = strings.NewReplacer("İ", "i", "I", "i", "ı", "i", "Ş", "s", "ş", "s", "Ğ", "g", "ğ", "g",
	"Ü", "u", "ü", "u", "Ö", "o", "ö", "o", "Ç", "c", "ç", "c", "Â", "a", "â", "a", "Î", "i", "î", "i")

func fold(s string) string { return strings.ToLower(folder.Replace(s)) }

// Search bütün kelimeleri başlık, not ve alt görevlerde arar. Seri, sıradaki günüyle tek sonuçtur.
func Search(items []Item, query string, now time.Time) []Entry {
	words := strings.Fields(fold(query))
	if len(words) == 0 {
		return []Entry{}
	}
	contains := func(text string) bool {
		return !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) })
	}
	type hit struct {
		entry    Entry
		inTitle  bool
		distance time.Duration
	}
	hits := []hit{}
	for _, it := range items {
		title := fold(it.Title)
		text := title + "\n" + fold(it.Note)
		for _, s := range it.Subtasks {
			text += "\n" + fold(s.Title)
		}
		if !contains(text) {
			continue
		}
		e, ok := it.nearest(now)
		if !ok {
			continue
		}
		h := hit{entry: e, inTitle: contains(title)}
		if e.Start != "" {
			h.distance = instant(e.Start).Sub(now).Abs()
		}
		hits = append(hits, h)
	}
	rank := func(b bool) int {
		if b {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(hits, func(a, b hit) int {
		return cmp.Or(rank(a.inTitle)-rank(b.inTitle), rank(!a.entry.Done)-rank(!b.entry.Done), cmp.Compare(a.distance, b.distance))
	})
	entries := []Entry{}
	for _, h := range hits[:min(len(hits), maxResults)] {
		entries = append(entries, h.entry)
	}
	return entries
}

// nearest tek öğenin kendisini, serinin ise bugün veya sonraki ilk gününü verir; seri bittiyse son gününü.
func (it Item) nearest(now time.Time) (Entry, bool) {
	if it.Recurrence == nil {
		e := it.entry()
		e.Done, e.Overdue = it.DoneAt != 0, it.overdue(now)
		return e, true
	}
	today := now.In(Zone).Format(DateLayout)
	found := ""
	for date := range it.Dates(shiftDate(today, horizon)) {
		if it.Occurrences[date].Cancelled {
			continue
		}
		found = date
		if date >= today {
			break
		}
	}
	if found == "" {
		return Entry{}, false
	}
	return it.occurrence(found), true
}
