package server

import (
	"crypto/rand"
	"net/http"
	"strconv"
	"strings"

	"takvim/internal/planner"
	"takvim/internal/store"
)

// keyPrefix anahtarın nereye ait olduğunu belli eder; yanlışlıkla paylaşılırsa tanınır.
const keyPrefix = "takvim_"

// bearer istekteki erişim anahtarını verir; yoksa boştur.
func bearer(r *http.Request) string {
	scheme, key, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(key)
}

func (s *Server) createKey(w http.ResponseWriter, r *http.Request, u store.User) error {
	var body struct{ Name string }
	if err := decode(r, &body); err != nil {
		return err
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || len(name) > 100 {
		return planner.ErrInvalid
	}
	key := keyPrefix + rand.Text()
	if err := s.store.CreateKey(r.Context(), u.ID, name, tokenHash(key), s.now()); err != nil {
		return err
	}
	return respond(w, map[string]string{"key": key})
}

func (s *Server) listKeys(w http.ResponseWriter, r *http.Request, u store.User) error {
	keys, err := s.store.Keys(r.Context(), u.ID)
	if err != nil {
		return err
	}
	type row struct {
		ID        int64  `json:"id"`
		Name      string `json:"name"`
		CreatedAt string `json:"createdAt"`
		UsedAt    string `json:"usedAt"`
	}
	rows := []row{}
	for _, k := range keys {
		v := row{ID: k.ID, Name: k.Name, CreatedAt: local(k.CreatedAt)}
		if k.UsedAt > 0 {
			v.UsedAt = local(k.UsedAt)
		}
		rows = append(rows, v)
	}
	return respond(w, rows)
}

func (s *Server) deleteKey(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return store.ErrNotFound
	}
	if err := s.store.DeleteKey(r.Context(), u.ID, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
