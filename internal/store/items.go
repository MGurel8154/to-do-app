package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"takvim/internal/planner"
)

// change geçmişteki tek öğedir. Before nil ise öğe bu işlemde oluşturulmuştur.
type change struct {
	ID      string        `json:"id"`
	Before  *planner.Item `json:"before"`
	Version int           `json:"version"`
}

// Result istemcinin geri alma ve sürüm takibi için ihtiyaç duyduğu bilgidir.
type Result struct {
	UndoID   int64          `json:"undoId"`
	Versions map[string]int `json:"versions"`
}

const itemColumns = `id, kind, title, note, priority, coalesce(category_id, ''), coalesce(start, ''), duration,
	all_day, coalesce(deadline, ''), tz, done_at, coalesce(ical_uid, ''), version, deleted_at`

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// Visible, [from, to) aralığını ve kenar listesini göstermek için gereken öğeleri getirir.
// Tüm gün öğeleri bölgeye bağlı olmadığından sınırlar bir gün geniş tutulur.
func (s *Store) Visible(ctx context.Context, userID string, from, to, now time.Time) ([]planner.Item, error) {
	const day = 24 * 60 * 60
	return s.query(ctx, s.db, `user_id = ?1 AND deleted_at = 0 AND (
		start_utc < ?3 AND (end_utc > ?2 OR id IN (SELECT item_id FROM recurrences))
		OR deadline_utc BETWEEN ?2 AND ?3
		OR kind = 'task' AND done_at = 0 AND (start IS NULL OR start_utc < ?4 OR deadline_utc < ?4)
		OR start IS NULL AND done_at > ?4 - 7 * 86400
	)`, userID, from.Unix()-day, to.Unix()+day, now.Unix())
}

func (s *Store) query(ctx context.Context, q queryer, where string, args ...any) ([]planner.Item, error) {
	rows, err := q.QueryContext(ctx, "SELECT "+itemColumns+" FROM items WHERE "+where+" ORDER BY priority DESC, updated_at, id", args...)
	if err != nil {
		return nil, err
	}
	var items []planner.Item
	index := map[string]int{}
	ids := []string{}
	err = each(rows, func() error {
		var it planner.Item
		err := rows.Scan(&it.ID, &it.Kind, &it.Title, &it.Note, &it.Priority, &it.CategoryID, &it.Start, &it.Duration,
			&it.AllDay, &it.Deadline, &it.TZ, &it.DoneAt, &it.ICalUID, &it.Version, &it.DeletedAt)
		index[it.ID] = len(items)
		ids = append(ids, it.ID)
		items = append(items, it)
		return err
	})
	if err != nil || len(items) == 0 {
		return items, err
	}

	idList, _ := json.Marshal(ids)
	const in = " WHERE item_id IN (SELECT value FROM json_each(?)) "
	children := []struct {
		sql  string
		scan func(*sql.Rows) error
	}{
		{"SELECT item_id, id, title, done FROM subtasks" + in + "ORDER BY position", func(r *sql.Rows) error {
			var id string
			var v planner.Subtask
			err := r.Scan(&id, &v.ID, &v.Title, &v.Done)
			it := &items[index[id]]
			it.Subtasks = append(it.Subtasks, v)
			return err
		}},
		{"SELECT item_id, anchor, minutes, at FROM reminders" + in + "ORDER BY position", func(r *sql.Rows) error {
			var id string
			var v planner.Reminder
			err := r.Scan(&id, &v.Anchor, &v.Minutes, &v.At)
			it := &items[index[id]]
			it.Reminders = append(it.Reminders, v)
			return err
		}},
		{"SELECT item_id, freq, interval, weekdays, until, count FROM recurrences" + in, func(r *sql.Rows) error {
			var id, weekdays string
			var v planner.Recurrence
			if err := r.Scan(&id, &v.Freq, &v.Interval, &weekdays, &v.Until, &v.Count); err != nil {
				return err
			}
			items[index[id]].Recurrence = &v
			return json.Unmarshal([]byte(weekdays), &v.Weekdays)
		}},
		{"SELECT item_id, date, cancelled, done_at, done_subtasks FROM occurrences" + in, func(r *sql.Rows) error {
			var id, date, subtasks string
			var v planner.Occurrence
			if err := r.Scan(&id, &date, &v.Cancelled, &v.DoneAt, &subtasks); err != nil {
				return err
			}
			if err := json.Unmarshal([]byte(subtasks), &v.DoneSubtasks); err != nil {
				return err
			}
			it := &items[index[id]]
			if it.Occurrences == nil {
				it.Occurrences = map[string]planner.Occurrence{}
			}
			it.Occurrences[date] = v
			return nil
		}},
	}
	for _, c := range children {
		rows, err := q.QueryContext(ctx, c.sql, string(idList))
		if err != nil {
			return nil, err
		}
		if err := each(rows, func() error { return c.scan(rows) }); err != nil {
			return nil, err
		}
	}
	return items, nil
}

