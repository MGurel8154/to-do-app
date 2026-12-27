package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"takvim/internal/planner"
	"takvim/internal/store"
)

// client sunucuyla web arayüzünün kullandığı API üzerinden konuşur.
type client struct {
	URL string `json:"url"`
	Key string `json:"key"`
}

type view struct {
	Entries    []planner.Entry
	Categories []store.Category
}

var messages = map[string]string{
	"bad_key":              "erişim anahtarı geçersiz veya iptal edilmiş; `takvim baglan` ile yenisini gir",
	"login_required":       "erişim anahtarı gerekli; `takvim baglan` ile gir",
	"not_found":            "bu öğe artık yok",
	"conflict":             "bu öğe başka yerde değişti; yeniden `takvim liste` de",
	"event_needs_start":    "etkinlik için -tarih gerekir",
	"title_required":       "başlık yaz",
	"invalid_duration":     "süre en az 5 dakika olmalı",
	"occurrence_not_found": "bu tekrar artık yok",
	"not_a_task":           "etkinlik tamamlanmaz, yalnızca görev tamamlanır",
	"too_many":             "hesabın öğe sınırına ulaşıldı",
}

var httpClient = &http.Client{Timeout: 30 * time.Second}

// checkURL anahtarın şifresiz bağlantıdan gitmesini engeller.
func checkURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimRight(raw, "/"))
	if err != nil || u.Host == "" {
		return "", errors.New("adres https://... biçiminde olmalı")
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return "", errors.New("adres https ile başlamalı")
	}
	return u.String(), nil
}

func (c client) call(method, path string, body, out any) error {
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(encoded)
	}
	r, err := http.NewRequest(method, c.URL+"/api"+path, payload)
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", "Bearer "+c.Key)
	r.Header.Set("Content-Type", "application/json")
	response, err := httpClient.Do(r)
	if err != nil {
		return fmt.Errorf("sunucuya ulaşılamadı: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 {
		var failure struct{ Error string }
		json.NewDecoder(io.LimitReader(response.Body, 1<<16)).Decode(&failure)
		if text, ok := messages[failure.Error]; ok {
			return errors.New(text)
		}
		return fmt.Errorf("sunucu reddetti: %s %s", response.Status, failure.Error)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(response.Body).Decode(out)
}
