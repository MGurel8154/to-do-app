package server

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"testing"
	"time"

	"takvim/internal/planner"
)

func TestSubscriptionFollowsSession(t *testing.T) {
	h, st := setup(t)
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	b64 := base64.RawURLEncoding
	body := func(endpoint string) string {
		return `{"endpoint":"` + endpoint + `","p256dh":"` + b64.EncodeToString(key.PublicKey().Bytes()) + `","auth":"` + b64.EncodeToString(make([]byte, 16)) + `"}`
	}
	count := func() int {
		subs, err := st.Subscriptions(context.Background(), time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		return len(subs)
	}
	const apple = "https://web.push.apple.com/abc"

	a := signIn(t, h, "a@example.com")
	for _, bad := range []string{"http://web.push.apple.com/x", "https://127.0.0.1/x", "https://web.push.apple.com.example.com/x", "https://web.push.apple.com:8080/x"} {
		if code := a.do("POST", "/api/push", body(bad), nil); code != 400 {
			t.Errorf("%s: %d", bad, code)
		}
	}
	for range 2 { // aynı cihaz iki kez kaydolsa da tektir
		if code := a.do("POST", "/api/push", body(apple), nil); code != 204 || count() != 1 {
			t.Fatalf("abonelik: %d, %d kayıt", code, count())
		}
	}
	b := signIn(t, h, "b@example.com")
	b.do("DELETE", "/api/push", `{"endpoint":"`+apple+`"}`, nil)
	if code := b.do("POST", "/api/push/test", `{"endpoint":"`+apple+`"}`, nil); code != 404 || count() != 1 {
		t.Fatalf("başkasının aboneliğine erişildi: %d, %d kayıt", code, count())
	}
	a.do("POST", "/api/logout", "", nil)
	if count() != 0 {
		t.Fatal("çıkıştan sonra bildirim aboneliği kaldı")
	}
}

func TestItemFromNotification(t *testing.T) {
	h, _ := setup(t)
	c := signIn(t, h, "a@example.com")
	var made created
	c.must("POST", "/api/items", `{"title":"Ders","start":"2026-12-20T10:00","recurrence":{"freq":"daily","interval":1}}`, &made)
	for asked, want := range map[string]string{"2026-12-26": "2026-12-26", "2026-01-01": "2026-12-24"} {
		var e planner.Entry
		c.must("GET", "/api/items/"+made.ID+"?occurrence="+asked, "", &e)
		if e.Occurrence != want {
			t.Errorf("%s: %s, beklenen %s", asked, e.Occurrence, want)
		}
	}
	if code := signIn(t, h, "b@example.com").do("GET", "/api/items/"+made.ID, "", nil); code != 404 {
		t.Errorf("başkasının öğesi: %d", code)
	}
}