func each(rows *sql.Rows, fn func() error) error {
	defer rows.Close()
	for rows.Next() {
		if err := fn(); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s *Store) get(ctx context.Context, tx *sql.Tx, userID, id string) (*planner.Item, error) {
	items, err := s.query(ctx, tx, "user_id = ? AND id = ?", userID, id)
	if err != nil || len(items) == 0 {
		return nil, err
	}
	return &items[0], nil
}

// Create yeni öğeleri tek işlemde, birlikte geri alınabilecek biçimde ekler.
func (s *Store) Create(ctx context.Context, userID string, items []planner.Item) (Result, error) {
	var result Result
	err := s.tx(ctx, func(tx *sql.Tx) (err error) {
		result, err = s.save(ctx, tx, userID, items)
		return err
	})
	return result, err
}

// Update öğeyi okuyup fn'nin döndürdüğü halleri yazar. version 0 değilse güncel sürümle eşleşmelidir.
func (s *Store) Update(ctx context.Context, userID, id string, version int, fn func(planner.Item) ([]planner.Item, error)) (Result, error) {
	var result Result
	err := s.tx(ctx, func(tx *sql.Tx) error {
		current, err := s.get(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if current == nil || current.DeletedAt != 0 {
			return ErrNotFound
		}
		if version != 0 && version != current.Version {
			return ErrConflict
		}
		changed, err := fn(*current)
		if err != nil {
			return err
		}
		result, err = s.save(ctx, tx, userID, changed)
		return err
	})
	return result, err
}

func (s *Store) save(ctx context.Context, tx *sql.Tx, userID string, items []planner.Item) (Result, error) {
	result := Result{Versions: map[string]int{}}
	changes := make([]change, 0, len(items))
	for _, it := range items {
		before, err := s.get(ctx, tx, userID, it.ID)
		if err != nil {
			return result, err
		}
		it.Version = 1
		if before != nil {
			it.Version = before.Version + 1
		}
		if err := write(ctx, tx, userID, it); err != nil {
			return result, err
		}
		changes = append(changes, change{ID: it.ID, Before: before, Version: it.Version})
		result.Versions[it.ID] = it.Version
	}
	encoded, err := json.Marshal(changes)
	if err != nil {
		return result, err
	}
	res, err := tx.ExecContext(ctx, "INSERT INTO history (user_id, created_at, changes) VALUES (?, ?, ?)",
		userID, time.Now().Unix(), string(encoded))
	if err != nil {
		return result, err
	}
	result.UndoID, err = res.LastInsertId()
	return result, err
}

// Undo bir işlemi geri alır. Öğelerden biri sonradan değiştiyse hiçbir şeye dokunmaz.
func (s *Store) Undo(ctx context.Context, userID string, undoID int64) (Result, error) {
	result := Result{Versions: map[string]int{}}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var encoded string
		err := tx.QueryRowContext(ctx, "SELECT changes FROM history WHERE id = ? AND user_id = ? AND undone = 0",
			undoID, userID).Scan(&encoded)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		var changes []change
		if err := json.Unmarshal([]byte(encoded), &changes); err != nil {
			return err
		}
		for _, c := range changes {
			current, err := s.get(ctx, tx, userID, c.ID)
			if err != nil {
				return err
			}
			if current == nil || current.Version != c.Version {
				return ErrConflict
			}
			restored := *current
			if c.Before != nil {
				restored = *c.Before
			} else {
				restored.DeletedAt = time.Now().Unix()
			}
			restored.Version = current.Version + 1
			if err := write(ctx, tx, userID, restored); err != nil {
				return err
			}
			result.Versions[c.ID] = restored.Version
			// Önceki işlem de geri alınabilsin diye geçmişteki sürüm yeni sürüme taşınır.
			if err := s.relabel(ctx, tx, userID, undoID, c.ID, restored.Version); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, "UPDATE history SET undone = 1 WHERE id = ?", undoID)
		return err
	})
	return result, err
}

