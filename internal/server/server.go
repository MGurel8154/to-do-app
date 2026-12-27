// Package server, web arayüzünün (ileride CLI ve MCP'nin) kullandığı HTTP API'sidir.
package server

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"takvim/internal/ics"
	"takvim/internal/notify"
	"takvim/internal/planner"
	"takvim/internal/store"
)

const (
	maxBody   = 1 << 20
	maxImport = 20 << 20
	maxDays   = 62
)

type Server struct {
	store     *store.Store
	notifier  *notify.Notifier
	limiter   limiter
	hashing   chan struct{} // aynı anda en çok iki parola özeti: bellek sınırı
	dummyHash string
	now       func() time.Time
}

type apiError struct {
	status int
	code   string
}

func (e apiError) Error() string { return e.code }

type handler func(http.ResponseWriter, *http.Request) error

func (h handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	err := h(w, r)
	if err == nil {
		return
	}
	var api apiError
	var rule planner.Error
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &api):
	case errors.As(err, &tooLarge):
		api = apiError{http.StatusRequestEntityTooLarge, "too_large"}
	case errors.As(err, &rule):
		api = apiError{http.StatusUnprocessableEntity, rule.Error()}
	case errors.Is(err, store.ErrNotFound):
		api = apiError{http.StatusNotFound, "not_found"}
	case errors.Is(err, store.ErrTooMany):
		api = apiError{http.StatusUnprocessableEntity, "too_many"}
	case errors.Is(err, store.ErrConflict):
		api = apiError{http.StatusConflict, "conflict"}
	case r.Context().Err() != nil:
		return
	default:
		slog.Error("istek başarısız", "method", r.Method, "path", r.URL.Path, "err", err)
		api = apiError{http.StatusInternalServerError, "internal"}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(api.status)
	json.NewEncoder(w).Encode(map[string]string{"error": api.code})
}

func respond(w http.ResponseWriter, value any) error {
	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(value)
}

func decode(r *http.Request, target any) error {
	if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t != "application/json" {
		return apiError{http.StatusUnsupportedMediaType, "json_required"}
	}
	d := json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxBody))
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return err
		}
		return apiError{http.StatusBadRequest, "bad_json"}
	}
	return nil
}

// New web dosyalarını ve API'yi tek adresten sunan işleyiciyi kurar.
func New(st *store.Store, notifier *notify.Notifier, web fs.FS) http.Handler {
	return newServer(st, notifier, time.Now).routes(web)
}

func newServer(st *store.Store, notifier *notify.Notifier, now func() time.Time) *Server {
	return &Server{
		store: st, notifier: notifier, now: now, dummyHash: HashPassword("kullanılmayan parola"),
		limiter: limiter{failures: map[string][]time.Time{}}, hashing: make(chan struct{}, 2),
	}
}

