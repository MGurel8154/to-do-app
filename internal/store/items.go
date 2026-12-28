package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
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
	all_day, coalesce(deadline, ''), done_at, coalesce(ical_uid, ''), position, version, deleted_at`

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// Visible, [from, to) aralığını ve kenar listesini göstermek için gereken öğeleri getirir.
// Sınırlar bir gün geniş tutulur; kesin ayıklamayı planner yapar.
func (s *Store) Visible(ctx context.Context, userID string, from, to, now time.Time) ([]planner.Item, error) {
	const day = 24 * 60 * 60
	return s.query(ctx, s.db, `user_id = ?1 AND deleted_at = 0 AND (
		start_utc < ?3 AND (end_utc > ?2 OR id IN (SELECT item_id FROM recurrences))
		OR deadline_utc BETWEEN ?2 AND ?3
		OR kind = 'task' AND done_at = 0 AND (start IS NULL OR start_utc < ?4 OR deadline_utc < ?4)
		OR start IS NULL AND done_at > ?4 - 7 * 86400
	)`, userID, from.Unix()-day, to.Unix()+day, now.Unix())
}

// query öğeleri eklenme sırasıyla (rowid) verir; düzenlemek, tamamlamak veya geri almak yerlerini değiştirmez.
func (s *Store) query(ctx context.Context, q queryer, where string, args ...any) ([]planner.Item, error) {
	rows, err := q.QueryContext(ctx, "SELECT "+itemColumns+" FROM items WHERE "+where+" ORDER BY priority DESC, rowid", args...)
	if err != nil {
		return nil, err
	}
	var items []planner.Item
	index := map[string]int{}
	ids := []string{}
	err = each(rows, func() error {
		var it planner.Item
		err := rows.Scan(&it.ID, &it.Kind, &it.Title, &it.Note, &it.Priority, &it.CategoryID, &it.Start, &it.Duration,
			&it.AllDay, &it.Deadline, &it.DoneAt, &it.ICalUID, &it.Position, &it.Version, &it.DeletedAt)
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

// All, silinmemiş bütün öğeleri verir; arama içindir.
func (s *Store) All(ctx context.Context, userID string) ([]planner.Item, error) {
	return s.query(ctx, s.db, "user_id = ? AND deleted_at = 0", userID)
}

// Item silinmemiş tek öğeyi verir.
func (s *Store) Item(ctx context.Context, userID, id string) (planner.Item, error) {
	items, err := s.query(ctx, s.db, "user_id = ? AND id = ? AND deleted_at = 0", userID, id)
	if err != nil {
		return planner.Item{}, err
	}
	if len(items) == 0 {
		return planner.Item{}, ErrNotFound
	}
	return items[0], nil
}

const maxTrash = 200

// Trash silinmiş öğeleri en son silinenden başlayarak verir.
func (s *Store) Trash(ctx context.Context, userID string) ([]planner.Item, error) {
	items, err := s.query(ctx, s.db, "user_id = ? AND deleted_at > 0", userID)
	slices.SortStableFunc(items, func(a, b planner.Item) int { return cmp.Compare(b.DeletedAt, a.DeletedAt) })
	return items[:min(len(items), maxTrash)], err
}

// Restore silinmiş öğeyi geri getirir. Bu da geri alınabilir bir işlemdir.
func (s *Store) Restore(ctx context.Context, userID, id string) (Result, error) {
	var result Result
	err := s.tx(ctx, func(tx *sql.Tx) error {
		it, err := s.get(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if it == nil || it.DeletedAt == 0 {
			return ErrNotFound
		}
		it.DeletedAt = 0
		result, err = s.save(ctx, tx, userID, []planner.Item{*it})
		return err
	})
	return result, err
}

// Move saatsiz görevi listede afterID'nin hemen altına, afterID boşsa en üste koyar.
func (s *Store) Move(ctx context.Context, userID, id, afterID string) (Result, error) {
	var result Result
	err := s.tx(ctx, func(tx *sql.Tx) error {
		it, err := s.get(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if it == nil || it.DeletedAt != 0 || id == afterID {
			return ErrNotFound
		}
		// Komşular arasında yer kalmadıysa sıra baştan numaralanır ve bir kez daha denenir.
		for range 2 {
			low := 0.0
			if afterID != "" {
				err := tx.QueryRowContext(ctx, "SELECT position FROM items WHERE user_id = ? AND id = ? AND deleted_at = 0", userID, afterID).Scan(&low)
				if errors.Is(err, sql.ErrNoRows) {
					return ErrNotFound
				} else if err != nil {
					return err
				}
			}
			var high float64
			err := tx.QueryRowContext(ctx, "SELECT coalesce(min(position), ? + 2) FROM items WHERE user_id = ? AND id NOT IN (?, ?) AND position >= ?",
				low, userID, id, afterID, low).Scan(&high)
			if err != nil {
				return err
			}
			if high-low > 1e-6 {
				it.Position = (low + high) / 2
				result, err = s.save(ctx, tx, userID, []planner.Item{*it})
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE items SET position = ranked.n FROM (
				SELECT id, row_number() OVER (ORDER BY position, rowid) AS n FROM items WHERE user_id = ?1
			) AS ranked WHERE items.id = ranked.id`, userID); err != nil {
				return err
			}
		}
		return ErrConflict
	})
	return result, err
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

