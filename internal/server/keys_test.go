package server

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAccessKey(t *testing.T) {
	h, _ := setup(t)
	c := signIn(t, h, "a@example.com")
	var made struct{ Key string }
	c.must("POST", "/api/keys", `{"name":"terminal"}`, &made)
	with := func(key, method, path, body string) (int, string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	if code, body := with(made.Key, "GET", "/api/me", ""); code != 200 || !strings.Contains(body, "a@example.com") {
		t.Fatal(code, body)
	}
	if code, _ := with("takvim_YANLIS", "GET", "/api/me", ""); code != 401 {
		t.Fatal(code)
	}
	// Anahtar hesabı yönetemez.
	for _, path := range []string{"POST /api/keys", "GET /api/keys", "POST /api/invites", "POST /api/password", "POST /api/account/delete", "POST /api/push"} {
		method, path, _ := strings.Cut(path, " ")
		if code, _ := with(made.Key, method, path, `{"name":"x"}`); code != 401 {
			t.Errorf("%s %s: %d", method, path, code)
		}
	}
	var listed []struct {
		ID     int64
		Name   string
		UsedAt string
	}
	c.must("GET", "/api/keys", "", &listed)
	if len(listed) != 1 || listed[0].Name != "terminal" || listed[0].UsedAt == "" {
		t.Fatalf("%+v", listed)
	}
	path := fmt.Sprint("/api/keys/", listed[0].ID)
	if code := signIn(t, h, "b@example.com").do("DELETE", path, "", nil); code != 404 {
		t.Fatalf("başkasının anahtarı: %d", code)
	}
	if code := c.do("DELETE", path, "", nil); code != 204 {
		t.Fatal(code)
	}
	if code, _ := with(made.Key, "GET", "/api/me", ""); code != 401 {
		t.Fatalf("iptal edilen anahtar çalıştı: %d", code)
	}

	c.must("POST", "/api/keys", `{"name":"ikinci"}`, &made)
	c.do("POST", "/api/password", fmt.Sprintf(`{"current":%q,"next":"yeni parola"}`, password), nil)
	if code, _ := with(made.Key, "GET", "/api/me", ""); code != 401 {
		t.Fatalf("parola değişince anahtar kaldı: %d", code)
	}
}