func (s *Server) routes(web fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST /api/login", handler(s.login))
	mux.Handle("POST /api/register", handler(s.register))
	mux.Handle("POST /api/logout", handler(s.logout))
	for pattern, h := range map[string]authed{
		"GET /api/me":                         func(w http.ResponseWriter, _ *http.Request, u store.User) error { return respond(w, me(u)) },
		"GET /api/view":                       s.view,
		"POST /api/items":                     s.createItem,
		"GET /api/items/{id}":                 s.item,
		"PATCH /api/items/{id}":               s.editItem,
		"DELETE /api/items/{id}":              s.deleteItem,
		"POST /api/items/{id}/done":           s.setDone,
		"POST /api/items/{id}/subtasks/{sub}": s.setSubtaskDone,
		"POST /api/undo/{id}":                 s.undo,
		"POST /api/items/{id}/move":           s.move,
		"POST /api/items/{id}/restore":        s.restore,
		"GET /api/trash":                      s.trash,
		"GET /api/search":                     s.search,
		"POST /api/categories":                s.createCategory,
		"PUT /api/categories/{id}":            s.updateCategory,
		"DELETE /api/categories/{id}":         s.deleteCategory,
		"POST /api/import":                    s.importICS,
		"GET /api/reminders":                  s.countReminders,
		"DELETE /api/reminders":               s.clearReminders,
		"POST /api/reminders/reset":           s.resetReminders,
	} {
		mux.Handle(pattern, s.auth(h))
	}
	for pattern, h := range map[string]authed{
		"POST /api/password":           s.changePassword,
		"POST /api/account/delete":     s.deleteAccount,
		"GET /api/invites":             s.listInvites,
		"POST /api/invites":            s.createInvite,
		"DELETE /api/invites/{id}":     s.deleteInvite,
		"GET /api/push":                s.pushKey,
		"POST /api/push":               s.subscribe,
		"DELETE /api/push":             s.unsubscribe,
		"POST /api/push/test":          s.testPush,
		"GET /api/keys":                s.listKeys,
		"POST /api/keys":               s.createKey,
		"DELETE /api/keys/{id}":        s.deleteKey,
		"GET /api/authorize":           s.authorizeInfo,
		"POST /api/authorize":          s.authorize,
		"GET /api/connections":         s.listConnections,
		"DELETE /api/connections/{id}": s.deleteConnection,
	} {
		mux.Handle(pattern, s.session(h))
	}
	mux.Handle("/api/", handler(func(http.ResponseWriter, *http.Request) error {
		return apiError{http.StatusNotFound, "not_found"}
	}))
	mux.Handle("/mcp", s.mcpHandler())
	mux.Handle("GET "+resourcePath, handler(s.resourceMetadata))
	mux.Handle("GET "+resourcePath+"/mcp", handler(s.resourceMetadata))
	mux.Handle("GET /.well-known/oauth-authorization-server", handler(s.authServerMetadata))
	mux.Handle("POST /oauth/register", oauthHandler(s.registerClient))
	mux.Handle("POST /oauth/token", oauthHandler(s.token))
	files := staticFiles(web)
	// İzin ekranı da aynı sayfadır; hangisinin açılacağına arayüz adrese bakarak karar verir.
	mux.HandleFunc("GET /oauth/authorize", func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/"
		files.ServeHTTP(w, r)
	})
	mux.Handle("/", files)
	return securityHeaders(http.NewCrossOriginProtection().Handler(mux))
}