// Add kullanıcının tek tek eklediği öğeyi yazar ve onu "en son eklenen" yapar. Dosyadan aktarma Create kullanır.
func (s *Store) Add(ctx context.Context, userID string, it planner.Item) (Result, error) {
	var result Result
	err := s.tx(ctx, func(tx *sql.Tx) (err error) {
		if result, err = s.save(ctx, tx, userID, []planner.Item{it}); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE users SET last_item = ? WHERE id = ?", it.ID, userID)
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
	if slices.ContainsFunc(items, func(it planner.Item) bool { return it.Version == 0 }) {
		if err := checkLimit(ctx, tx, "items", userID, len(items), maxItems); err != nil {
			return result, err
		}
	}
	for _, it := range items {
		before, err := s.get(ctx, tx, userID, it.ID)
		if err != nil {
			return result, err
		}
		// Yeni değişiklik, bu öğenin geri alınmış hallerine ileri dönmeyi geçersiz kılar.
		if _, err := tx.ExecContext(ctx, `UPDATE history SET undone = 1 WHERE user_id = ? AND redo = 1 AND undone = 0
			AND EXISTS (SELECT 1 FROM json_each(changes) c WHERE c.value ->> 'id' = ?)`, userID, it.ID); err != nil {
			return result, err
		}
		if it.Position == 0 {
			err := tx.QueryRowContext(ctx, "SELECT coalesce(max(position), 0) + 1 FROM items WHERE user_id = ?", userID).Scan(&it.Position)
			if err != nil {
				return result, err
			}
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
	var err error
	result.UndoID, err = record(ctx, tx, userID, changes, false)
	return result, err
}

func record(ctx context.Context, tx *sql.Tx, userID string, changes []change, redo bool) (int64, error) {
	encoded, err := json.Marshal(changes)
	if err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, "INSERT INTO history (user_id, created_at, changes, redo) VALUES (?, ?, ?, ?)",
		userID, time.Now().Unix(), string(encoded), redo)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Undo bir işlemi geri alır. Öğelerden biri sonradan değiştiyse hiçbir şeye dokunmaz.
// Geri alma da geçmişe yazılır: dönen UndoID ile yeniden çağırmak işlemi ileri alır.
func (s *Store) Undo(ctx context.Context, userID string, undoID int64) (Result, error) {
	result := Result{Versions: map[string]int{}}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var encoded string
		var redo bool
		err := tx.QueryRowContext(ctx, "SELECT changes, redo FROM history WHERE id = ? AND user_id = ? AND undone = 0",
			undoID, userID).Scan(&encoded, &redo)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		var changes []change
		if err := json.Unmarshal([]byte(encoded), &changes); err != nil {
			return err
		}
		inverse := make([]change, 0, len(changes))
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
				if restored.Position == 0 { // sıra sütunundan önce yazılmış geçmiş
					restored.Position = current.Position
				}
				// Kategori bu arada kalıcı olarak silinmiş olabilir; öğe kategorisiz geri gelir.
				if found, err := hasCategory(ctx, tx, userID, restored.CategoryID); err != nil {
					return err
				} else if !found {
					restored.CategoryID = ""
				}
			} else {
				restored.DeletedAt = time.Now().Unix()
			}
			restored.Version = current.Version + 1
			if err := write(ctx, tx, userID, restored); err != nil {
				return err
			}
			result.Versions[c.ID] = restored.Version
			inverse = append(inverse, change{ID: c.ID, Before: current, Version: restored.Version})
		}
		// Önceki işlem de geri alınabilsin diye geçmişteki sürüm yeni sürüme taşınır.
		if err := s.relabel(ctx, tx, userID, undoID, redo, result.Versions); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE history SET undone = 1 WHERE id = ?", undoID); err != nil {
			return err
		}
		result.UndoID, err = record(ctx, tx, userID, inverse, !redo)
		return err
	})
	return result, err
}

