package server

import (
	"crypto/rand"
	"errors"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"takvim/internal/store"
)

const inviteLength = 7 * 24 * time.Hour

// normalizeCode elle yazılan kodu eşitler: boşluk, tire ve küçük harf fark etmez.
func normalizeCode(code string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return r - 'a' + 'A'
		case r == 'ı' || r == 'İ':
			return 'I'
		case r >= 'A' && r <= 'Z' || r >= '0' && r <= '9':
			return r
		}
		return -1
	}, code)
}

func validPassword(password string) bool {
	return utf8.RuneCountInString(password) >= MinPassword && len(password) <= maxPassword
}

// hash parola özetini, aynı anda çalışan özet sayısını sınırlayarak hesaplar.
func (s *Server) hash(password string) string {
	s.hashing <- struct{}{}
	defer func() { <-s.hashing }()
	return HashPassword(password)
}

func (s *Server) passwordMatches(password, hash string) bool {
	s.hashing <- struct{}{}
	defer func() { <-s.hashing }()
	return len(password) <= maxPassword && checkPassword(password, hash)
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) error {
	var body struct{ Email, Password, Invite string }
	if err := decode(r, &body); err != nil {
		return err
	}
	key := "register " + clientIP(r)
	if !s.limiter.allow(key, s.now()) {
		return apiError{http.StatusTooManyRequests, "too_many_attempts"}
	}
	email := strings.TrimSpace(body.Email)
	if a, err := mail.ParseAddress(email); err != nil || a.Address != email || len(email) > 254 {
		return apiError{http.StatusUnprocessableEntity, "invalid_email"}
	}
	if !validPassword(body.Password) {
		return apiError{http.StatusUnprocessableEntity, "weak_password"}
	}
	badInvite := apiError{http.StatusForbidden, "bad_invite"}
	code := tokenHash(normalizeCode(body.Invite))
	if ok, err := s.store.InviteValid(r.Context(), code, s.now()); err != nil {
		return err
	} else if !ok {
		return badInvite
	}
	err := s.store.Register(r.Context(), email, s.hash(body.Password), code, s.now())
	switch {
	case errors.Is(err, store.ErrNotFound):
		return badInvite
	case errors.Is(err, store.ErrExists):
		return apiError{http.StatusConflict, "email_taken"}
	case err != nil:
		return err
	}
	s.limiter.reset(key)
	user, err := s.store.UserByEmail(r.Context(), email)
	if err != nil {
		return err
	}
	return s.startSession(w, r, user)
}

func (s *Server) createInvite(w http.ResponseWriter, r *http.Request, u store.User) error {
	if !u.Owner {
		return apiError{http.StatusForbidden, "owner_only"}
	}
	code := rand.Text()[:12] // 60 bit; deneme sayısı da sınırlı
	if err := s.store.CreateInvite(r.Context(), u.ID, tokenHash(code), s.now(), s.now().Add(inviteLength)); err != nil {
		return err
	}
	return respond(w, map[string]string{"code": code[:4] + "-" + code[4:8] + "-" + code[8:]})
}

func (s *Server) listInvites(w http.ResponseWriter, r *http.Request, u store.User) error {
	invites, err := s.store.Invites(r.Context(), u.ID, s.now())
	if err != nil {
		return err
	}
	type row struct {
		ID        int64  `json:"id"`
		CreatedAt string `json:"createdAt"`
		ExpiresAt string `json:"expiresAt"`
	}
	rows := []row{}
	for _, v := range invites {
		rows = append(rows, row{v.ID, local(v.CreatedAt), local(v.ExpiresAt)})
	}
	return respond(w, rows)
}

func (s *Server) deleteInvite(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return store.ErrNotFound
	}
	if err := s.store.DeleteInvite(r.Context(), u.ID, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// confirmPassword açık kalmış bir oturumla hesabın ele geçirilmesini önler.
func (s *Server) confirmPassword(u store.User, password string) error {
	key := "password " + u.ID
	if !s.limiter.allow(key, s.now()) {
		return apiError{http.StatusTooManyRequests, "too_many_attempts"}
	}
	if !s.passwordMatches(password, u.PasswordHash) {
		return apiError{http.StatusForbidden, "wrong_password"}
	}
	s.limiter.reset(key)
	return nil
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, u store.User) error {
	var body struct{ Current, Next string }
	if err := decode(r, &body); err != nil {
		return err
	}
	if !validPassword(body.Next) {
		return apiError{http.StatusUnprocessableEntity, "weak_password"}
	}
	if err := s.confirmPassword(u, body.Current); err != nil {
		return err
	}
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return err
	}
	if err := s.store.ChangePassword(r.Context(), u.ID, s.hash(body.Next), tokenHash(cookie.Value)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) deleteAccount(w http.ResponseWriter, r *http.Request, u store.User) error {
	var body struct{ Password string }
	if err := decode(r, &body); err != nil {
		return err
	}
	if err := s.confirmPassword(u, body.Password); err != nil {
		return err
	}
	if err := s.store.DeleteUser(r.Context(), u.ID); err != nil {
		return err
	}
	setCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
	return nil
}
