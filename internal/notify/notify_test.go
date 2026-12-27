package notify

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"takvim/internal/planner"
	"takvim/internal/store"
)

func raw(t *testing.T, text string) []byte {
	t.Helper()
	b, err := b64.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// RFC 8291 Ek A'daki örnek.
func TestEncryptMatchesStandard(t *testing.T) {
	local, err := ecdh.P256().NewPrivateKey(raw(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	sub := store.Subscription{
		P256dh: "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4",
		Auth:   "BTBZMqHH6r4Tts7J_aSIgg",
	}
	got, err := encrypt([]byte("When I grow up, I want to be a watermelon"), sub, local, raw(t, "DGv6ra1nlYgDCS1FRnbzlw"))
	const want = "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if err != nil || b64.EncodeToString(got) != want {
		t.Fatalf("%s %v", b64.EncodeToString(got), err)
	}
}

// phone, bildirim servisi ile telefonun yerine geçer: imzayı denetler, içeriği çözer.
type phone struct {
	t      *testing.T
	key    *ecdh.PrivateKey
	auth   []byte
	public *ecdsa.PublicKey
	server *httptest.Server
	mu     sync.Mutex
	status []int // sıradaki yanıtlar; biterse 201
	got    []message
}

func (p *phone) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.status) > 0 {
		code := p.status[0]
		p.status = p.status[1:]
		w.WriteHeader(code)
		return
	}
	token, _, _ := strings.Cut(strings.TrimPrefix(r.Header.Get("Authorization"), "vapid t="), ", k=")
	parts := strings.Split(token, ".")
	signature := raw(p.t, parts[2])
	hash := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !ecdsa.Verify(p.public, hash[:], new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])) {
		p.t.Error("imza geçersiz")
	}
	var claims struct {
		Aud, Sub string
		Exp      int64
	}
	json.Unmarshal(raw(p.t, parts[1]), &claims)
	if claims.Aud != p.server.URL || claims.Sub != "https://takvim.example" || time.Until(time.Unix(claims.Exp, 0)) > 24*time.Hour {
		p.t.Errorf("kimlik: %+v", claims)
	}

	body, _ := io.ReadAll(r.Body)
	salt, remote, sealed := body[:16], body[21:86], body[86:]
	peer, err := ecdh.P256().NewPublicKey(remote)
	if err != nil {
		p.t.Error(err)
		return
	}
	shared, _ := p.key.ECDH(peer)
	secret, _ := hkdf.Key(sha256.New, shared, p.auth, "WebPush: info\x00"+string(p.key.PublicKey().Bytes())+string(remote), 32)
	key, _ := hkdf.Key(sha256.New, secret, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, secret, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	text, err := gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		p.t.Error(err)
		return
	}
	var m message
	json.Unmarshal(text[:len(text)-1], &m)
	p.got = append(p.got, m)
	w.WriteHeader(http.StatusCreated)
}

func (p *phone) take() []message {
	p.mu.Lock()
	defer p.mu.Unlock()
	got := p.got
	p.got = nil
	return got
}

func TestCheckSendsEachReminderOnce(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	n, err := New(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	n.pauses = []time.Duration{0, 0}
	key, _ := ecdh.P256().GenerateKey(rand.Reader)
	p := &phone{t: t, key: key, auth: make([]byte, 16), public: &n.key.PublicKey}
	p.server = httptest.NewTLSServer(p)
	defer p.server.Close()
	n.client = p.server.Client()

	if err := st.CreateUser(ctx, "a@example.com", "x"); err != nil {
		t.Fatal(err)
	}
	user, _ := st.UserByEmail(ctx, "a@example.com")
	at := func(clock string) time.Time {
		v, err := time.ParseInLocation(planner.LocalLayout, "2030-06-03T"+clock, planner.Zone)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	session := []byte("oturum")
	sub := store.Subscription{
		UserID: user.ID, Endpoint: p.server.URL + "/abone", P256dh: b64.EncodeToString(key.PublicKey().Bytes()),
		Auth: b64.EncodeToString(p.auth), Origin: "https://takvim.example",
	}
	if err := st.CreateSession(ctx, user.ID, session, at("23:59")); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveSubscription(ctx, session, sub); err != nil {
		t.Fatal(err)
	}
	reminders := []planner.Reminder{{Anchor: "start", Minutes: 60}, {Anchor: "deadline", Minutes: 24 * 60}}
	if _, err := st.Create(ctx, user.ID, []planner.Item{
		{ID: "ders", Kind: "task", Title: "Ders", Start: "2030-06-03T14:00", Duration: 60, Reminders: reminders},
		{ID: "ödev", Kind: "task", Title: "Ödev", Deadline: "2030-06-04", Duration: 60, Reminders: reminders},
	}); err != nil {
		t.Fatal(err)
	}
	check := func(clock string) []message {
		t.Helper()
		if err := n.check(ctx, at(clock)); err != nil {
			t.Fatal(err)
		}
		return p.take()
	}

	if got := check("08:59"); len(got) != 0 {
		t.Fatalf("erken gönderildi: %+v", got)
	}
	if got, want := check("09:00"), []message{{Title: "Ödev", Body: "Deadline: yarın", Tag: "ödev/", ID: "ödev"}}; !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
	p.status = []int{503, 429} // geçici hatada yeniden denenir
	if got, want := check("13:00"), []message{{Title: "Ders", Body: "Bugün 14:00", Tag: "ders/", ID: "ders"}}; !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
	if got := check("13:01"); len(got) != 0 {
		t.Fatalf("yeniden gönderildi: %+v", got)
	}

	// Sunucu uzun süre kapalı kaldıysa eski hatırlatmalar yığılmaz.
	st.SetRemindersCheckedAt(ctx, at("00:00"))
	if got := check("16:00"); len(got) != 1 || got[0].ID != "ders" {
		t.Fatalf("yakalama: %+v", got)
	}

	p.status = []int{410} // cihaz aboneliği bırakmış
	if err := n.Test(ctx, sub); err == nil {
		t.Fatal("hata bekleniyordu")
	}
	if subs, _ := st.Subscriptions(ctx, at("16:00")); len(subs) != 0 {
		t.Fatal("ölü abonelik silinmedi")
	}
}

func TestWhen(t *testing.T) {
	now := time.Date(2026, 12, 27, 22, 30, 0, 0, time.UTC) // Türkiye'de 28 Aralık 01:30
	for local, want := range map[string]string{
		"2026-12-28T14:00": "bugün 14:00", "2026-12-29T09:05": "yarın 09:05", "2027-01-02T10:00": "2 Ocak Cumartesi 10:00",
	} {
		if got := when(local, false, now); got != want {
			t.Errorf("%s: %q, beklenen %q", local, got, want)
		}
	}
}
