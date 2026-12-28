package cli

import (
	"bytes"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"crypto/sha256"

	"takvim/internal/notify"
	"takvim/internal/planner"
	"takvim/internal/server"
	"takvim/internal/store"
)

func setup(t *testing.T) func(want string, args ...string) string {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.CreateUser(t.Context(), "a@example.com", "x"); err != nil {
		t.Fatal(err)
	}
	user, _ := st.UserByEmail(t.Context(), "a@example.com")
	const key = "takvim_deneme"
	hash := sha256.Sum256([]byte(key))
	if err := st.CreateKey(t.Context(), user.ID, "test", hash[:], time.Now()); err != nil {
		t.Fatal(err)
	}
	notifier, err := notify.New(t.Context(), st)
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(server.New(st, notifier, fstest.MapFS{}))
	t.Cleanup(web.Close)

	var out bytes.Buffer
	dir := t.TempDir()
	app := &App{Out: &out, Now: time.Now, Config: filepath.Join(dir, "c", "b.json"), State: filepath.Join(dir, "s", "s.json"),
		ReadKey: func() (string, error) { return key + "\n", nil }}
	// run çıktıda want'ı bekler; want "!" ile başlıyorsa komut o hatayı vermelidir.
	run := func(want string, args ...string) string {
		t.Helper()
		out.Reset()
		err := app.Run(args[0], args[1:])
		text := out.String()
		if expected, failing := strings.CutPrefix(want, "!"); failing {
			if err == nil || !strings.Contains(err.Error(), expected) {
				t.Fatalf("%v: hata %v, beklenen %q", args, err, expected)
			}
		} else if err != nil || !strings.Contains(text, want) {
			t.Fatalf("%v: %v\n%s\nbeklenen %q", args, err, text, want)
		}
		return text
	}
	run("!önce `takvim baglan", "liste")
	run("!https", "baglan", "-url", "http://example.com")
	run("Bağlandı: a@example.com", "baglan", "-url", web.URL+"/")
	if info, err := os.Stat(app.Config); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("anahtar dosyası: %v %v", info, err)
	}
	return run
}

func TestCommands(t *testing.T) {
	run := setup(t)
	run("Plan yok.", "liste")
	run("Eklendi: Diş hekimi", "ekle", "Diş", "hekimi", "-tarih", "yarın", "-saat", "14:00", "-sure", "45", "-kategori", "sağlık")
	run("Eklendi: Ödev", "ekle", "-deadline", "2099-12-31 17:00", "Ödev")
	run("Eklendi: Kötü[31m", "ekle", "Kötü\x1b[31m", "-tarih", "bugün")
	text := run("14:00–14:45  Diş hekimi [Sağlık]", "liste")
	for _, want := range []string{"Bugün, ", "tüm gün  Kötü[31m", "Yarın, ", "Saatsiz", "Ödev (deadline: 31 Aralık Perşembe 17:00)"} {
		if !strings.Contains(text, want) {
			t.Errorf("listede %q yok:\n%s", want, text)
		}
	}
	run("Tamamlandı: Diş hekimi", "tamamla", "2")
	run("✓ 14:00–14:45  Diş hekimi", "liste")
	run("Yeniden açıldı: Diş hekimi", "ac", "2")
	run("Silindi: Diş hekimi", "sil", "2")
	run("Eşleşen öğe yok.", "ara", "hekim")
	run("Geri alındı.", "geri")
	run("!geri alınacak işlem yok", "geri")
	run("Diş hekimi", "ara", "dis", "hekimi")
	run("!bu numara son listede yok", "sil", "2")
	run(`!"Yok" kategorisi yok; olanlar: Acil`, "ekle", "x", "-kategori", "Yok")
	run("!etkinlik için -tarih gerekir", "ekle", "x", "-etkinlik")
}

// Saatsiz görev teslim gününe göre gruplanır; aralık dışında kalan yarın Saatsiz'dedir.
func TestListGroupsUntimedByDeadline(t *testing.T) {
	run := setup(t)
	now := time.Now().In(planner.Zone)
	for title, days := range map[string]int{"Dünkü": -1, "Bugünkü": 0, "Yarınki": 1, "Sonraki": 3} {
		run("Eklendi", "ekle", title, "-deadline", now.AddDate(0, 0, days).Format(planner.DateLayout))
	}
	order := func(text string, want ...string) {
		t.Helper()
		for _, w := range want {
			_, rest, ok := strings.Cut(text, w)
			if !ok {
				t.Fatalf("%q sırasında yok:\n%s", w, text)
			}
			text = rest
		}
	}
	order(run("", "liste"), "Gecikenler", "Dünkü", "Bugün, ", "Bugünkü", "Yarın, ", "Yarınki", "Saatsiz", "Sonraki")
	order(run("", "liste", "-gun", "1"), "Bugün, ", "Bugünkü", "Saatsiz", "ki")
	run("Tamamlandı: Bugünkü", "tamamla", "2")
	if text := run("", "liste"); strings.Contains(text, "Bugünkü") {
		t.Fatal(text)
	}
}

func TestDate(t *testing.T) {
	a := &App{Now: func() time.Time { return time.Date(2026, 12, 27, 22, 0, 0, 0, time.UTC) }} // Türkiye'de 28 Aralık Pazartesi
	for text, want := range map[string]string{
		"": "2026-12-28", "Yarın": "2026-12-29", "cuma": "2027-01-01", "pazartesi": "2027-01-04", "Çarşamba": "2026-12-30",
		"31.12": "2026-12-31", "3/1": "2027-01-03", "5.2.2028": "2028-02-05", "2026-12-28": "2026-12-28", "dün": "",
	} {
		if got, _ := a.date(text); got != want {
			t.Errorf("%q: %q, beklenen %q", text, got, want)
		}
	}
	if planner.DayName("2026-12-28") != "28 Aralık Pazartesi" {
		t.Error(planner.DayName("2026-12-28"))
	}
}
