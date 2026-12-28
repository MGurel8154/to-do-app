// Package store, kalıcı veriyi SQLite'ta tutar. Her sorgu kullanıcı kimliğiyle sınırlıdır.
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

// migrations sırayla uygulanır; uygulanan sayısı PRAGMA user_version'da durur.
// Yayımlanmış bir adım değiştirilmez, sona yenisi eklenir.
var migrations = []func(*Store, *sql.Tx) error{
	func(_ *Store, tx *sql.Tx) error { _, err := tx.Exec(schema); return err },
	fixedZone,
	func(_ *Store, tx *sql.Tx) error { return addPosition(tx) },
	addPush,
	addLastItem,
	addInvites,
	addKeys,
	addOAuth,
	addIndexes,
}

var (
	ErrNotFound = errors.New("not_found")
	ErrConflict = errors.New("conflict")
	ErrExists   = errors.New("already_exists")
)

const retention = 30 * 24 * time.Hour

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	// Dosyayı önce biz açarız ki takvim yalnızca sahibi tarafından okunabilsin.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	f.Close()

	query := url.Values{
		"_pragma": {"foreign_keys(1)", "journal_mode(WAL)", "busy_timeout(5000)"},
		"_txlock": {"immediate"},
	}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Opaque: (&url.URL{Path: path}).EscapedPath(), RawQuery: query.Encode()}).String())
	if err != nil {
		return nil, err
	}
	s := &Store{db}
	if err := s.backupBeforeMigration(path); err != nil {
		db.Close()
		return nil, fmt.Errorf("yedek alınamadı: %w", err)
	}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	return s.tx(context.Background(), func(tx *sql.Tx) error {
		var version int
		if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
			return err
		}
		if version > len(migrations) {
			return fmt.Errorf("veritabanı sürümü (%d) bu programdan yeni", version)
		}
		for _, step := range migrations[version:] {
			if err := step(s, tx); err != nil {
				return err
			}
		}
		_, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", len(migrations)))
		return err
	})
}

func (s *Store) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func NewID() string { return rand.Text() }

// Cleanup süresi dolan oturumları, 30 günden eski silinmiş öğeleri, kategorileri ve geçmişi kaldırır.
func (s *Store) Cleanup(ctx context.Context, now time.Time) error {
	old := now.Add(-retention).Unix()
	return s.tx(ctx, func(tx *sql.Tx) error {
		for _, q := range []struct {
			sql string
			arg int64
		}{
			{"DELETE FROM sessions WHERE expires_at <= ?", now.Unix()},
			{"DELETE FROM invites WHERE expires_at <= ?", now.Unix()},
			{"DELETE FROM oauth_tokens WHERE expires_at <= ?", now.Unix()},
			{"DELETE FROM oauth_grants WHERE redeemed = 0 AND code_expires <= ?", now.Unix()},
			// Yenileme kodu kalmayan izin bir daha kullanılamaz.
			{"DELETE FROM oauth_grants WHERE redeemed = 1 AND created_at <= ? AND id NOT IN (SELECT grant_id FROM oauth_tokens WHERE refresh = 1)", now.Unix()},
			{"DELETE FROM oauth_clients WHERE created_at < ? AND id NOT IN (SELECT client_id FROM oauth_grants)", old},
			{"DELETE FROM history WHERE created_at < ?", old},
			{"DELETE FROM items WHERE deleted_at > 0 AND deleted_at < ?", old},
			// Öğeler silinmiş kategoriyi göstermeye devam eder; bağ kopmadan kategori silinemez.
			{"UPDATE items SET category_id = NULL WHERE category_id IN (SELECT id FROM categories WHERE deleted_at > 0 AND deleted_at < ?)", old},
			{"DELETE FROM categories WHERE deleted_at > 0 AND deleted_at < ?", old},
		} {
			if _, err := tx.ExecContext(ctx, q.sql, q.arg); err != nil {
				return err
			}
		}
		return nil
	})
}
