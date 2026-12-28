package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"time"

	"takvim/internal/planner"
)

// backupBeforeMigration mevcut veritabanının şeması yükseltilecekse yanına bir kopyasını bırakır.
func (s *Store) backupBeforeMigration(path string) error {
	var version int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version == 0 || version >= len(migrations) {
		return nil
	}
	copy := fmt.Sprintf("%s.v%d-%s.yedek", path, version, time.Now().Format("20060102-150405"))
	if _, err := s.db.Exec("VACUUM INTO ?", copy); err != nil {
		return err
	}
	return os.Chmod(copy, 0o600)
}

// fixedZone saat dilimi sütunlarını kaldırır: bundan sonra bütün saatler Türkiye saatidir (UTC+3).
// Ayrıca ileri alma için geçmişe yön ekler ve kategorisi olmayan hesaplara hazır kategorileri koyar.
func fixedZone(s *Store, tx *sql.Tx) error {
	ctx := context.Background()
	type foreign struct{ id, user, tz string }
	var items []foreign
	const elsewhere = " NOT IN ('Europe/Istanbul', 'Asia/Istanbul', 'Turkey')"
	rows, err := tx.Query("SELECT id, user_id, tz FROM items WHERE tz" + elsewhere)
	if err != nil {
		return err
	}
	if err := each(rows, func() error {
		var f foreign
		err := rows.Scan(&f.id, &f.user, &f.tz)
		items = append(items, f)
		return err
	}); err != nil {
		return err
	}

	for _, q := range []string{
		"ALTER TABLE items DROP COLUMN tz",
		"ALTER TABLE users DROP COLUMN tz",
		"ALTER TABLE history ADD COLUMN redo INTEGER NOT NULL DEFAULT 0",
		// Eski bölge saatini taşıyan geçmiş adımları geri alınırsa yanlış saat yazardı.
		"UPDATE history SET undone = 1 WHERE EXISTS (SELECT 1 FROM json_each(changes) c WHERE c.value ->> '$.before.tz'" + elsewhere + ")",
	} {
		if _, err := tx.Exec(q); err != nil {
			return err
		}
	}

	// get ve write güncel şemayı bekler.
	if err := addPosition(tx); err != nil {
		return err
	}
	for _, f := range items {
		zone, err := time.LoadLocation(f.tz)
		if err != nil {
			return err
		}
		it, err := s.get(ctx, tx, f.user, f.id)
		if err != nil {
			return err
		}
		if err := write(ctx, tx, f.user, planner.FromZone(*it, zone)); err != nil {
			return err
		}
	}

	users, err := tx.Query("SELECT id FROM users WHERE id NOT IN (SELECT user_id FROM categories WHERE deleted_at = 0)")
	if err != nil {
		return err
	}
	var ids []string
	if err := each(users, func() error {
		var id string
		err := users.Scan(&id)
		ids = append(ids, id)
		return err
	}); err != nil {
		return err
	}
	for _, id := range ids {
		if err := addPresets(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}

// addPosition elle sıralama sütununu ekler. İlk değerler, listenin o güne kadarki sırasını korur.
func addPosition(tx *sql.Tx) error {
	var exists bool
	if err := tx.QueryRow("SELECT count(*) FROM pragma_table_info('items') WHERE name = 'position'").Scan(&exists); err != nil || exists {
		return err
	}
	_, err := tx.Exec(`
		ALTER TABLE items ADD COLUMN position REAL NOT NULL DEFAULT 0;
		UPDATE items SET position = ranked.n FROM (
			SELECT id, row_number() OVER (PARTITION BY user_id ORDER BY priority DESC, coalesce(deadline, '9999'), rowid) AS n FROM items
		) AS ranked WHERE items.id = ranked.id`)
	return err
}

// addIndexes öğe eklerken en alttaki sırayı ve kaydederken ileri alınabilecek işlemleri bütün satırları taramadan bulur.
func addIndexes(_ *Store, tx *sql.Tx) error {
	_, err := tx.Exec(`
		CREATE INDEX items_position ON items(user_id, position);
		CREATE INDEX history_redo ON history(user_id) WHERE redo = 1 AND undone = 0`)
	return err
}