func staticFiles(web fs.FS) http.Handler {
	mime.AddExtensionType(".webmanifest", "application/manifest+json")
	files := http.FileServerFS(web)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Vite, assets altındaki adlara içerik özeti koyar; gerisi her açılışta doğrulanır.
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

func me(u store.User) map[string]any { return map[string]any{"email": u.Email, "owner": u.Owner} }

func local(unix int64) string { return time.Unix(unix, 0).In(planner.Zone).Format(planner.LocalLayout) }

func (s *Server) view(w http.ResponseWriter, r *http.Request, u store.User) error {
	from, fromErr := time.ParseInLocation(planner.DateLayout, r.FormValue("from"), planner.Zone)
	to, toErr := time.ParseInLocation(planner.DateLayout, r.FormValue("to"), planner.Zone)
	if fromErr != nil || toErr != nil || !from.Before(to) || to.Sub(from) > maxDays*24*time.Hour {
		return apiError{http.StatusBadRequest, "bad_range"}
	}
	now := s.now()
	items, err := s.store.Visible(r.Context(), u.ID, from, to, now)
	if err != nil {
		return err
	}
	categories, err := s.store.Categories(r.Context(), u.ID)
	if err != nil {
		return err
	}
	last, err := s.store.LastCategory(r.Context(), u.ID)
	if err != nil {
		return err
	}
	reminders, err := s.store.LastReminders(r.Context(), u.ID)
	if err != nil {
		return err
	}
	// Bugün ve Yarın listeleri, takvimde hangi dönem açık olursa olsun doludur.
	today, tomorrow := planner.Day(now)
	near, err := s.store.Visible(r.Context(), u.ID, today, tomorrow.AddDate(0, 0, 1), now)
	if err != nil {
		return err
	}
	// Tümü listesi yalnızca açıkken istenir; her yenilemede bütün takvim taşınmaz.
	var all []planner.Entry
	if r.FormValue("all") == "1" {
		everything, err := s.store.All(r.Context(), u.ID)
		if err != nil {
			return err
		}
		all = planner.OpenTasks(everything, now)
	}
	return respond(w, map[string]any{
		"today": planner.Planned(near, today, now), "tomorrow": planner.Planned(near, tomorrow, now), "all": all,
		"entries": planner.Entries(items, from, to, now), "categories": categories, "lastCategoryId": last, "lastReminders": reminders,
	})
}

func (s *Server) createItem(w http.ResponseWriter, r *http.Request, u store.User) error {
	var p planner.Patch
	if err := decode(r, &p); err != nil {
		return err
	}
	reminders, err := s.store.LastReminders(r.Context(), u.ID)
	if err != nil {
		return err
	}
	it, err := planner.New(p, reminders, store.NewID)
	if err != nil {
		return err
	}
	result, err := s.store.Add(r.Context(), u.ID, it)
	if err != nil {
		return err
	}
	return respond(w, struct {
		store.Result
		ID string `json:"id"`
	}{result, it.ID})
}

// item bildirimden açılan öğeyi verir.
func (s *Server) item(w http.ResponseWriter, r *http.Request, u store.User) error {
	it, err := s.store.Item(r.Context(), u.ID, r.PathValue("id"))
	if err != nil {
		return err
	}
	entry, ok := it.EntryOn(r.FormValue("occurrence"), s.now())
	if !ok {
		return store.ErrNotFound
	}
	return respond(w, entry)
}

// target serideki günü, kapsamı ve istemcinin gördüğü sürümü taşır.
type target struct {
	Occurrence string        `json:"occurrence"`
	Scope      planner.Scope `json:"scope"`
	Version    int           `json:"version"`
}

func (s *Server) update(w http.ResponseWriter, r *http.Request, u store.User, version int, fn func(planner.Item) ([]planner.Item, error)) error {
	result, err := s.store.Update(r.Context(), u.ID, r.PathValue("id"), version, fn)
	if err != nil {
		return err
	}
	return respond(w, result)
}

func (s *Server) editItem(w http.ResponseWriter, r *http.Request, u store.User) error {
	var body struct {
		target
		Changes planner.Patch `json:"changes"`
	}
	if err := decode(r, &body); err != nil {
		return err
	}
	return s.update(w, r, u, body.Version, func(it planner.Item) ([]planner.Item, error) {
		return planner.Edit(it, body.Changes, body.Scope, body.Occurrence, store.NewID)
	})
}

func (s *Server) deleteItem(w http.ResponseWriter, r *http.Request, u store.User) error {
	var body target
	if err := decode(r, &body); err != nil {
		return err
	}
	return s.update(w, r, u, body.Version, func(it planner.Item) ([]planner.Item, error) {
		return planner.Delete(it, body.Scope, body.Occurrence, s.now())
	})
}

type doneBody struct {
	Occurrence string `json:"occurrence"`
	Done       bool   `json:"done"`
}

func (s *Server) setDone(w http.ResponseWriter, r *http.Request, u store.User) error {
	var body doneBody
	if err := decode(r, &body); err != nil {
		return err
	}
	return s.update(w, r, u, 0, func(it planner.Item) ([]planner.Item, error) {
		return planner.SetDone(it, body.Occurrence, body.Done, s.now())
	})
}

func (s *Server) setSubtaskDone(w http.ResponseWriter, r *http.Request, u store.User) error {
	var body doneBody
	if err := decode(r, &body); err != nil {
		return err
	}
	return s.update(w, r, u, 0, func(it planner.Item) ([]planner.Item, error) {
		return planner.SetSubtaskDone(it, body.Occurrence, r.PathValue("sub"), body.Done)
	})
}

func (s *Server) undo(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return store.ErrNotFound
	}
	result, err := s.store.Undo(r.Context(), u.ID, id)
	if err != nil {
		return err
	}
	return respond(w, result)
}

func (s *Server) move(w http.ResponseWriter, r *http.Request, u store.User) error {
	var body struct {
		After string `json:"after"`
	}
	if err := decode(r, &body); err != nil {
		return err
	}
	result, err := s.store.Move(r.Context(), u.ID, r.PathValue("id"), body.After)
	if err != nil {
		return err
	}
	return respond(w, result)
}

