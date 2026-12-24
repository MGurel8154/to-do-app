package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// Sürüm 1 veritabanı, yabancı saatli öğesiyle birlikte yükseltilir ve yanında yedeği kalır.
func TestMigrateFromVersion1(t *testing.T) {
	path := filepath.Join(t.TempDir(), "eski.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	const item = `INSERT INTO items VALUES (?, 'u', 'task', 'x', '', 0, NULL, '2026-12-24T22:00', 60, 0, NULL, ?, 0, NULL, 1, 2, NULL, 1, 1, 0)`
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{schema, nil},
		{"INSERT INTO users VALUES ('u', 'a@example.com', 'h', 'Europe/Istanbul', 1)", nil},
		{item, []any{"yerli", "Europe/Istanbul"}},
		{item, []any{"utc", "UTC"}},
		{`INSERT INTO history (user_id, created_at, changes) VALUES ('u', 1, '[{"id":"yerli","before":null,"version":1}]')`, nil},
		{`INSERT INTO history (user_id, created_at, changes) VALUES ('u', 1, '[{"id":"utc","before":{"id":"utc","tz":"UTC"},"version":1}]')`, nil},
		{"PRAGMA user_version = 1", nil},
	} {
		if _, err := db.Exec(q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	for range 2 { // ikinci açılış yeniden yükseltmez
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		for id, want := range map[string]string{"yerli": "2026-12-24T22:00", "utc": "2026-12-25T01:00"} {
			items, err := s.query(context.Background(), s.db, "id = ?", id)
			if err != nil || len(items) != 1 || items[0].Start != want {
				t.Errorf("%s: %+v %v", id, items, err)
			}
		}
		var undone string
		s.db.QueryRow("SELECT group_concat(undone, '') FROM history").Scan(&undone)
		if categories, _ := s.Categories(context.Background(), "u"); len(categories) != len(presets) || undone != "01" {
			t.Errorf("%v %q", categories, undone)
		}
		s.Close()
	}
	if copies, _ := filepath.Glob(path + ".v1-*.yedek"); len(copies) != 1 {
		t.Errorf("yedek: %v", copies)
	}
}
