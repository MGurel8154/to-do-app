package server

import (
	"log/slog"
	"net/http"
	"slices"

	"takvim/internal/notify"
	"takvim/internal/store"
)

func (s *Server) pushKey(w http.ResponseWriter, _ *http.Request, _ store.User) error {
	return respond(w, map[string]string{"key": s.notifier.PublicKey})
}

// subscribe bu cihazı, açık oturumu sürdükçe bildirim alacaklar arasına ekler.
func (s *Server) subscribe(w http.ResponseWriter, r *http.Request, u store.User) error {
	var body struct{ Endpoint, P256dh, Auth string }
	if err := decode(r, &body); err != nil {
		return err
	}
	sub := store.Subscription{
		UserID: u.ID, Endpoint: body.Endpoint, P256dh: body.P256dh, Auth: body.Auth, Origin: "https://" + r.Host,
	}
	if !notify.Valid(sub) {
		return apiError{http.StatusBadRequest, "push_unsupported"}
	}
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return err
	}
	if err := s.store.SaveSubscription(r.Context(), tokenHash(cookie.Value), sub); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) unsubscribe(w http.ResponseWriter, r *http.Request, u store.User) error {
	var body struct{ Endpoint string }
	if err := decode(r, &body); err != nil {
		return err
	}
	if err := s.store.DeleteSubscription(r.Context(), u.ID, body.Endpoint); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) testPush(w http.ResponseWriter, r *http.Request, u store.User) error {
	var body struct{ Endpoint string }
	if err := decode(r, &body); err != nil {
		return err
	}
	subs, err := s.store.Subscriptions(r.Context(), s.now())
	if err != nil {
		return err
	}
	i := slices.IndexFunc(subs, func(v store.Subscription) bool { return v.UserID == u.ID && v.Endpoint == body.Endpoint })
	if i < 0 {
		return apiError{http.StatusNotFound, "push_missing"}
	}
	if err := s.notifier.Test(r.Context(), subs[i]); err != nil {
		slog.Error("deneme bildirimi gönderilemedi", "err", err)
		return apiError{http.StatusBadGateway, "push_failed"}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
