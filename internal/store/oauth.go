package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// OAuthClient takvime bağlanmak için kendini kaydettiren uygulamadır (ör. Claude, ChatGPT).
// Adını kendi söyler, güvenilmez; kullanıcıya dönüş adresi de gösterilir.
type OAuthClient struct {
	ID           string
	Name         string
	RedirectURIs []string
	SecretHash   []byte // boş: uygulama sır saklayamaz, PKCE yeter
}

// Connection kullanıcının izin verdiği uygulamadır.
type Connection struct {
	ID          int64
	Name        string
	RedirectURI string
	CreatedAt   int64
	UsedAt      int64
}

const (
	maxConnections = 20
	// Kimsenin izin vermediği kayıtların en yenileri tutulur: kayıt herkese açıktır, diski doldurmasın.
	maxIdleClients = 2000
	// refreshGrace içinde kullanılmış yenileme kodu bir daha kabul edilir: yanıt yolda kaybolmuş
	// ya da uygulama aynı anda iki istek göndermiş olabilir. Sonrası çalınma sayılır.
	refreshGrace = time.Minute
)

// addOAuth: oauth_grants kullanıcının bir uygulamaya verdiği izindir ve önce tek kullanımlık kodla açılır.
// oauth_tokens izne bağlı kısa ömürlü erişim ve uzun ömürlü yenileme kodlarıdır. Hepsinin özeti tutulur.
func addOAuth(_ *Store, tx *sql.Tx) error {
	_, err := tx.Exec(`
		CREATE TABLE oauth_clients (
			id            TEXT PRIMARY KEY,
			name          TEXT NOT NULL,
			redirect_uris TEXT NOT NULL,
			secret_hash   BLOB,
			created_at    INTEGER NOT NULL
		) STRICT;
		CREATE TABLE oauth_grants (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			client_id    TEXT NOT NULL REFERENCES oauth_clients(id) ON DELETE CASCADE,
			redirect_uri TEXT NOT NULL,
			challenge    TEXT NOT NULL,
			code_hash    BLOB NOT NULL UNIQUE,
			code_expires INTEGER NOT NULL,
			redeemed     INTEGER NOT NULL DEFAULT 0,
			created_at   INTEGER NOT NULL,
			used_at      INTEGER NOT NULL DEFAULT 0
		) STRICT;
		CREATE INDEX oauth_grants_user ON oauth_grants(user_id);
		CREATE INDEX oauth_grants_client ON oauth_grants(client_id);
		CREATE TABLE oauth_tokens (
			token_hash BLOB PRIMARY KEY,
			grant_id   INTEGER NOT NULL REFERENCES oauth_grants(id) ON DELETE CASCADE,
			refresh    INTEGER NOT NULL,
			expires_at INTEGER NOT NULL,
			used_at    INTEGER NOT NULL DEFAULT 0
		) STRICT;
		CREATE INDEX oauth_tokens_grant ON oauth_tokens(grant_id)`)
	return err
}