func (s *Server) restore(w http.ResponseWriter, r *http.Request, u store.User) error {
	result, err := s.store.Restore(r.Context(), u.ID, r.PathValue("id"))
	if err != nil {
		return err
	}
	return respond(w, result)
}

func (s *Server) trash(w http.ResponseWriter, r *http.Request, u store.User) error {
	items, err := s.store.Trash(r.Context(), u.ID)
	if err != nil {
		return err
	}
	type row struct {
		ID        string `json:"id"`
		Title     string `json:"title"`
		Start     string `json:"start"`
		AllDay    bool   `json:"allDay"`
		Repeats   bool   `json:"repeats"`
		DeletedOn string `json:"deletedOn"`
	}
	rows := []row{}
	for _, it := range items {
		rows = append(rows, row{it.ID, it.Title, it.Start, it.AllDay, it.Recurrence != nil, local(it.DeletedAt)})
	}
	return respond(w, rows)
}

func (s *Server) search(w http.ResponseWriter, r *http.Request, u store.User) error {
	query := r.FormValue("q")
	if len(query) > 200 {
		return planner.ErrInvalid
	}
	items, err := s.store.All(r.Context(), u.ID)
	if err != nil {
		return err
	}
	return respond(w, planner.Search(items, query, s.now()))
}

var colors = []string{"red", "amber", "green", "blue", "violet", "rose", "gray"}

func decodeCategory(r *http.Request) (name, color string, err error) {
	var body struct{ Name, Color string }
	if err := decode(r, &body); err != nil {
		return "", "", err
	}
	name = strings.TrimSpace(body.Name)
	if name == "" || len(name) > 200 || !slices.Contains(colors, body.Color) {
		return "", "", planner.ErrInvalid
	}
	return name, body.Color, nil
}

func (s *Server) createCategory(w http.ResponseWriter, r *http.Request, u store.User) error {
	name, color, err := decodeCategory(r)
	if err != nil {
		return err
	}
	c, err := s.store.CreateCategory(r.Context(), u.ID, name, color)
	if err != nil {
		return err
	}
	return respond(w, c)
}

func (s *Server) updateCategory(w http.ResponseWriter, r *http.Request, u store.User) error {
	name, color, err := decodeCategory(r)
	if err != nil {
		return err
	}
	if err := s.store.UpdateCategory(r.Context(), u.ID, r.PathValue("id"), name, color); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) deleteCategory(w http.ResponseWriter, r *http.Request, u store.User) error {
	if err := s.store.DeleteCategory(r.Context(), u.ID, r.PathValue("id"), s.now()); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// importICS commit=1 yoksa yalnızca önizleme döndürür.
func (s *Server) importICS(w http.ResponseWriter, r *http.Request, u store.User) error {
	items, skipped, err := ics.Parse(http.MaxBytesReader(w, r.Body, maxImport), store.NewID)
	var tooLarge *http.MaxBytesError
	if err != nil && !errors.As(err, &tooLarge) {
		return apiError{http.StatusUnprocessableEntity, "not_a_calendar"}
	} else if err != nil {
		return err
	}
	known, err := s.store.ICalUIDs(r.Context(), u.ID)
	if err != nil {
		return err
	}
	total := len(items)
	items = slices.DeleteFunc(items, func(it planner.Item) bool { return known[it.ICalUID] })

	type row struct {
		Title   string `json:"title"`
		Start   string `json:"start"`
		AllDay  bool   `json:"allDay"`
		Repeats bool   `json:"repeats"`
	}
	response := struct {
		Items    []row          `json:"items"`
		Existing int            `json:"existing"`
		Skipped  []ics.Skip     `json:"skipped"`
		UndoID   int64          `json:"undoId"`
		Versions map[string]int `json:"versions"`
	}{Items: []row{}, Existing: total - len(items), Skipped: skipped}
	for _, it := range items {
		response.Items = append(response.Items, row{it.Title, it.Start, it.AllDay, it.Recurrence != nil})
	}
	if r.URL.Query().Get("commit") == "1" && len(items) > 0 {
		result, err := s.store.Create(r.Context(), u.ID, items)
		if err != nil {
			return err
		}
		response.UndoID, response.Versions = result.UndoID, result.Versions
	}
	return respond(w, response)
}
