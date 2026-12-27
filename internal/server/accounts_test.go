package server

import (
	"fmt"
	"strings"
	"testing"
)

func register(c *client, email, password, invite string) int {
	c.t.Helper()
	return c.do("POST", "/api/register", fmt.Sprintf(`{"email":%q,"password":%q,"invite":%q}`, email, password, invite), nil)
}

func TestRegisterNeedsUnusedInvite(t *testing.T) {
	h, _ := setup(t)
	owner, other := signIn(t, h, "a@example.com"), signIn(t, h, "b@example.com")
	if code := other.do("POST", "/api/invites", "", nil); code != 403 {
		t.Fatalf("sahip olmayan davet üretti: %d", code)
	}
	invite := func() string {
		var made struct{ Code string }
		owner.must("POST", "/api/invites", "", &made)
		return made.Code
	}
	code := invite()
	guest := &client{t: t, h: h}
	for _, c := range []struct {
		email, password, invite string
		want                    int
	}{
		{"c@example.com", "123456", "", 403},
		{"c@example.com", "123456", "AAAA-AAAA-AAAA", 403},
		{"c@example.com", "12345", code, 422},
		{"adres değil", "123456", code, 422},
		{"A@example.com", "123456", code, 409}, // davet yanmaz
		{" c@example.com ", "123456", strings.ToLower(strings.ReplaceAll(code, "-", " ")), 200},
		{"d@example.com", "123456", code, 403}, // tek kullanımlık
	} {
		if got := register(guest, c.email, c.password, c.invite); got != c.want {
			t.Errorf("%+v: %d", c, got)
		}
	}
	var me struct {
		Email string
		Owner bool
	}
	guest.must("GET", "/api/me", "", &me)
	if me.Email != "c@example.com" || me.Owner {
		t.Fatalf("%+v", me)
	}

	// İptal edilen davet çalışmaz; başkası iptal edemez.
	code = invite()
	var pending []struct{ ID int64 }
	owner.must("GET", "/api/invites", "", &pending)
	path := fmt.Sprint("/api/invites/", pending[0].ID)
	if len(pending) != 1 || other.do("DELETE", path, "", nil) != 404 || owner.do("DELETE", path, "", nil) != 204 {
		t.Fatalf("davet listesi: %+v", pending)
	}
	if got := register(guest, "d@example.com", "123456", code); got != 403 {
		t.Fatalf("iptal edilen davet: %d", got)
	}
}

func TestInviteGuessesAreLimited(t *testing.T) {
	h, _ := setup(t)
	c := &client{t: t, h: h}
	for range maxFailures {
		register(c, "x@example.com", "123456", "AAAA")
	}
	if code := register(c, "x@example.com", "123456", "AAAA"); code != 429 {
		t.Fatalf("%d", code)
	}
	signIn(t, h, "a@example.com") // kayıt denemeleri girişi kilitlemez
}

func TestChangePasswordClosesOtherSessions(t *testing.T) {
	h, _ := setup(t)
	here, there := signIn(t, h, "a@example.com"), signIn(t, h, "a@example.com")
	change := func(current, next string) int {
		return here.do("POST", "/api/password", fmt.Sprintf(`{"current":%q,"next":%q}`, current, next), nil)
	}
	if a, b := change("yanlış", "yeni parola"), change(password, "kısa"); a != 403 || b != 422 {
		t.Fatal(a, b)
	}
	if code := change(password, "yeni parola"); code != 204 {
		t.Fatal(code)
	}
	if a, b := here.do("GET", "/api/me", "", nil), there.do("GET", "/api/me", "", nil); a != 200 || b != 401 {
		t.Fatalf("bu oturum %d, diğeri %d", a, b)
	}
	if code := here.do("POST", "/api/login", `{"email":"a@example.com","password":"yeni parola"}`, nil); code != 200 {
		t.Fatal(code)
	}
}

func TestDeleteAccount(t *testing.T) {
	h, st := setup(t)
	c := signIn(t, h, "a@example.com")
	var category struct{ ID string }
	c.must("POST", "/api/categories", `{"name":"x","color":"red"}`, &category)
	c.must("POST", "/api/items", `{"title":"x","start":"2026-12-24T10:00","categoryId":"`+category.ID+`","reminders":[{"anchor":"start","minutes":5}]}`, nil)
	c.must("POST", "/api/invites", "", nil)
	if code := c.do("POST", "/api/account/delete", `{"password":"yanlış"}`, nil); code != 403 {
		t.Fatal(code)
	}
	if code := c.do("POST", "/api/account/delete", `{"password":"`+password+`"}`, nil); code != 204 {
		t.Fatal(code)
	}
	if _, err := st.UserByEmail(t.Context(), "a@example.com"); err == nil {
		t.Fatal("hesap duruyor")
	}
	signIn(t, h, "b@example.com")
}
