package server

import (
	"fmt"
	"testing"
	"time"

	"takvim/internal/planner"
)

func TestNewItemTakesLastReminders(t *testing.T) {
	h, _ := setup(t)
	c := signIn(t, h, "a@example.com")
	reminders := func(id string) string {
		t.Helper()
		var e planner.Entry
		c.must("GET", "/api/items/"+id, "", &e)
		return fmt.Sprint(e.Reminders)
	}
	add := func(extra string) created {
		t.Helper()
		var made created
		c.must("POST", "/api/items", `{"title":"x","start":"2026-12-24T10:00"`+extra+`}`, &made)
		return made
	}
	if got := reminders(add("").ID); got != "[]" {
		t.Fatalf("ilk öğe hatırlatmasız gelmeli: %s", got)
	}
	add(`,"reminders":[{"anchor":"start","minutes":10},{"anchor":"at","at":"2026-12-24T09:00"}]`)
	next := add("")
	if got := reminders(next.ID); got != "[{start 10 }]" {
		t.Fatalf("son öğeninki gelmeli, belirli an gelmemeli: %s", got)
	}
	// Son öğe sonradan düzenlenirse yeni hali geçerlidir; açıkça boş gönderilen boş kalır.
	c.must("PATCH", "/api/items/"+next.ID, `{"scope":"all","changes":{"reminders":[{"anchor":"start","minutes":5}]}}`, nil)
	if got := reminders(add("").ID); got != "[{start 5 }]" {
		t.Fatalf("%s", got)
	}
	if code := c.do("POST", "/api/reminders/reset", "", nil); code != 204 {
		t.Fatal(code)
	}
	if got := reminders(add("").ID); got != "[]" {
		t.Fatalf("sıfırlanmadı: %s", got)
	}

	var count struct{ Items int }
	c.must("GET", "/api/reminders", "", &count)
	var cleared created
	c.must("DELETE", "/api/reminders", "", &cleared)
	if count.Items != 3 || len(cleared.Versions) != 3 || reminders(next.ID) != "[]" {
		t.Fatalf("%d öğe, %+v", count.Items, cleared)
	}
	c.must("POST", fmt.Sprintf("/api/undo/%d", cleared.UndoID), "", nil)
	if got := reminders(next.ID); got != "[{start 5 }]" {
		t.Fatalf("geri alınmadı: %s", got)
	}
}

// Çok öğeli hesapta geri alma, kaldırmadan kat kat uzun sürmez. Süreler oranlanır; makinenin hızı sonucu değiştirmez.
func TestClearRemindersOnLargeAccount(t *testing.T) {
	h, st := setup(t)
	c := signIn(t, h, "a@example.com")
	user, _ := st.UserByEmail(t.Context(), "a@example.com")
	items := make([]planner.Item, 1500)
	for i := range items {
		items[i] = planner.Item{ID: fmt.Sprint("i", i), Kind: "task", Title: "x", Duration: 60, Reminders: []planner.Reminder{{Anchor: "start", Minutes: 5}}}
	}
	if _, err := st.Create(t.Context(), user.ID, items); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	var cleared created
	c.must("DELETE", "/api/reminders", "", &cleared)
	middle := time.Now()
	c.must("POST", fmt.Sprintf("/api/undo/%d", cleared.UndoID), "", nil)
	if clear, undo := middle.Sub(began), time.Since(middle); undo > 4*clear {
		t.Errorf("kaldırma %v, geri alma %v", clear, undo)
	}
}