func (s *Store) relabel(ctx context.Context, tx *sql.Tx, userID string, undoID int64, itemID string, version int) error {
	var id int64
	var encoded string
	err := tx.QueryRowContext(ctx, `
		SELECT h.id, h.changes FROM history h, json_each(h.changes) c
		WHERE h.user_id = ? AND h.id < ? AND h.undone = 0 AND c.value ->> 'id' = ?
		ORDER BY h.id DESC LIMIT 1`, userID, undoID, itemID).Scan(&id, &encoded)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	var changes []change
	if err := json.Unmarshal([]byte(encoded), &changes); err != nil {
		return err
	}
	for i := range changes {
		if changes[i].ID == itemID {
			changes[i].Version = version
		}
	}
	updated, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE history SET changes = ? WHERE id = ?", string(updated), id)
	return err
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func write(ctx context.Context, tx *sql.Tx, userID string, it planner.Item) error {
	var startUTC, endUTC, deadlineUTC any
	if it.Start != "" {
		start := it.StartsAt()
		startUTC, endUTC = start.Unix(), start.Add(time.Duration(it.Duration)*time.Minute).Unix()
	}
	if it.Deadline != "" {
		deadlineUTC = it.DeadlineAt().Unix()
	}
	if it.CategoryID != "" {
		var found int
		err := tx.QueryRowContext(ctx, "SELECT count(*) FROM categories WHERE id = ? AND user_id = ?", it.CategoryID, userID).Scan(&found)
		if err != nil {
			return err
		}
		if found == 0 {
			return planner.ErrInvalid
		}
	}
	res, err := tx.ExecContext(ctx, `
		INSERT INTO items (id, user_id, kind, title, note, priority, category_id, start, duration, all_day, deadline, tz,
			done_at, ical_uid, start_utc, end_utc, deadline_utc, version, updated_at, deleted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET kind = excluded.kind, title = excluded.title, note = excluded.note,
			priority = excluded.priority, category_id = excluded.category_id, start = excluded.start,
			duration = excluded.duration, all_day = excluded.all_day, deadline = excluded.deadline, tz = excluded.tz,
			done_at = excluded.done_at, ical_uid = excluded.ical_uid, start_utc = excluded.start_utc,
			end_utc = excluded.end_utc, deadline_utc = excluded.deadline_utc, version = excluded.version,
			updated_at = excluded.updated_at, deleted_at = excluded.deleted_at
		WHERE user_id = excluded.user_id`,
		it.ID, userID, it.Kind, it.Title, it.Note, it.Priority, nullable(it.CategoryID), nullable(it.Start), it.Duration,
		it.AllDay, nullable(it.Deadline), it.TZ, it.DoneAt, nullable(it.ICalUID), startUTC, endUTC, deadlineUTC,
		it.Version, time.Now().Unix(), it.DeletedAt)
	var sqliteErr *sqlite.Error
	if errors.As(err, &sqliteErr) && sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		return ErrConflict // aynı .ics etkinliği bu arada yeniden aktarılmış
	}
	if err := requireRow(res, err, ErrNotFound); err != nil {
		return err
	}

	for _, table := range []string{"subtasks", "recurrences", "occurrences", "reminders"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE item_id = ?", it.ID); err != nil {
			return err
		}
	}
	for i, v := range it.Subtasks {
		if _, err := tx.ExecContext(ctx, "INSERT INTO subtasks (item_id, id, position, title, done) VALUES (?, ?, ?, ?, ?)",
			it.ID, v.ID, i, v.Title, v.Done); err != nil {
			return err
		}
	}
	for i, v := range it.Reminders {
		if _, err := tx.ExecContext(ctx, "INSERT INTO reminders (item_id, position, anchor, minutes, at) VALUES (?, ?, ?, ?, ?)",
			it.ID, i, v.Anchor, v.Minutes, v.At); err != nil {
			return err
		}
	}
	if r := it.Recurrence; r != nil {
		weekdays, _ := json.Marshal(r.Weekdays)
		if _, err := tx.ExecContext(ctx, "INSERT INTO recurrences (item_id, freq, interval, weekdays, until, count) VALUES (?, ?, ?, ?, ?, ?)",
			it.ID, r.Freq, r.Interval, string(weekdays), r.Until, r.Count); err != nil {
			return err
		}
	}
	for date, o := range it.Occurrences {
		subtasks, _ := json.Marshal(o.DoneSubtasks)
		if _, err := tx.ExecContext(ctx, "INSERT INTO occurrences (item_id, date, cancelled, done_at, done_subtasks) VALUES (?, ?, ?, ?, ?)",
			it.ID, date, o.Cancelled, o.DoneAt, string(subtasks)); err != nil {
			return err
		}
	}
	return nil
}

// ICalUIDs daha önce aktarılmış ve silinmemiş etkinliklerin kimlikleridir.
func (s *Store) ICalUIDs(ctx context.Context, userID string) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT ical_uid FROM items WHERE user_id = ? AND ical_uid IS NOT NULL AND deleted_at = 0", userID)
	if err != nil {
		return nil, err
	}
	uids := map[string]bool{}
	return uids, each(rows, func() error {
		var uid string
		err := rows.Scan(&uid)
		uids[uid] = true
		return err
	})
}
