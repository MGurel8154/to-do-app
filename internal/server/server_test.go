package server

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"takvim/internal/notify"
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
		if err := st.CreateUser(context.Background(), email, hash); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	notifier, err := notify.New(context.Background(), st)
	if err != nil {
		t.Fatal(err)
	}
	return newServer(st, notifier, func() time.Time { return now }).routes(fstest.MapFS{"index.html": {Data: []byte("ok")}}), st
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

func TestClientIP(t *testing.T) {
	for _, c := range []struct {
		name, remote string
		forwarded    []string
		want         string
	}{
		{"vekilsiz", "203.0.113.5:1234", nil, "203.0.113.5"},
		{"dışarıdan uydurma başlık", "203.0.113.5:1234", []string{"198.51.100.1"}, "203.0.113.5"},
		{"vekilden", "127.0.0.1:1234", []string{"198.51.100.1"}, "198.51.100.1"},
		{"IPv6 vekilden", "[::1]:1234", []string{"2001:db8::1"}, "2001:db8::1"},
		{"son değer geçerli", "127.0.0.1:1234", []string{"10.0.0.1, 198.51.100.1"}, "198.51.100.1"},
		{"son başlık geçerli", "127.0.0.1:1234", []string{"10.0.0.1", "198.51.100.1"}, "198.51.100.1"},
		{"yerelde vekilsiz", "127.0.0.1:1234", nil, "127.0.0.1"},
		{"bozuk başlık", "127.0.0.1:1234", []string{"saçma"}, "127.0.0.1"},
	} {
		r := httptest.NewRequest("POST", "/api/login", nil)
		r.RemoteAddr = c.remote
		for _, v := range c.forwarded {
			r.Header.Add("X-Forwarded-For", v)
		}
		if got := clientIP(r); got != c.want {
			t.Errorf("%s: %q, beklenen %q", c.name, got, c.want)
		}
	}
}

