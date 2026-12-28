package store

import (
	"errors"
	"path/filepath"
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
