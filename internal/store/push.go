package store

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"database/sql"
	"time"
)

// Subscription bildirim isteyen tek cihazdır. Adresi ve anahtarları cihazın tarayıcısı üretir.
type Subscription struct {
	UserID   string
	Endpoint string
	P256dh   string
	Auth     string
	Origin   string // sitenin adresi; bildirim servisine göndereni tanıtır
}

// addPush bildirim tablolarını kurar ve sunucunun kimlik anahtarını üretir.
// Abonelik oturuma bağlıdır: çıkış yapılınca veya parola değişince o cihaza bildirim gitmez.
func addPush(_ *Store, tx *sql.Tx) error {
	if _, err := tx.Exec(`
		CREATE TABLE push_state (
			id          INTEGER PRIMARY KEY CHECK (id = 1),
			private_key BLOB NOT NULL,
			checked_at  INTEGER NOT NULL
		) STRICT;
		CREATE TABLE push_subscriptions (
			endpoint   TEXT PRIMARY KEY,
			user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			token_hash BLOB NOT NULL REFERENCES sessions(token_hash) ON DELETE CASCADE,
			p256dh     TEXT NOT NULL,
			auth       TEXT NOT NULL,
			origin     TEXT NOT NULL
		) STRICT;
		CREATE INDEX push_subscriptions_session ON push_subscriptions(token_hash)`); err != nil {
		return err
	}
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT INTO push_state (id, private_key, checked_at) VALUES (1, ?, ?)", key.Bytes(), time.Now().Unix())
	return err
}

func (s *Store) PushKey(ctx context.Context) ([]byte, error) {
	var key []byte
	err := s.db.QueryRowContext(ctx, "SELECT private_key FROM push_state").Scan(&key)
	return key, err
}

// RemindersCheckedAt hatırlatmaların en son hangi ana kadar gönderildiğini verir.
func (s *Store) RemindersCheckedAt(ctx context.Context) (time.Time, error) {
	var at int64
	err := s.db.QueryRowContext(ctx, "SELECT checked_at FROM push_state").Scan(&at)
	return time.Unix(at, 0), err
}

func (s *Store) SetRemindersCheckedAt(ctx context.Context, at time.Time) error {
	_, err := s.db.ExecContext(ctx, "UPDATE push_state SET checked_at = ?", at.Unix())
	return err
}

func (s *Store) SaveSubscription(ctx context.Context, tokenHash []byte, sub Subscription) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO push_subscriptions (endpoint, user_id, token_hash, p256dh, auth, origin) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (endpoint) DO UPDATE SET user_id = excluded.user_id, token_hash = excluded.token_hash,
			p256dh = excluded.p256dh, auth = excluded.auth, origin = excluded.origin`,
		sub.Endpoint, sub.UserID, tokenHash, sub.P256dh, sub.Auth, sub.Origin)
	return err
}

func (s *Store) DeleteSubscription(ctx context.Context, userID, endpoint string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM push_subscriptions WHERE user_id = ? AND endpoint = ?", userID, endpoint)
	return err
}

// Subscriptions oturumu süren bütün cihazları verir.
func (s *Store) Subscriptions(ctx context.Context, now time.Time) ([]Subscription, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.user_id, p.endpoint, p.p256dh, p.auth, p.origin
		FROM push_subscriptions p JOIN sessions USING (token_hash) WHERE expires_at > ?`, now.Unix())
	if err != nil {
		return nil, err
	}
	var list []Subscription
	err = each(rows, func() error {
		var v Subscription
		err := rows.Scan(&v.UserID, &v.Endpoint, &v.P256dh, &v.Auth, &v.Origin)
		list = append(list, v)
		return err
	})
	return list, err
}
