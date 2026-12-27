package store

import (
	"context"
	"database/sql"
	"time"
)

// Key terminalin ve yapay zekanın kullandığı erişim anahtarıdır. Anahtarın kendisi değil özeti tutulur.
type Key struct {
	ID        int64
	Name      string
	CreatedAt int64
	UsedAt    int64 // 0: hiç kullanılmadı
}

const maxKeys = 20

func addKeys(_ *Store, tx *sql.Tx) error {
	_, err := tx.Exec(`
		CREATE TABLE api_keys (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			name       TEXT NOT NULL,
			key_hash   BLOB NOT NULL UNIQUE,
			created_at INTEGER NOT NULL,
			used_at    INTEGER NOT NULL DEFAULT 0
		) STRICT`)
	return err
}

func (s *Store) CreateKey(ctx context.Context, userID, name string, keyHash []byte, now time.Time) error {
	if err := checkLimit(ctx, s.db, "api_keys", userID, 1, maxKeys); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "INSERT INTO api_keys (user_id, name, key_hash, created_at) VALUES (?, ?, ?, ?)",
		userID, name, keyHash, now.Unix())
	return err
}

func (s *Store) Keys(ctx context.Context, userID string) ([]Key, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, name, created_at, used_at FROM api_keys WHERE user_id = ? ORDER BY id DESC", userID)
	if err != nil {
		return nil, err
	}
	var list []Key
	err = each(rows, func() error {
		var v Key
		err := rows.Scan(&v.ID, &v.Name, &v.CreatedAt, &v.UsedAt)
		list = append(list, v)
		return err
	})
	return list, err
}

func (s *Store) DeleteKey(ctx context.Context, userID string, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM api_keys WHERE id = ? AND user_id = ?", id, userID)
	return requireRow(res, err, ErrNotFound)
}

// UserByKey anahtarın sahibini verir. Son kullanım günde bir yazılır; her istekte diske yazılmaz.
func (s *Store) UserByKey(ctx context.Context, keyHash []byte, now time.Time) (User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx, `
		SELECT u.id, u.email, u.password_hash, u.owner FROM api_keys k JOIN users u ON u.id = k.user_id WHERE k.key_hash = ?`, keyHash))
	if err != nil {
		return u, err
	}
	_, err = s.db.ExecContext(ctx, "UPDATE api_keys SET used_at = ?1 WHERE key_hash = ?2 AND used_at < ?1 - 86400", now.Unix(), keyHash)
	return u, err
}
