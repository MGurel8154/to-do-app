package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"takvim/internal/planner"
	"takvim/internal/store"
)

const password = "uzun ve güvenli parola"

type client struct {
	t      *testing.T
	h      http.Handler
	cookie *http.Cookie
}

func setup(t *testing.T) (http.Handler, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test veri.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	hash := HashPassword(password)
	for _, email := range []string{"a@example.com", "b@example.com"} {
		if err := st.CreateUser(context.Background(), email, hash, "Europe/Istanbul"); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	return newServer(st, func() time.Time { return now }).routes(fstest.MapFS{"index.html": {Data: []byte("ok")}}), st
}

func (c *client) do(method, path, body string, out any) int {
	c.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if c.cookie != nil {
		r.AddCookie(c.cookie)
	}
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	for _, cookie := range w.Result().Cookies() {
		c.cookie = cookie
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			c.t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
	}
	return w.Code
}

func (c *client) must(method, path, body string, out any) {
	c.t.Helper()
	var raw json.RawMessage
	if code := c.do(method, path, body, &raw); code != 200 {
		c.t.Fatalf("%s %s: %d %s", method, path, code, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			c.t.Fatal(err)
		}
	}
}

func signIn(t *testing.T, h http.Handler, email string) *client {
	c := &client{t: t, h: h}
	c.must("POST", "/api/login", `{"email":"`+email+`","password":"`+password+`"}`, nil)
	return c
}

func (c *client) entries() []planner.Entry {
	c.t.Helper()
	var v struct{ Entries []planner.Entry }
	c.must("GET", "/api/view?from=2026-12-21&to=2026-12-28", "", &v)
	return v.Entries
}

type created struct {
	ID       string
	UndoID   int64
	Versions map[string]int
}

func TestLogin(t *testing.T) {
	h, _ := setup(t)
	c := &client{t: t, h: h}
	if code := c.do("GET", "/api/view?from=2026-12-21&to=2026-12-28", "", nil); code != 401 {
		t.Fatalf("girişsiz erişim: %d", code)
	}
	for i := range maxFailures {
		if code := c.do("POST", "/api/login", `{"email":"a@example.com","password":"yanlış"}`, nil); code != 401 {
			t.Fatalf("deneme %d: %d", i, code)
		}
	}
	if code := c.do("POST", "/api/login", `{"email":"a@example.com","password":"`+password+`"}`, nil); code != 429 {
		t.Fatalf("sınır uygulanmadı: %d", code)
	}
}

func TestSessionLifecycle(t *testing.T) {
	h, st := setup(t)
	c := signIn(t, h, "A@example.com")
	if !c.cookie.HttpOnly || !c.cookie.Secure || c.cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("çerez zayıf: %+v", c.cookie)
	}
	old := *c.cookie
	c.do("POST", "/api/logout", "", nil)
	c.cookie = &old
	if code := c.do("GET", "/api/me", "", nil); code != 401 {
		t.Fatalf("çıkıştan sonra oturum açık: %d", code)
	}
	c = signIn(t, h, "a@example.com")
	if err := st.SetPassword(context.Background(), "a@example.com", HashPassword("başka")); err != nil {
		t.Fatal(err)
	}
	if code := c.do("GET", "/api/me", "", nil); code != 401 {
		t.Fatalf("parola değişince oturum açık kaldı: %d", code)
	}
}

func TestCrossSiteRequestIsRejected(t *testing.T) {
	h, _ := setup(t)
	c := signIn(t, h, "a@example.com")
	r := httptest.NewRequest("POST", "/api/import?commit=1", strings.NewReader("BEGIN:VCALENDAR\nEND:VCALENDAR"))
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	r.AddCookie(c.cookie)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}

func TestUsersAreIsolated(t *testing.T) {
	h, _ := setup(t)
	a, b := signIn(t, h, "a@example.com"), signIn(t, h, "b@example.com")
	var it created
	a.must("POST", "/api/items", `{"title":"Gizli","start":"2026-12-24T10:00"}`, &it)
	var cat store.Category
	a.must("POST", "/api/categories", `{"name":"İş","color":"blue"}`, &cat)
	if n := len(b.entries()); n != 0 {
		t.Fatalf("b, a'nın %d öğesini görüyor", n)
	}
	for _, r := range [][3]string{
		{"PATCH", "/api/items/" + it.ID, `{"changes":{"title":"x"}}`},
		{"DELETE", "/api/items/" + it.ID, `{}`},
		{"POST", "/api/items/" + it.ID + "/done", `{"done":true}`},
		{"POST", "/api/undo/1", ``},
		{"PUT", "/api/categories/" + cat.ID, `{"name":"x","color":"blue"}`},
		{"DELETE", "/api/categories/" + cat.ID, ``},
	} {
		if code := b.do(r[0], r[1], r[2], nil); code != 404 {
			t.Errorf("%s %s: %d", r[0], r[1], code)
		}
	}
	if code := b.do("POST", "/api/items", `{"title":"x","categoryId":"`+cat.ID+`"}`, nil); code != 422 {
		t.Errorf("başkasının kategorisi kullanıldı: %d", code)
	}
}

