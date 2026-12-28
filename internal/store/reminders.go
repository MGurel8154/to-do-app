package store

import (
	"context"
	"database/sql"

	"takvim/internal/planner"
)

// addLastItem kullanıcının en son eklediği öğeyi tutar; yeni öğe onun hatırlatmalarıyla gelir.
func addLastItem(_ *Store, tx *sql.Tx) error {
	_, err := tx.Exec(`
		ALTER TABLE users ADD COLUMN last_item TEXT NOT NULL DEFAULT '';
		UPDATE users SET last_item = coalesce((SELECT id FROM items
			WHERE user_id = users.id AND deleted_at = 0 AND ical_uid IS NULL ORDER BY items.rowid DESC LIMIT 1), '')`)
	return err
}

// LastReminders en son eklenen öğenin şu anki hatırlatmalarıdır. Belirli bir ana bağlı olanlar o öğeye özgüdür.
func (s *Store) LastReminders(ctx context.Context, userID string) ([]planner.Reminder, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT anchor, minutes FROM reminders
		WHERE item_id = (SELECT last_item FROM users WHERE id = ?) AND anchor <> 'at' ORDER BY position`, userID)
	if err != nil {
		return nil, err
	}
	list := []planner.Reminder{}
	err = each(rows, func() error {
		var r planner.Reminder
		err := rows.Scan(&r.Anchor, &r.Minutes)
		list = append(list, r)
		return err
	})
	return list, err
}

// ResetReminders sonraki yeni öğenin hatırlatmasız gelmesini sağlar. Var olan öğeler değişmez.
func (s *Store) ResetReminders(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE users SET last_item = '' WHERE id = ?", userID)
	return err
}

const reminded = "user_id = ? AND deleted_at = 0 AND id IN (SELECT item_id FROM reminders)"

// OpenReminded hatırlatması olan tamamlanmamış öğeleri verir. Seri de girer: günleri ayrı ayrı tamamlanır.
func (s *Store) OpenReminded(ctx context.Context, userID string) ([]planner.Item, error) {
	return s.query(ctx, s.db, reminded+" AND done_at = 0", userID)
}

// CountReminded hatırlatması olan öğelerin sayısıdır.
func (s *Store) CountReminded(ctx context.Context, userID string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM items WHERE "+reminded, userID).Scan(&n)
	return n, err
}

// ClearReminders bütün öğelerin hatırlatmalarını kaldırır. Tek işlem olarak geri alınabilir.
func (s *Store) ClearReminders(ctx context.Context, userID string) (Result, error) {
	var result Result
	err := s.tx(ctx, func(tx *sql.Tx) error {
		items, err := s.query(ctx, tx, reminded, userID)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return ErrNotFound
		}
		for i := range items {
			items[i].Reminders = nil
		}
		result, err = s.save(ctx, tx, userID, items)
		return err
	})
	return result, err
}
