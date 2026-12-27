package server

import (
	"net/http"

	"takvim/internal/store"
)

func (s *Server) countReminders(w http.ResponseWriter, r *http.Request, u store.User) error {
	n, err := s.store.CountReminded(r.Context(), u.ID)
	if err != nil {
		return err
	}
	return respond(w, map[string]int{"items": n})
}

func (s *Server) clearReminders(w http.ResponseWriter, r *http.Request, u store.User) error {
	result, err := s.store.ClearReminders(r.Context(), u.ID)
	if err != nil {
		return err
	}
	return respond(w, result)
}

func (s *Server) resetReminders(w http.ResponseWriter, r *http.Request, u store.User) error {
	if err := s.store.ResetReminders(r.Context(), u.ID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