func TestEditConflictAndUndoChain(t *testing.T) {
	h, _ := setup(t)
	c := signIn(t, h, "a@example.com")
	var add, first, second created
	c.must("POST", "/api/items", `{"title":"Rapor","start":"2026-12-24T10:05","subtasks":[{"title":"Taslak"}]}`, &add)
	path := "/api/items/" + add.ID
	c.must("PATCH", path, `{"version":1,"changes":{"start":"2026-12-25T11:00"}}`, &first)
	if code := c.do("PATCH", path, `{"version":1,"changes":{"title":"Eski sürüm"}}`, nil); code != 409 {
		t.Fatalf("çakışma yakalanmadı: %d", code)
	}
	c.must("DELETE", path, `{"version":2}`, &second)
	if len(c.entries()) != 0 {
		t.Fatal("silinen öğe görünüyor")
	}
	for i, undo := range []struct {
		id    int64
		start string
	}{{second.UndoID, "2026-12-25T11:00"}, {first.UndoID, "2026-12-24T10:05"}} {
		c.must("POST", "/api/undo/"+jsonNumber(undo.id), "", nil)
		e := c.entries()
		if len(e) != 1 || e[0].Start != undo.start || len(e[0].Subtasks) != 1 {
			t.Fatalf("geri alma %d: %+v", i, e)
		}
	}
	c.must("POST", "/api/undo/"+jsonNumber(add.UndoID), "", nil)
	if len(c.entries()) != 0 {
		t.Fatal("ekleme geri alınmadı")
	}
	if code := c.do("POST", "/api/undo/"+jsonNumber(add.UndoID), "", nil); code != 404 {
		t.Fatalf("aynı işlem iki kez geri alındı: %d", code)
	}
}

func jsonNumber(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestSeriesOverHTTP(t *testing.T) {
	h, _ := setup(t)
	c := signIn(t, h, "a@example.com")
	var it, edit created
	c.must("POST", "/api/items", `{"title":"İlaç","start":"2026-12-22T09:00","recurrence":{"freq":"daily"},"subtasks":[{"title":"Su"}]}`, &it)
	path := "/api/items/" + it.ID
	c.must("POST", path+"/done", `{"occurrence":"2026-12-23","done":true}`, nil)
	sub := c.entries()[0].Subtasks[0].ID
	c.must("POST", path+"/subtasks/"+sub, `{"occurrence":"2026-12-24","done":true}`, nil)
	entries := c.entries()
	if len(entries) != 6 || entries[0].Done || !entries[1].Done || !entries[2].Subtasks[0].Done || entries[3].Subtasks[0].Done {
		t.Fatalf("%+v", entries)
	}
	c.must("PATCH", path, `{"occurrence":"2026-12-24","scope":"this","changes":{"title":"Farklı"}}`, &edit)
	if len(c.entries()) != 6 {
		t.Fatalf("ayrılan gün çoğaldı: %+v", c.entries())
	}
	c.must("POST", "/api/undo/"+jsonNumber(edit.UndoID), "", nil)
	if e := c.entries(); len(e) != 6 || e[2].Title != "İlaç" {
		t.Fatalf("seri geri alınmadı: %+v", e)
	}
	c.must("PATCH", path, `{"occurrence":"2026-12-24","scope":"all","changes":{"recurrence":null}}`, nil)
	if e := c.entries(); len(e) != 1 || e[0].Start != "2026-12-24T09:00" || e[0].Recurrence != nil {
		t.Fatalf("null tekrar kaldırmadı: %+v", e)
	}
}

func TestVisibleTasks(t *testing.T) {
	h, _ := setup(t)
	c := signIn(t, h, "a@example.com")
	for _, body := range []string{
		`{"title":"saatsiz"}`,
		`{"title":"eski plan","start":"2026-11-01T10:00"}`,
		`{"title":"eski etkinlik","kind":"event","start":"2026-11-01T10:00"}`,
		`{"title":"uzak plan","start":"2027-03-01T10:00"}`,
		`{"title":"uzak plan, yakın deadline","start":"2027-03-01T10:00","deadline":"2026-12-26"}`,
	} {
		c.must("POST", "/api/items", body, nil)
	}
	got := map[string]bool{}
	for _, e := range c.entries() {
		got[e.Title] = e.Overdue
	}
	if overdue, ok := got["eski plan"]; len(got) != 3 || !ok || !overdue {
		t.Fatalf("%v", got)
	}
}

func TestImportIsIdempotentAndUndoable(t *testing.T) {
	h, _ := setup(t)
	c := signIn(t, h, "a@example.com")
	const file = "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:1\nSUMMARY:Diş\nDTSTART:20261224T070000Z\nEND:VEVENT\nEND:VCALENDAR"
	type report struct {
		Items    []struct{ Start string }
		Existing int
		UndoID   int64
	}
	var preview, first, second report
	c.must("POST", "/api/import", file, &preview)
	if len(preview.Items) != 1 || preview.Items[0].Start != "2026-12-24T10:00" || len(c.entries()) != 0 {
		t.Fatalf("%+v", preview)
	}
	c.must("POST", "/api/import?commit=1", file, &first)
	c.must("POST", "/api/import?commit=1", file, &second)
	if len(c.entries()) != 1 || second.Existing != 1 || len(second.Items) != 0 {
		t.Fatalf("kopya oluştu: %+v", second)
	}
	c.must("POST", "/api/undo/"+jsonNumber(first.UndoID), "", nil)
	c.must("POST", "/api/import?commit=1", file, &first)
	if len(c.entries()) != 1 {
		t.Fatal("geri alınan aktarım yinelenemedi")
	}
}