// Vekil arkasında bir adresin hatalı denemeleri başkasının girişini kilitlemez.
func TestLoginLimitIsPerClientBehindProxy(t *testing.T) {
	h, _ := setup(t)
	login := func(ip, pass string) int {
		r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"email":"a@example.com","password":"`+pass+`"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Forwarded-For", ip)
		r.RemoteAddr = "127.0.0.1:1234"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for range maxFailures {
		login("198.51.100.1", "yanlış")
	}
	if code := login("198.51.100.1", password); code != 429 {
		t.Fatalf("saldıran adres sınırlanmadı: %d", code)
	}
	if code := login("198.51.100.2", password); code != 200 {
		t.Fatalf("başka adres de kilitlendi: %d", code)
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
		{"POST", "/api/items/" + it.ID + "/move", `{}`},
		{"POST", "/api/items/" + it.ID + "/restore", ``},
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

// Üç adımlı zincir geri alınır, ileri alınır ve yeniden geri alınır; araya giren değişiklik ileri almayı kapatır.
func TestRedo(t *testing.T) {
	h, _ := setup(t)
	c := signIn(t, h, "a@example.com")
	var older, add created
	c.must("POST", "/api/items", `{"title":"0","start":"2026-12-24T10:00"}`, &add)
	path := "/api/items/" + add.ID
	c.must("PATCH", path, `{"changes":{"title":"1"}}`, &older)
	undo := []int64{add.UndoID, older.UndoID}
	for _, title := range []string{"2", "3"} {
		var r created
		c.must("PATCH", path, `{"changes":{"title":"`+title+`"}}`, &r)
		undo = append(undo, r.UndoID)
	}
	var redo []int64
	step := func(from, to *[]int64, want string) {
		t.Helper()
		last := len(*from) - 1
		var r created
		c.must("POST", "/api/undo/"+jsonNumber((*from)[last]), "", &r)
		*from, *to = (*from)[:last], append(*to, r.UndoID)
		got := ""
		if e := c.entries(); len(e) == 1 {
			got = e[0].Title
		}
		if got != want {
			t.Fatalf("%q yerine %q", want, got)
		}
	}
	for range 2 {
		step(&undo, &redo, "2")
		step(&undo, &redo, "1")
		step(&redo, &undo, "2")
		step(&undo, &redo, "1")
		step(&undo, &redo, "0")
		step(&undo, &redo, "")
		step(&redo, &undo, "0")
		step(&redo, &undo, "1")
		step(&redo, &undo, "2")
		step(&redo, &undo, "3")
	}
	step(&undo, &redo, "2")
	stale := redo[0]
	c.must("PATCH", path, `{"changes":{"title":"yeni"}}`, &older)
	if code := c.do("POST", "/api/undo/"+jsonNumber(stale), "", nil); code != 404 {
		t.Fatalf("eskimiş ileri alma çalıştı: %d", code)
	}
	undo = append(undo, older.UndoID)
	step(&undo, &redo, "2")
	step(&undo, &redo, "1")
}

func TestOrderSurvivesChanges(t *testing.T) {
	h, _ := setup(t)
	c := signIn(t, h, "a@example.com")
	var first, done created
	c.must("POST", "/api/items", `{"title":"1"}`, &first)
	c.must("POST", "/api/items", `{"title":"2"}`, nil)
	c.must("POST", "/api/items", `{"title":"3"}`, nil)
	path := "/api/items/" + first.ID
	time.Sleep(1100 * time.Millisecond) // updated_at saniye çözünürlüğündedir
	c.must("POST", path+"/done", `{"done":true}`, &done)
	c.must("POST", "/api/undo/"+jsonNumber(done.UndoID), "", nil)
	c.must("PATCH", path, `{"changes":{"note":"x"}}`, nil)
	got := ""
	for _, e := range c.entries() {
		got += e.Title
	}
	if got != "123" {
		t.Fatalf("sıra bozuldu: %s", got)
	}
}

func (c *client) titles(path string) string {
	c.t.Helper()
	var rows []struct{ Title string }
	c.must("GET", path, "", &rows)
	var got []string
	for _, r := range rows {
		got = append(got, r.Title)
	}
	return strings.Join(got, ",")
}

func TestTrashAndRestore(t *testing.T) {
	h, _ := setup(t)
	a, b := signIn(t, h, "a@example.com"), signIn(t, h, "b@example.com")
	var it, restored created
	a.must("POST", "/api/items", `{"title":"Rapor","start":"2026-12-24T10:00","subtasks":[{"title":"Taslak"}]}`, &it)
	a.must("DELETE", "/api/items/"+it.ID, `{}`, nil)
	if a.titles("/api/trash") != "Rapor" || b.titles("/api/trash") != "" || a.titles("/api/search?q=rapor") != "" {
		t.Fatal("çöp kutusu yanlış")
	}
	a.must("POST", "/api/items/"+it.ID+"/restore", "", &restored)
	if e := a.entries(); len(e) != 1 || len(e[0].Subtasks) != 1 || a.titles("/api/trash") != "" {
		t.Fatalf("%+v", e)
	}
	a.must("POST", "/api/undo/"+jsonNumber(restored.UndoID), "", nil)
	if a.titles("/api/trash") != "Rapor" {
		t.Fatal("geri getirme geri alınmadı")
	}
}

func TestSearch(t *testing.T) {
	h, _ := setup(t)
	a, b := signIn(t, h, "a@example.com"), signIn(t, h, "b@example.com")
	for _, body := range []string{
		`{"title":"Eski kayıt","note":"DİŞ hekimi","start":"2020-01-01T10:00"}`,
		`{"title":"Diş hekimi","start":"2027-03-01T10:00"}`,
		`{"title":"Diş fırçası al"}`,
		`{"title":"Işık faturası","start":"2026-12-01T10:00","recurrence":{"freq":"weekly"}}`,
	} {
		a.must("POST", "/api/items", body, nil)
	}
	for q, want := range map[string]string{
		"dis": "Diş fırçası al,Diş hekimi,Eski kayıt", "HEKİMİ+diş": "Diş hekimi,Eski kayıt", "isik": "Işık faturası", "yok": "", "+": "",
	} {
		if got := a.titles("/api/search?q=" + url.QueryEscape(strings.ReplaceAll(q, "+", " "))); got != want {
			t.Errorf("%q: %q", q, got)
		}
	}
	var series []planner.Entry
	a.must("GET", "/api/search?q=fatura", "", &series)
	if series[0].Start != "2026-12-29T10:00" || series[0].Occurrence != "2026-12-29" {
		t.Errorf("%+v", series[0])
	}
	if b.titles("/api/search?q=dis") != "" {
		t.Error("başkasının öğesi bulundu")
	}
}

func TestMoveInList(t *testing.T) {
	h, _ := setup(t)
	c := signIn(t, h, "a@example.com")
	ids := map[string]string{"": ""}
	for _, title := range []string{"a", "b", "c", "d"} {
		var it created
		c.must("POST", "/api/items", `{"title":"`+title+`"}`, &it)
		ids[title] = it.ID
	}
	order := func() string {
		e := c.entries()
		slices.SortFunc(e, func(x, y planner.Entry) int { return cmp.Compare(x.Position, y.Position) })
		got := ""
		for _, x := range e {
			got += x.Title
		}
		return got
	}
	var last created
	for _, m := range [][3]string{{"d", "", "dabc"}, {"a", "b", "dbac"}, {"d", "c", "bacd"}} {
		c.must("POST", "/api/items/"+ids[m[0]]+"/move", `{"after":"`+ids[m[1]]+`"}`, &last)
		if got := order(); got != m[2] {
			t.Fatalf("%v: %s", m, got)
		}
	}
	c.must("POST", "/api/undo/"+jsonNumber(last.UndoID), "", nil)
	if got := order(); got != "dbac" {
		t.Fatal(got)
	}
	// Aynı araya tekrar tekrar girince sayı aralığı tükenir; sıra yine doğru kalmalıdır.
	for i := range 80 {
		title := []string{"a", "c"}[i%2]
		c.must("POST", "/api/items/"+ids[title]+"/move", `{"after":"`+ids["d"]+`"}`, nil)
		if got := order(); got[:2] != "d"+title {
			t.Fatalf("%d: %s", i, got)
		}
	}
}

func TestTodayIsIndependentOfRange(t *testing.T) {
	h, _ := setup(t)
	c := signIn(t, h, "a@example.com") // şimdi: 2026-12-24 12:00
	for _, body := range []string{
		`{"title":"bugün","start":"2026-12-24T15:00"}`,
		`{"title":"seri","start":"2026-12-01T09:00","recurrence":{"freq":"daily"}}`,
		`{"title":"gece","start":"2026-12-23T23:00","duration":120,"kind":"event"}`,
		`{"title":"teslim","start":"2026-12-28T10:00","deadline":"2026-12-24"}`,
		`{"title":"yarın","start":"2026-12-25T00:00"}`,
		`{"title":"dün","start":"2026-12-23T10:00"}`,
		`{"title":"saatsiz teslim","deadline":"2026-12-24"}`,
		`{"title":"saatsiz yarın","deadline":"2026-12-25T17:00"}`,
		`{"title":"saatsiz sonra","deadline":"2026-12-26"}`,
		`{"title":"saatsiz"}`,
	} {
		c.must("POST", "/api/items", body, nil)
	}
	var v struct{ Today, Tomorrow, All []planner.Entry }
	names := func(list []planner.Entry) string {
		var got []string
		for _, e := range list {
			got = append(got, e.Title)
		}
		slices.Sort(got)
		return strings.Join(got, ",")
	}
	c.must("GET", "/api/view?from=2027-05-01&to=2027-06-01", "", &v)
	if s := names(v.Today); s != "bugün,gece,saatsiz teslim,seri,teslim" {
		t.Fatal(s)
	}
	if s := names(v.Tomorrow); s != "saatsiz yarın,seri,yarın" || v.All != nil {
		t.Fatal(s, v.All)
	}
}

// Tümü: yalnızca açık görevler; seri yapılmamış ilk günüyle bir kez.
func TestAllList(t *testing.T) {
	h, _ := setup(t)
	c := signIn(t, h, "a@example.com") // şimdi: 2026-12-24 12:00
	for _, body := range []string{
		`{"title":"geciken","start":"2026-11-01T10:00"}`,
		`{"title":"saatsiz"}`,
		`{"title":"uzak","start":"2028-03-01T10:00"}`,
		`{"title":"etkinlik","kind":"event","start":"2026-12-25T11:30","duration":60}`,
		`{"title":"bitmiş seri","start":"2026-12-01T09:00","recurrence":{"freq":"daily","until":"2026-12-10"}}`,
	} {
		c.must("POST", "/api/items", body, nil)
	}
	var made struct{ ID string }
	c.must("POST", "/api/items", `{"title":"yapılan"}`, &made)
	c.must("POST", "/api/items/"+made.ID+"/done", `{"done":true}`, nil)
	c.must("POST", "/api/items", `{"title":"seri","start":"2026-12-01T09:00","recurrence":{"freq":"daily"}}`, &made)
	c.must("POST", "/api/items/"+made.ID+"/done", `{"occurrence":"2026-12-24","done":true}`, nil)
	c.must("POST", "/api/items", `{"title":"etkinlik serisi","kind":"event","start":"2026-12-01T09:00","recurrence":{"freq":"daily"}}`, nil)
	var v struct{ All []planner.Entry }
	c.must("GET", "/api/view?from=2027-05-01&to=2027-06-01&all=1", "", &v)
	var got []string
	for _, e := range v.All {
		got = append(got, e.Title+" "+e.Occurrence)
	}
	slices.Sort(got)
	if s := strings.Join(got, ","); s != "geciken ,saatsiz ,seri 2026-12-25,uzak " {
		t.Fatal(s)
	}
}

func TestLastCategoryAndPresets(t *testing.T) {
	h, _ := setup(t)
	c := signIn(t, h, "a@example.com")
	view := func() (v struct {
		Categories     []store.Category
		LastCategoryID string
	}) {
		c.must("GET", "/api/view?from=2026-12-21&to=2026-12-28", "", &v)
		return v
	}
	v := view()
	if len(v.Categories) != 5 || v.LastCategoryID != "" {
		t.Fatalf("%+v", v)
	}
	var first created
	c.must("POST", "/api/items", `{"title":"a","categoryId":"`+v.Categories[0].ID+`"}`, &first)
	c.must("POST", "/api/items", `{"title":"b","categoryId":"`+v.Categories[1].ID+`"}`, nil)
	c.must("PATCH", "/api/items/"+first.ID, `{"changes":{"title":"a2"}}`, nil)
	if got := view().LastCategoryID; got != v.Categories[1].ID {
		t.Fatal(got)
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
