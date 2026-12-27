package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"takvim/internal/planner"
	"takvim/internal/store"
)

func shift(date string, days int) string {
	t, _ := time.Parse(planner.DateLayout, date)
	return t.AddDate(0, 0, days).Format(planner.DateLayout)
}

func ends(e planner.Entry) string {
	t, _ := time.Parse(planner.LocalLayout, e.Start)
	return t.Add(time.Duration(e.Duration) * time.Minute).Format(planner.LocalLayout)
}

// date "bugün", "yarın", gün adı, 28.12, 28.12.2026 ve 2026-12-28 yazımlarını tanır. Boş, bugündür.
func (a *App) date(text string) (string, error) {
	today := a.today()
	word := strings.NewReplacer("ü", "u", "ı", "i", "ş", "s", "ç", "c", "İ", "i").Replace(strings.ToLower(text))
	switch word {
	case "", "bugun":
		return today, nil
	case "yarin":
		return shift(today, 1), nil
	}
	now, _ := time.Parse(planner.DateLayout, today)
	names := []string{"pazar", "pazartesi", "sali", "carsamba", "persembe", "cuma", "cumartesi"}
	if day := slices.Index(names, word); day >= 0 {
		// Bugünün adı bir sonraki haftayı gösterir; bugün için "bugün" yazılır.
		return shift(today, (day-int(now.Weekday())+6)%7+1), nil
	}
	word = strings.ReplaceAll(word, "/", ".")
	for _, layout := range []string{planner.DateLayout, "2.1.2006"} {
		if t, err := time.Parse(layout, word); err == nil {
			return t.Format(planner.DateLayout), nil
		}
	}
	if t, err := time.Parse("2.1.2006", fmt.Sprintf("%s.%d", word, now.Year())); err == nil {
		if t.Before(now) { // yılsız ve geçmiş tarih gelecek yıldır
			t = t.AddDate(1, 0, 0)
		}
		return t.Format(planner.DateLayout), nil
	}
	return "", errors.New("tarih anlaşılmadı; örnekler: yarın, cuma, 28.12, 2026-12-28")
}

func (a *App) dayName(date string) string {
	name := planner.DayName(date)
	switch date {
	case a.today():
		return "Bugün, " + name
	case shift(a.today(), 1):
		return "Yarın, " + name
	}
	return name
}

func (a *App) print(n int, e planner.Entry, categories []store.Category, withDay bool) {
	when := ""
	switch {
	case e.Start == "":
	case e.AllDay:
		when = "tüm gün"
	default:
		when = e.Start[11:] + "–" + ends(e)[11:]
	}
	if withDay && e.Start != "" {
		when = planner.DayName(e.Start[:10]) + " " + when
	}
	mark := " "
	if e.Done {
		mark = "✓"
	}
	line := fmt.Sprintf("%3d %s ", n, mark)
	if when != "" {
		line += when + "  "
	}
	line += clean(e.Title)
	if e.Deadline != "" {
		line += " (deadline: " + strings.TrimSpace(planner.DayName(e.Deadline[:10])+" "+strings.TrimPrefix(e.Deadline[10:], "T")) + ")"
	}
	if i := slices.IndexFunc(categories, func(c store.Category) bool { return c.ID == e.CategoryID }); i >= 0 {
		line += " [" + clean(categories[i].Name) + "]"
	}
	if e.Recurrence != nil {
		line += " ↻"
	}
	fmt.Fprintln(a.Out, line)
}
