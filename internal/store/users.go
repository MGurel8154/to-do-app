package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type User struct {
	ID           string
	Email        string
	PasswordHash string
	Owner        bool // davet edebilir
}

type Category struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Color   string `json:"color"`
	Version int    `json:"version"`
}

// presets yeni hesabın hazır kategorileridir. Arayüzdeki öneriler (tr.ts) ile aynıdır.
var presets = []Category{
	{Name: "Okul", Color: "blue"}, {Name: "İş", Color: "violet"}, {Name: "Kişisel", Color: "green"},
	{Name: "Sağlık", Color: "amber"}, {Name: "Acil", Color: "red"},
}

func (s *Store) CreateUser(ctx context.Context, email, hash string) error {
	return s.tx(ctx, func(tx *sql.Tx) error { return createUser(ctx, tx, email, hash, time.Now()) })
}

// createUser hesabı hazır kategorileriyle açar. Sahip yoksa bu hesap sahip olur.
func createUser(ctx context.Context, tx *sql.Tx, email, hash string, now time.Time) error {
	id := NewID()
	res, err := tx.ExecContext(ctx, `
		INSERT INTO users (id, email, password_hash, created_at, owner)
		SELECT ?, ?, ?, ?, NOT EXISTS (SELECT 1 FROM users WHERE owner = 1) WHERE true ON CONFLICT DO NOTHING`,
		id, email, hash, now.Unix())
	if err := requireRow(res, err, ErrExists); err != nil {
		return err
	}
	return addPresets(ctx, tx, id)
}

func addPresets(ctx context.Context, tx *sql.Tx, userID string) error {
	for _, c := range presets {
		if _, err := tx.ExecContext(ctx, "INSERT INTO categories (id, user_id, name, color, version) VALUES (?, ?, ?, ?, 1)",
			NewID(), userID, c.Name, c.Color); err != nil {
			return err
		}
	}
	return nil
}

// SetPassword parolayı değiştirir, açık bütün oturumları kapatır erişim anahtarlarını ve bağlı uygulamaları iptal eder.
func (s *Store) SetPassword(ctx context.Context, email, hash string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "UPDATE users SET password_hash = ? WHERE email = ?", hash, email)
		if err := requireRow(res, err, ErrNotFound); err != nil {
			return err
		}
		for _, table := range []string{"sessions", "api_keys", "oauth_grants"} {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE user_id = (SELECT id FROM users WHERE email = ?)", email); err != nil {
				return err
			}
		}
		return nil
	})
}

func scanUser(row *sql.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Owner)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return u, err
}

func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx, "SELECT id, email, password_hash, owner FROM users WHERE email = ?", email))
}

func (s *Store) CreateSession(ctx context.Context, userID string, tokenHash []byte, expires time.Time) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (?, ?, ?)",
		tokenHash, userID, expires.Unix())
	return err
}

func (s *Store) UserBySession(ctx context.Context, tokenHash []byte, now time.Time) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `
		SELECT u.id, u.email, u.password_hash, u.owner FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ?`, tokenHash, now.Unix()))
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash = ?", tokenHash)
	return err
}

func (s *Store) Categories(ctx context.Context, userID string) ([]Category, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT id, name, color, version FROM categories WHERE user_id = ? AND deleted_at = 0 ORDER BY name", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Category{}
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Color, &c.Version); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

// LastCategory en son eklenen öğenin kategorisidir; yoksa boştur. Dosyadan aktarılanlar sayılmaz.
// rowid eklenme sırasını verir: güncelleme (ON CONFLICT DO UPDATE) onu değiştirmez.
func (s *Store) LastCategory(ctx context.Context, userID string) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(category_id, '') FROM items
		WHERE user_id = ? AND deleted_at = 0 AND ical_uid IS NULL ORDER BY rowid DESC LIMIT 1`, userID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return id, err
}

func (s *Store) CreateCategory(ctx context.Context, userID, name, color string) (Category, error) {
	if err := checkLimit(ctx, s.db, "categories", userID, 1, maxCategories); err != nil {
		return Category{}, err
	}
	c := Category{ID: NewID(), Name: name, Color: color, Version: 1}
	_, err := s.db.ExecContext(ctx, "INSERT INTO categories (id, user_id, name, color, version) VALUES (?, ?, ?, ?, 1)",
		c.ID, userID, name, color)
	return c, err
}

func (s *Store) UpdateCategory(ctx context.Context, userID, id, name, color string) error {
	res, err := s.db.ExecContext(ctx,
		"UPDATE categories SET name = ?, color = ?, version = version + 1 WHERE id = ? AND user_id = ? AND deleted_at = 0",
		name, color, id, userID)
	return requireRow(res, err, ErrNotFound)
}

func (s *Store) DeleteCategory(ctx context.Context, userID, id string, now time.Time) error {
	res, err := s.db.ExecContext(ctx,
		"UPDATE categories SET deleted_at = ?, version = version + 1 WHERE id = ? AND user_id = ? AND deleted_at = 0",
		now.Unix(), id, userID)
	return requireRow(res, err, ErrNotFound)
}

func requireRow(res sql.Result, err, missing error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return missing
	}
	return err
}
