package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Invite tek kullanımlık davettir. Kodun yalnızca özeti tutulur, kendisi bir kez gösterilir.
type Invite struct {
	ID        int64
	CreatedAt int64
	ExpiresAt int64
}

// addInvites davetleri ve davet edebilen hesabı ekler: bu, ilk açılan hesaptır.
func addInvites(_ *Store, tx *sql.Tx) error {
	_, err := tx.Exec(`
		ALTER TABLE users ADD COLUMN owner INTEGER NOT NULL DEFAULT 0;
		UPDATE users SET owner = 1 WHERE id = (SELECT id FROM users ORDER BY created_at, rowid LIMIT 1);
		CREATE TABLE invites (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			code_hash  BLOB NOT NULL UNIQUE,
			created_at INTEGER NOT NULL,
			expires_at INTEGER NOT NULL
		) STRICT`)
	return err
}

func (s *Store) CreateInvite(ctx context.Context, userID string, codeHash []byte, now, expires time.Time) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO invites (user_id, code_hash, created_at, expires_at) VALUES (?, ?, ?, ?)",
		userID, codeHash, now.Unix(), expires.Unix())
	return err
}

// Invites kullanılmamış ve süresi dolmamış davetlerdir.
func (s *Store) Invites(ctx context.Context, userID string, now time.Time) ([]Invite, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT id, created_at, expires_at FROM invites WHERE user_id = ? AND expires_at > ? ORDER BY id DESC", userID, now.Unix())
	if err != nil {
		return nil, err
	}
	var list []Invite
	err = each(rows, func() error {
		var v Invite
		err := rows.Scan(&v.ID, &v.CreatedAt, &v.ExpiresAt)
		list = append(list, v)
		return err
	})
	return list, err
}

func (s *Store) DeleteInvite(ctx context.Context, userID string, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM invites WHERE id = ? AND user_id = ?", id, userID)
	return requireRow(res, err, ErrNotFound)
}

// InviteValid pahalı parola özetinden önce kodu yoklar. Kodu asıl tüketen Register'dır.
func (s *Store) InviteValid(ctx context.Context, codeHash []byte, now time.Time) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM invites WHERE code_hash = ? AND expires_at > ?", codeHash, now.Unix()).Scan(&n)
	return n > 0, err
}

// Register daveti kullanıp hesabı açar. Hesap açılamazsa davet geçerli kalır.
func (s *Store) Register(ctx context.Context, email, passwordHash string, codeHash []byte, now time.Time) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM invites WHERE code_hash = ? AND expires_at > ?", codeHash, now.Unix())
		if err := requireRow(res, err, ErrNotFound); err != nil {
			return err
		}
		return createUser(ctx, tx, email, passwordHash, now)
	})
}

// ChangePassword parolayı değiştirir, keep dışındaki bütün oturumları kapatır, erişim anahtarlarını ve
// bağlı uygulamaları iptal eder: hesabı ele geçiren biri kendine giriş bırakmış olabilir.
func (s *Store) ChangePassword(ctx context.Context, userID, passwordHash string, keep []byte) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "UPDATE users SET password_hash = ? WHERE id = ?", passwordHash, userID)
		if err := requireRow(res, err, ErrNotFound); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?", userID, keep); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM api_keys WHERE user_id = ?", userID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM oauth_grants WHERE user_id = ?", userID)
		return err
	})
}

// DeleteUser hesabı ve ona bağlı her şeyi kalıcı olarak siler.
func (s *Store) DeleteUser(ctx context.Context, userID string) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM users WHERE id = ?", userID)
	return requireRow(res, err, ErrNotFound)
}

// Bir hesabın diski dolduramaması için üst sınırlar. Silinen öğe ve kategoriler 30 gün sonra temizlenene kadar sayılır.
const (
	maxItems      = 20_000
	maxCategories = 200
)

var ErrTooMany = errors.New("too_many")

func checkLimit(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, table, userID string, adding, limit int) error {
	var n int
	if err := q.QueryRowContext(ctx, "SELECT count(*) FROM "+table+" WHERE user_id = ?", userID).Scan(&n); err != nil {
		return err
	}
	if n+adding > limit {
		return ErrTooMany
	}
	return nil
}