// relabel her öğenin aynı yöndeki (geri veya ileri) bir önceki işlemini öğenin yeni sürümüne bağlar.
func (s *Store) relabel(ctx context.Context, tx *sql.Tx, userID string, undoID int64, redo bool, versions map[string]int) error {
	ids, err := json.Marshal(slices.Collect(maps.Keys(versions)))
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT max(h.id), c.value ->> 'id' FROM history h, json_each(h.changes) c
		WHERE h.user_id = ? AND h.id < ? AND h.undone = 0 AND h.redo = ? AND c.value ->> 'id' IN (SELECT value FROM json_each(?))
		GROUP BY 2`, userID, undoID, redo, string(ids))
	if err != nil {
		return err
	}
	previous := map[int64]map[string]bool{}
	if err := each(rows, func() error {
		var id int64
		var item string
		err := rows.Scan(&id, &item)
		if previous[id] == nil {
			previous[id] = map[string]bool{}
		}
		previous[id][item] = true
		return err
	}); err != nil {
		return err
	}
	for id, items := range previous {
		var encoded string
		if err := tx.QueryRowContext(ctx, "SELECT changes FROM history WHERE id = ?", id).Scan(&encoded); err != nil {
			return err
		}
		var changes []change
		if err := json.Unmarshal([]byte(encoded), &changes); err != nil {
			return err
		}
		for i := range changes {
			if items[changes[i].ID] {
				changes[i].Version = versions[changes[i].ID]
			}
		}
		updated, err := json.Marshal(changes)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE history SET changes = ? WHERE id = ?", string(updated), id); err != nil {
			return err
		}
	}
	return nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// hasCategory kategori kullanıcınınsa doğrudur; silinip henüz temizlenmemiş olabilir. Boş kimlik kategorisiz demektir.
func hasCategory(ctx context.Context, tx *sql.Tx, userID, id string) (bool, error) {
	if id == "" {
		return true, nil
	}
	var n int
	err := tx.QueryRowContext(ctx, "SELECT count(*) FROM categories WHERE id = ? AND user_id = ?", id, userID).Scan(&n)
	return n > 0, err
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
	if found, err := hasCategory(ctx, tx, userID, it.CategoryID); err != nil {
		return err
	} else if !found {
		return planner.ErrInvalid
	}
	res, err := tx.ExecContext(ctx, `
		INSERT INTO items (id, user_id, kind, title, note, priority, category_id, start, duration, all_day, deadline,
			done_at, ical_uid, start_utc, end_utc, deadline_utc, position, version, updated_at, deleted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET kind = excluded.kind, title = excluded.title, note = excluded.note,
			priority = excluded.priority, category_id = excluded.category_id, start = excluded.start,
			duration = excluded.duration, all_day = excluded.all_day, deadline = excluded.deadline,
			done_at = excluded.done_at, ical_uid = excluded.ical_uid, start_utc = excluded.start_utc,
			end_utc = excluded.end_utc, deadline_utc = excluded.deadline_utc, position = excluded.position, version = excluded.version,
			updated_at = excluded.updated_at, deleted_at = excluded.deleted_at
		WHERE user_id = excluded.user_id`,
		it.ID, userID, it.Kind, it.Title, it.Note, it.Priority, nullable(it.CategoryID), nullable(it.Start), it.Duration,
		it.AllDay, nullable(it.Deadline), it.DoneAt, nullable(it.ICalUID), startUTC, endUTC, deadlineUTC,
		it.Position, it.Version, time.Now().Unix(), it.DeletedAt)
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
