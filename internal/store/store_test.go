package store

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"takvim/internal/planner"
)

func open(t *testing.T) (*Store, string) {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.CreateUser(t.Context(), "a@example.com", "x"); err != nil {
		t.Fatal(err)
	}
	u, err := s.UserByEmail(t.Context(), "a@example.com")
	if err != nil {
		t.Fatal(err)
	}
	return s, u.ID
}

// Silinen kategori 30 gün sonra kalkar, sınırda yer açar; ona bağlı öğe ve geri alma bozulmaz.
func TestCleanupRemovesDeletedCategories(t *testing.T) {
	s, user := open(t)
	ctx, now := t.Context(), time.Now()
	var last Category
	for {
		c, err := s.CreateCategory(ctx, user, "x", "red")
		if errors.Is(err, ErrTooMany) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		last = c
	}
	it := planner.Item{ID: "a", Kind: planner.KindTask, Title: "a", CategoryID: last.ID}
	if _, err := s.Add(ctx, user, it); err != nil {
		t.Fatal(err)
	}
	edited, err := s.Update(ctx, user, "a", 0, func(it planner.Item) ([]planner.Item, error) {
		it.Title, it.CategoryID = "b", ""
		return []planner.Item{it}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	it.ID = "bağlı"
	if _, err := s.Add(ctx, user, it); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteCategory(ctx, user, last.ID, now); err != nil {
		t.Fatal(err)
	}

	category := func(id string) string {
		t.Helper()
		it, err := s.Item(ctx, user, id)
		if err != nil {
			t.Fatal(err)
		}
		return it.CategoryID
	}
	if err := s.Cleanup(ctx, now.Add(retention-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateCategory(ctx, user, "x", "red"); !errors.Is(err, ErrTooMany) || category("bağlı") != last.ID {
		t.Fatalf("erken temizlendi: %v", err)
	}
	// Geçmiş de aynı temizlikte silinmesin diye işlemler yeni sayılır.
	if _, err := s.db.Exec("UPDATE history SET created_at = ?", now.Add(retention).Unix()); err != nil {
		t.Fatal(err)
	}
	if err := s.Cleanup(ctx, now.Add(retention+time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := category("bağlı"); got != "" {
		t.Fatalf("silinmiş kategoriye bağlı: %q", got)
	}
	if _, err := s.CreateCategory(ctx, user, "x", "red"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Undo(ctx, user, edited.UndoID); err != nil {
		t.Fatal(err)
	}
	if back, _ := s.Item(ctx, user, "a"); back.Title != "a" || back.CategoryID != "" {
		t.Fatalf("%+v", back)
	}
}

func TestOpenReminded(t *testing.T) {
	s, user := open(t)
	reminders := []planner.Reminder{{Anchor: "start", Minutes: 10}}
	daily := &planner.Recurrence{Freq: "daily", Interval: 1}
	const start = "2026-12-24T10:00"
	if _, err := s.Create(t.Context(), user, []planner.Item{
		{ID: "açık", Kind: planner.KindTask, Start: start, Duration: 60, Reminders: reminders},
		{ID: "seri", Kind: planner.KindTask, Start: start, Duration: 60, Reminders: reminders, Recurrence: daily,
			Occurrences: map[string]planner.Occurrence{"2026-12-24": {DoneAt: 1}}},
		{ID: "bitmiş", Kind: planner.KindTask, Start: start, Duration: 60, Reminders: reminders, DoneAt: 1},
		{ID: "silinmiş", Kind: planner.KindTask, Start: start, Duration: 60, Reminders: reminders, DeletedAt: 1},
		{ID: "hatırlatmasız", Kind: planner.KindTask, Start: start, Duration: 60},
	}); err != nil {
		t.Fatal(err)
	}
	items, err := s.OpenReminded(t.Context(), user)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	if !slices.Equal(ids, []string{"açık", "seri"}) || len(items[1].Reminders) != 1 || items[1].Occurrences["2026-12-24"].DoneAt != 1 {
		t.Fatalf("%+v", items)
	}
}

// Kaydederken her öğe için çalışan sorgular bütün satırları taramaz; büyük aktarım bu yüzden kısa sürer.
func TestSaveUsesIndexes(t *testing.T) {
	s, _ := open(t)
	for query, index := range map[string]string{
		"SELECT coalesce(max(position), 0) + 1 FROM items WHERE user_id = ?":                     "items_position",
		"UPDATE history SET undone = 1 WHERE user_id = ? AND redo = 1 AND undone = 0 AND id > 0": "history_redo",
	} {
		rows, err := s.db.Query("EXPLAIN QUERY PLAN "+query, "u")
		if err != nil {
			t.Fatal(err)
		}
		var plan strings.Builder
		if err := each(rows, func() error {
			var id, parent, unused int
			var detail string
			err := rows.Scan(&id, &parent, &unused, &detail)
			plan.WriteString(detail)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(plan.String(), index) {
			t.Errorf("%s: %s", query, plan.String())
		}
	}
}
