package notify

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"takvim/internal/planner"
	"takvim/internal/store"
)

// catchUp sunucu kapalı kaldıysa en çok ne kadar geriye dönük hatırlatma gönderileceğidir.
const catchUp = 6 * time.Hour

type Notifier struct {
	PublicKey string // tarayıcı aboneliği bu anahtara bağlar

	store  *store.Store
	key    *ecdsa.PrivateKey
	client *http.Client
	pauses []time.Duration // başarısız denemeler arasındaki beklemeler
}

func New(ctx context.Context, st *store.Store) (*Notifier, error) {
	raw, err := st.PushKey(ctx)
	if err != nil {
		return nil, err
	}
	key, public, err := parseKey(raw)
	if err != nil {
		return nil, err
	}
	return &Notifier{
		PublicKey: public, store: st, key: key, pauses: []time.Duration{2 * time.Second, 10 * time.Second},
		client: &http.Client{
			Timeout:       15 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// Run her dakika başında zamanı gelen hatırlatmaları gönderir; ctx bitince döner.
func (n *Notifier) Run(ctx context.Context) {
	for {
		if err := n.check(ctx, time.Now()); err != nil && ctx.Err() == nil {
			slog.Error("hatırlatmalar gönderilemedi", "err", err)
		}
		now := time.Now()
		select {
		case <-ctx.Done():
			return
		case <-time.After(now.Truncate(time.Minute).Add(time.Minute).Sub(now)):
		}
	}
}

// check son bakıştan now'a kadar zamanı gelenleri yollar. Nereye kadar bakıldığı veritabanında durur;
// sunucu yeniden başlayınca hatırlatma ne kaybolur ne de baştan gönderilir.
func (n *Notifier) check(ctx context.Context, now time.Time) error {
	after, err := n.store.RemindersCheckedAt(ctx)
	if err != nil {
		return err
	}
	if oldest := now.Add(-catchUp); after.Before(oldest) {
		after = oldest
	}
	now = now.Truncate(time.Second)
	subs, err := n.store.Subscriptions(ctx, now)
	if err != nil {
		return err
	}
	messages := map[string][][]byte{}
	var wg sync.WaitGroup
	for _, sub := range subs {
		list, ok := messages[sub.UserID]
		if !ok {
			items, err := n.store.All(ctx, sub.UserID)
			if err != nil {
				return err
			}
			for _, notice := range planner.Due(items, after, now) {
				list = append(list, encode(notice, now))
			}
			messages[sub.UserID] = list
		}
		wg.Go(func() {
			for _, message := range list {
				n.deliver(ctx, sub, message)
			}
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}
	return n.store.SetRemindersCheckedAt(ctx, now)
}

func (n *Notifier) deliver(ctx context.Context, sub store.Subscription, message []byte) {
	err := n.send(ctx, sub, message)
	for _, pause := range n.pauses {
		if !errors.Is(err, errRetry) {
			break
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
		err = n.send(ctx, sub, message)
	}
	if err = n.forget(ctx, sub, err); err != nil && ctx.Err() == nil {
		slog.Error("bildirim gönderilemedi", "err", err)
	}
}

// forget cihaz aboneliği bıraktıysa kaydını siler.
func (n *Notifier) forget(ctx context.Context, sub store.Subscription, err error) error {
	if errors.Is(err, errGone) {
		return errors.Join(err, n.store.DeleteSubscription(ctx, sub.UserID, sub.Endpoint))
	}
	return err
}

// Test cihaza deneme bildirimi yollar.
func (n *Notifier) Test(ctx context.Context, sub store.Subscription) error {
	text, _ := json.Marshal(message{Title: "Takvim", Body: "Bildirimler bu cihazda çalışıyor.", Tag: "test"})
	return n.forget(ctx, sub, n.send(ctx, sub, text))
}

// message, sw.js'in beklediği içeriktir.
type message struct {
	Title      string `json:"title"`
	Body       string `json:"body"`
	Tag        string `json:"tag"` // aynı öğenin yeni bildirimi eskisinin yerine geçer
	ID         string `json:"id,omitempty"`
	Occurrence string `json:"occurrence,omitempty"`
}

const maxTitle = 200

func encode(notice planner.Notice, now time.Time) []byte {
	e := notice.Entry
	title := []rune(e.Title)
	if len(title) > maxTitle {
		title = append(title[:maxTitle], '…')
	}
	text, _ := json.Marshal(message{
		Title: string(title), Body: describe(notice, now), Tag: e.ID + "/" + e.Occurrence, ID: e.ID, Occurrence: e.Occurrence,
	})
	return text
}

func describe(notice planner.Notice, now time.Time) string {
	e := notice.Entry
	switch {
	case e.Deadline != "" && (notice.Anchor == "deadline" || e.Start == ""):
		return "Deadline: " + when(e.Deadline, len(e.Deadline) == len(planner.DateLayout), now)
	case e.Start != "":
		text := when(e.Start, e.AllDay, now)
		return strings.ToUpper(text[:1]) + text[1:] // ilk harf rakam, b veya y
	default:
		return "Hatırlatma"
	}
}

var (
	months = [...]string{"Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran", "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"}
	days   = [...]string{"Pazar", "Pazartesi", "Salı", "Çarşamba", "Perşembe", "Cuma", "Cumartesi"}
)

func when(local string, untimed bool, now time.Time) string {
	date, _ := time.Parse(planner.DateLayout, local[:10])
	var text string
	switch local[:10] {
	case now.In(planner.Zone).Format(planner.DateLayout):
		text = "bugün"
	case now.In(planner.Zone).AddDate(0, 0, 1).Format(planner.DateLayout):
		text = "yarın"
	default:
		text = fmt.Sprintf("%d %s %s", date.Day(), months[date.Month()-1], days[date.Weekday()])
	}
	if !untimed {
		text += " " + local[11:]
	}
	return text
}