func (s *Store) CreateOAuthClient(ctx context.Context, c OAuthClient, now time.Time) error {
	uris, err := json.Marshal(c.RedirectURIs)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "INSERT INTO oauth_clients (id, name, redirect_uris, secret_hash, created_at) VALUES (?, ?, ?, ?, ?)",
			c.ID, c.Name, string(uris), c.SecretHash, now.Unix()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM oauth_clients WHERE id IN (
			SELECT id FROM oauth_clients c WHERE NOT EXISTS (SELECT 1 FROM oauth_grants WHERE client_id = c.id)
			ORDER BY created_at DESC, rowid DESC LIMIT -1 OFFSET ?)`, maxIdleClients)
		return err
	})
}

func (s *Store) OAuthClient(ctx context.Context, id string) (OAuthClient, error) {
	c := OAuthClient{ID: id}
	var uris string
	err := s.db.QueryRowContext(ctx, "SELECT name, redirect_uris, secret_hash FROM oauth_clients WHERE id = ?", id).Scan(&c.Name, &uris, &c.SecretHash)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	} else if err != nil {
		return c, err
	}
	return c, json.Unmarshal([]byte(uris), &c.RedirectURIs)
}

// Grant kullanıcının iznini ve uygulamanın koda çevireceği tek kullanımlık kodu kaydeder.
// Aynı uygulamanın eski izni yenisiyle değişir.
func (s *Store) Grant(ctx context.Context, userID, clientID, redirectURI, challenge string, codeHash []byte, now, expires time.Time) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM oauth_grants WHERE user_id = ?1 AND (client_id = ?2 OR redeemed = 0 AND code_expires <= ?3)",
			userID, clientID, now.Unix()); err != nil {
			return err
		}
		if err := checkLimit(ctx, tx, "oauth_grants", userID, 1, maxConnections); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO oauth_grants (user_id, client_id, redirect_uri, challenge, code_hash, code_expires, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, userID, clientID, redirectURI, challenge, codeHash, expires.Unix(), now.Unix())
		return err
	})
}

// Tokens uygulamaya verilecek yeni kodların özetleri ve ömürleridir.
type Tokens struct {
	Access, Refresh               []byte
	AccessExpires, RefreshExpires time.Time
}

func (t Tokens) save(ctx context.Context, tx *sql.Tx, grant int64, now time.Time, refresh bool) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM oauth_tokens WHERE grant_id = ? AND expires_at <= ?", grant, now.Unix()); err != nil {
		return err
	}
	const insert = "INSERT INTO oauth_tokens (token_hash, grant_id, refresh, expires_at) VALUES (?, ?, ?, ?)"
	if _, err := tx.ExecContext(ctx, insert, t.Access, grant, 0, t.AccessExpires.Unix()); err != nil || !refresh {
		return err
	}
	_, err := tx.ExecContext(ctx, insert, t.Refresh, grant, 1, t.RefreshExpires.Unix())
	return err
}

// RedeemCode tek kullanımlık kodu tüketir. Kullanılmış kod yeniden gelirse çalınmış sayılır ve izin kalkar.
// redirectURI boşsa denetlenmez; kodu isteyenin kimliğini challenge kanıtlar.
func (s *Store) RedeemCode(ctx context.Context, codeHash []byte, clientID, redirectURI, challenge string, t Tokens, now time.Time) error {
	valid := false
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var id, expires int64
		var redeemed bool
		var client, uri, wanted string
		err := tx.QueryRowContext(ctx, "SELECT id, client_id, redirect_uri, challenge, code_expires, redeemed FROM oauth_grants WHERE code_hash = ?", codeHash).
			Scan(&id, &client, &uri, &wanted, &expires, &redeemed)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		if client != clientID {
			return nil
		}
		if redeemed {
			_, err := tx.ExecContext(ctx, "DELETE FROM oauth_grants WHERE id = ?", id)
			return err
		}
		if expires <= now.Unix() || challenge != wanted || redirectURI != "" && redirectURI != uri {
			return nil
		}
		valid = true
		if _, err := tx.ExecContext(ctx, "UPDATE oauth_grants SET redeemed = 1 WHERE id = ?", id); err != nil {
			return err
		}
		return t.save(ctx, tx, id, now, true)
	})
	if err == nil && !valid {
		err = ErrNotFound
	}
	return err
}

// RefreshTokens yenileme koduyla yeni kodlar verir. rotate ise eski yenileme kodu yenisiyle değişir;
// çoktan değişmiş bir kod gelirse çalınmış sayılır ve izin kalkar.
func (s *Store) RefreshTokens(ctx context.Context, refreshHash []byte, clientID string, rotate bool, t Tokens, now time.Time) error {
	valid := false
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var grant, used int64
		err := tx.QueryRowContext(ctx, `SELECT t.grant_id, t.used_at FROM oauth_tokens t JOIN oauth_grants g ON g.id = t.grant_id
			WHERE t.token_hash = ? AND t.refresh = 1 AND t.expires_at > ? AND g.client_id = ?`, refreshHash, now.Unix(), clientID).Scan(&grant, &used)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		if used > 0 && now.Sub(time.Unix(used, 0)) > refreshGrace {
			_, err := tx.ExecContext(ctx, "DELETE FROM oauth_grants WHERE id = ?", grant)
			return err
		}
		valid = true
		if rotate {
			_, err = tx.ExecContext(ctx, "UPDATE oauth_tokens SET used_at = ? WHERE token_hash = ? AND used_at = 0", now.Unix(), refreshHash)
		} else {
			_, err = tx.ExecContext(ctx, "UPDATE oauth_tokens SET expires_at = ? WHERE token_hash = ?", t.RefreshExpires.Unix(), refreshHash)
		}
		if err != nil {
			return err
		}
		return t.save(ctx, tx, grant, now, rotate)
	})
	if err == nil && !valid {
		err = ErrNotFound
	}
	return err
}

// UserByToken erişim kodunun sahibini verir. Son kullanım günde bir yazılır.
func (s *Store) UserByToken(ctx context.Context, tokenHash []byte, now time.Time) (User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx, `
		SELECT u.id, u.email, u.password_hash, u.owner FROM oauth_tokens t JOIN oauth_grants g ON g.id = t.grant_id JOIN users u ON u.id = g.user_id
		WHERE t.token_hash = ? AND t.refresh = 0 AND t.expires_at > ?`, tokenHash, now.Unix()))
	if err != nil {
		return u, err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE oauth_grants SET used_at = ?1
		WHERE id = (SELECT grant_id FROM oauth_tokens WHERE token_hash = ?2) AND used_at < ?1 - 86400`, now.Unix(), tokenHash)
	return u, err
}

func (s *Store) Connections(ctx context.Context, userID string) ([]Connection, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT g.id, c.name, g.redirect_uri, g.created_at, g.used_at
		FROM oauth_grants g JOIN oauth_clients c ON c.id = g.client_id WHERE g.user_id = ? AND g.redeemed = 1 ORDER BY g.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	var list []Connection
	err = each(rows, func() error {
		var v Connection
		err := rows.Scan(&v.ID, &v.Name, &v.RedirectURI, &v.CreatedAt, &v.UsedAt)
		list = append(list, v)
		return err
	})
	return list, err
}

func (s *Store) DeleteConnection(ctx context.Context, userID string, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM oauth_grants WHERE id = ? AND user_id = ?", id, userID)
	return requireRow(res, err, ErrNotFound)
}
