package server

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"

	"takvim/internal/store"
)

const (
	cookieName    = "takvim_session"
	sessionLength = 180 * 24 * time.Hour

	argonMemory  = 19 * 1024 // KiB
	argonTime    = 2
	argonThreads = 1

	MinPassword = 6
	maxPassword = 1024

	maxFailures   = 10
	failureWindow = 15 * time.Minute
)

// HashPassword parolayı ayarlarıyla birlikte saklanabilecek metne çevirir.
func HashPassword(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, 32)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
}

func checkPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var memory, iterations uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &threads); err != nil {
		return false
	}
	salt, saltErr := base64.RawStdEncoding.DecodeString(parts[4])
	want, keyErr := base64.RawStdEncoding.DecodeString(parts[5])
	if saltErr != nil || keyErr != nil || len(want) == 0 {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, iterations, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// limiter bir adresten gelen başarısız girişleri sınırlar.
type limiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
}

func (l *limiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, times := range l.failures {
		for len(times) > 0 && now.Sub(times[0]) > failureWindow {
			times = times[1:]
		}
		if len(times) == 0 {
			delete(l.failures, k)
		} else {
			l.failures[k] = times
		}
	}
	if len(l.failures[key]) >= maxFailures {
		return false
	}
	// Deneme baştan sayılır; aynı anda gelen istekler sınırı aşamaz. Başarılı giriş sayacı siler.
	l.failures[key] = append(l.failures[key], now)
	return true
}

func (l *limiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, key)
}

// clientIP isteği gönderen adresi verir. İstek aynı makinedeki ters vekilden (Caddy) geliyorsa
// gerçek adres X-Forwarded-For'un son değeridir: onu vekil ekler, öncekileri istemci uydurabilir.
// Başka yerden gelen isteğin başlığına güvenilmez.
func clientIP(r *http.Request) string {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	peer, err := netip.ParseAddr(host)
	if err != nil || !peer.Unmap().IsLoopback() {
		return host
	}
	forwarded := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
	last := strings.TrimSpace(forwarded[strings.LastIndex(forwarded, ",")+1:])
	if ip, err := netip.ParseAddr(last); err == nil {
		return ip.Unmap().String()
	}
	return host
}

func tokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func setCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	var body struct{ Email, Password string }
	if err := decode(r, &body); err != nil {
		return err
	}
	ip := clientIP(r)
	now := s.now()
	if !s.limiter.allow(ip, now) {
		return apiError{http.StatusTooManyRequests, "too_many_attempts"}
	}
	user, err := s.store.UserByEmail(r.Context(), strings.TrimSpace(body.Email))
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	// Hesap yoksa da aynı iş yapılır; yanıt süresi hesabın varlığını ele vermez.
	hash := s.dummyHash
	if err == nil {
		hash = user.PasswordHash
	}
	if !s.passwordMatches(body.Password, hash) || err != nil {
		return apiError{http.StatusUnauthorized, "bad_credentials"}
	}
	s.limiter.reset(ip)
	return s.startSession(w, r, user)
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, user store.User) error {
	token := rand.Text()
	if err := s.store.CreateSession(r.Context(), user.ID, tokenHash(token), s.now().Add(sessionLength)); err != nil {
		return err
	}
	setCookie(w, token, int(sessionLength.Seconds()))
	return respond(w, me(user))
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) error {
	if c, err := r.Cookie(cookieName); err == nil {
		if err := s.store.DeleteSession(r.Context(), tokenHash(c.Value)); err != nil {
			return err
		}
	}
	setCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type authed func(http.ResponseWriter, *http.Request, store.User) error

// auth tarayıcı oturumunu veya erişim anahtarını kabul eder.
func (s *Server) auth(next authed) handler {
	session := s.session(next)
	return func(w http.ResponseWriter, r *http.Request) error {
		key := bearer(r)
		if key == "" {
			return session(w, r)
		}
		user, err := s.store.UserByKey(r.Context(), tokenHash(key), s.now())
		if errors.Is(err, store.ErrNotFound) {
			return apiError{http.StatusUnauthorized, "bad_key"}
		} else if err != nil {
			return err
		}
		return next(w, r, user)
	}
}

// session yalnızca tarayıcı oturumunu kabul eder: anahtarla hesap, parola veya başka anahtar yönetilemez.
func (s *Server) session(next authed) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		c, err := r.Cookie(cookieName)
		if err != nil {
			return apiError{http.StatusUnauthorized, "login_required"}
		}
		user, err := s.store.UserBySession(r.Context(), tokenHash(c.Value), s.now())
		if errors.Is(err, store.ErrNotFound) {
			return apiError{http.StatusUnauthorized, "login_required"}
		} else if err != nil {
			return err
		}
		return next(w, r, user)
	}
}
