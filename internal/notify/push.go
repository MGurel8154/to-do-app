// Package notify zamanı gelen hatırlatmaları cihazlara Web Push ile yollar.
package notify

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"takvim/internal/store"
)

const (
	recordSize = 4096
	timeToLive = "43200" // saniye: telefon kapalıysa bildirim servisi bu kadar bekletir
)

var (
	errGone  = errors.New("abonelik artık yok")
	errRetry = errors.New("geçici hata")

	b64 = base64.RawURLEncoding
)

// services bilinen bildirim servisleridir. Sunucu başka adrese istek atmaz; böylece
// abonelik adresi, sunucuyu iç ağdaki bir yere istek atmaya zorlamak için kullanılamaz.
var services = []string{
	"web.push.apple.com", "fcm.googleapis.com", "updates.push.services.mozilla.com", ".notify.windows.com",
}

// Valid aboneliğin tanınan bir servise ait olduğunu ve anahtarlarının okunabildiğini denetler.
func Valid(sub store.Subscription) bool {
	u, err := url.Parse(sub.Endpoint)
	if err != nil || u.Scheme != "https" || u.Port() != "" || u.User != nil || len(sub.Endpoint) > 2000 {
		return false
	}
	known := slices.ContainsFunc(services, func(s string) bool {
		return u.Host == s || strings.HasPrefix(s, ".") && strings.HasSuffix(u.Host, s)
	})
	_, _, err = subscriberKeys(sub)
	return known && err == nil
}

func subscriberKeys(sub store.Subscription) (*ecdh.PublicKey, []byte, error) {
	raw, err := b64.DecodeString(sub.P256dh)
	if err != nil {
		return nil, nil, err
	}
	public, err := ecdh.P256().NewPublicKey(raw)
	if err != nil {
		return nil, nil, err
	}
	auth, err := b64.DecodeString(sub.Auth)
	if err == nil && len(auth) != 16 {
		err = errors.New("auth 16 bayt olmalı")
	}
	return public, auth, err
}

// encrypt içeriği yalnızca o cihazın açabileceği biçimde şifreler (RFC 8291 ve RFC 8188).
// Aradaki bildirim servisi içeriği okuyamaz.
func encrypt(message []byte, sub store.Subscription, local *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	remote, auth, err := subscriberKeys(sub)
	if err != nil {
		return nil, err
	}
	shared, err := local.ECDH(remote)
	if err != nil {
		return nil, err
	}
	localPublic := local.PublicKey().Bytes()
	info := "WebPush: info\x00" + string(remote.Bytes()) + string(localPublic)
	secret, err := hkdf.Key(sha256.New, shared, auth, info, 32)
	if err != nil {
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, secret, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, secret, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	body := binary.BigEndian.AppendUint32(slices.Clone(salt), recordSize)
	body = append(body, byte(len(localPublic)))
	body = append(body, localPublic...)
	body = gcm.Seal(body, nonce, append(slices.Clone(message), 2), nil) // 2: son parça işareti
	if len(body) > recordSize {
		return nil, errors.New("bildirim çok uzun")
	}
	return body, nil
}

// authorization isteğin bu sunucudan geldiğini kanıtlayan imzalı başlıktır (VAPID, RFC 8292).
func (n *Notifier) authorization(sub store.Subscription, now time.Time) (string, error) {
	u, err := url.Parse(sub.Endpoint)
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(map[string]any{
		"aud": u.Scheme + "://" + u.Host, "exp": now.Add(12 * time.Hour).Unix(), "sub": sub.Origin,
	})
	if err != nil {
		return "", err
	}
	token := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64.EncodeToString(claims)
	hash := sha256.Sum256([]byte(token))
	r, s, err := ecdsa.Sign(rand.Reader, n.key, hash[:])
	if err != nil {
		return "", err
	}
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	s.FillBytes(signature[32:])
	return "vapid t=" + token + "." + b64.EncodeToString(signature) + ", k=" + n.PublicKey, nil
}

func (n *Notifier) send(ctx context.Context, sub store.Subscription, message []byte) error {
	local, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	body, err := encrypt(message, sub, local, salt)
	if err != nil {
		return err
	}
	authorization, err := n.authorization(sub, time.Now())
	if err != nil {
		return err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("abonelik adresi geçersiz")
	}
	r.Header.Set("Authorization", authorization)
	r.Header.Set("Content-Encoding", "aes128gcm")
	r.Header.Set("Content-Type", "application/octet-stream")
	r.Header.Set("TTL", timeToLive)
	r.Header.Set("Urgency", "high")
	response, err := n.client.Do(r)
	if err != nil {
		// url.Error abonelik adresini de yazar; günlüğe yalnızca nedeni geçsin.
		var failed *url.Error
		if errors.As(err, &failed) {
			err = failed.Err
		}
		return fmt.Errorf("%w: %w", errRetry, err)
	}
	defer response.Body.Close()
	switch code := response.StatusCode; {
	case code >= 200 && code < 300:
		return nil
	case code == http.StatusNotFound || code == http.StatusGone:
		return errGone
	case code == http.StatusTooManyRequests || code >= 500:
		return fmt.Errorf("%w: %s", errRetry, response.Status)
	default:
		reason, _ := io.ReadAll(io.LimitReader(response.Body, 200))
		return fmt.Errorf("bildirim servisi reddetti: %s %q", response.Status, reason)
	}
}

func parseKey(raw []byte) (*ecdsa.PrivateKey, string, error) {
	key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		return nil, "", err
	}
	public, err := key.PublicKey.Bytes()
	return key, b64.EncodeToString(public), err
}
