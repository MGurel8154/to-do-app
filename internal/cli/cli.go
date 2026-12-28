// Package cli takvimi terminalden kullanır: listeler, ekler, arar, tamamlar, siler.
package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"takvim/internal/planner"
	"takvim/internal/store"
)

const Usage = `  takvim baglan   -url https://...        erişim anahtarını sorar ve kaydeder
  takvim liste    [-gun 7]                bugünden başlayarak planı gösterir
  takvim ekle     "Başlık" [-tarih yarın] [-saat 14:00] [-sure 60] [-deadline 2026-12-31]
                  [-kategori Okul] [-not metin] [-oncelik 0-3] [-hatirlat dakika] [-etkinlik]
  takvim ara      kelime
  takvim tamamla  N                       N, son listedeki numaradır
  takvim ac       N                       tamamlananı yeniden açar
  takvim sil      N [-hepsi]              -hepsi, tekrarlanan öğenin bütün günlerini siler
  takvim geri                             terminalden yapılan son değişikliği geri alır`

// App bir komutun dış dünyasıdır; testte değiştirilebilir.
type App struct {
	Out     io.Writer
	Now     func() time.Time
	Config  string                 // anahtarın durduğu dosya
	State   string                 // son listenin durduğu dosya
	ReadKey func() (string, error) // anahtarı ekranda göstermeden okur
}

// state numaraların hangi öğeye ait olduğunu ve geri alınacak işlemi hatırlar.
type state struct {
	Items []item `json:"items"`
	Undo  int64  `json:"undo"`
}

type item struct {
	ID         string `json:"id"`
	Occurrence string `json:"occurrence"`
	Title      string `json:"title"`
}

func New(out io.Writer, readKey func() (string, error)) (*App, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	return &App{
		Out: out, Now: time.Now, ReadKey: readKey,
		Config: filepath.Join(config, "takvim", "baglanti.json"), State: filepath.Join(cache, "takvim", "son.json"),
	}, nil
}

// Commands bu paketin tanıdığı komutlardır.
var Commands = []string{"baglan", "liste", "ekle", "ara", "tamamla", "ac", "sil", "geri"}

func (a *App) Run(command string, args []string) error {
	if command == "baglan" {
		return a.connect(args)
	}
	var c client
	if err := load(a.Config, &c); err != nil {
		return errors.New("önce `takvim baglan -url https://...` ile bağlan")
	}
	switch command {
	case "liste":
		return a.list(c, args)
	case "ekle":
		return a.add(c, args)
	case "ara":
		return a.search(c, args)
	case "tamamla", "ac":
		return a.setDone(c, args, command == "tamamla")
	case "sil":
		return a.remove(c, args)
	case "geri":
		return a.undo(c)
	}
	return errors.New("bilinmeyen komut")
}

func load(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

func save(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// Önce geçici dosyaya yazılır: yarım kalan yazma eskisini bozmaz, izin baştan 0600 olur.
	temp := path + ".yeni"
	os.Remove(temp)
	if err := os.WriteFile(temp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(temp, path)
}

// parse seçenekleri başlıktan önce de sonra da kabul eder.
func parse(flags *flag.FlagSet, args []string) (string, error) {
	flags.SetOutput(io.Discard)
	var words []string
	for {
		if err := flags.Parse(args); err != nil {
			return "", err
		}
		if flags.NArg() == 0 {
			return strings.Join(words, " "), nil
		}
		words = append(words, flags.Arg(0))
		args = flags.Args()[1:]
	}
}

func (a *App) connect(args []string) error {
	flags := flag.NewFlagSet("baglan", flag.ContinueOnError)
	address := flags.String("url", "", "")
	if _, err := parse(flags, args); err != nil {
		return err
	}
	base, err := checkURL(*address)
	if err != nil {
		return err
	}
	key, err := a.ReadKey()
	if err != nil {
		return err
	}
	c := client{URL: base, Key: strings.TrimSpace(key)}
	var me struct{ Email string }
	if err := c.call("GET", "/me", nil, &me); err != nil {
		return err
	}
	if err := save(a.Config, c); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "Bağlandı: %s\n", clean(me.Email))
	return nil
}

func (a *App) today() string { return a.Now().In(planner.Zone).Format(planner.DateLayout) }

func (a *App) list(c client, args []string) error {
	flags := flag.NewFlagSet("liste", flag.ContinueOnError)
	days := flags.Int("gun", 7, "")
	if rest, err := parse(flags, args); err != nil || rest != "" {
		return errors.Join(err, errors.New("kullanım: takvim liste [-gun 7]"))
	}
	if *days < 1 || *days > 60 {
		return errors.New("-gun 1 ile 60 arasında olmalı")
	}
	from := a.today()
	to := shift(from, *days)
	var v view
	if err := c.call("GET", "/view?from="+from+"&to="+to, nil, &v); err != nil {
		return err
	}

	groups := map[string][]planner.Entry{}
	const late, untimed = "0", "9" // tarihlerden önce ve sonra sıralanır
	for _, e := range v.Entries {
		due := e.Deadline[:min(10, len(e.Deadline))]
		switch day := e.Start[:min(10, len(e.Start))]; {
		case day == "" && e.Done:
		// Saatsiz görev, teslimi bugün veya yarınsa o günün işidir.
		case day == "" && due < to && (due == from || due == shift(from, 1)):
			groups[due] = append(groups[due], e)
		case day == "" && e.Overdue:
			groups[late] = append(groups[late], e)
		case day == "":
			groups[untimed] = append(groups[untimed], e)
		case day >= from && day < to:
			groups[day] = append(groups[day], e)
		case day != "" && day < from && e.Overdue:
			groups[late] = append(groups[late], e)
		case day != "" && day < from && !e.Done && ends(e) > from+"T00:00":
			groups[from] = append(groups[from], e) // önceden başlayıp süren
		}
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var shown []planner.Entry
	for _, k := range keys {
		switch k {
		case late:
			fmt.Fprintln(a.Out, "Gecikenler")
		case untimed:
			fmt.Fprintln(a.Out, "Saatsiz")
		default:
			fmt.Fprintln(a.Out, a.dayName(k))
		}
		group := groups[k]
		if k != untimed {
			slices.SortStableFunc(group, func(x, y planner.Entry) int { return strings.Compare(x.Start, y.Start) })
		}
		for _, e := range group {
			shown = append(shown, e)
			a.print(len(shown), e, v.Categories, k == late)
		}
	}
	if len(shown) == 0 {
		fmt.Fprintln(a.Out, "Plan yok.")
	}
	return a.remember(shown)
}

func (a *App) search(c client, args []string) error {
	query := strings.Join(args, " ")
	if strings.TrimSpace(query) == "" {
		return errors.New("kullanım: takvim ara kelime")
	}
	var found []planner.Entry
	if err := c.call("GET", "/search?q="+url.QueryEscape(query), nil, &found); err != nil {
		return err
	}
	for i, e := range found {
		a.print(i+1, e, nil, true)
	}
	if len(found) == 0 {
		fmt.Fprintln(a.Out, "Eşleşen öğe yok.")
	}
	return a.remember(found)
}

func (a *App) add(c client, args []string) error {
	flags := flag.NewFlagSet("ekle", flag.ContinueOnError)
	date := flags.String("tarih", "", "")
	clock := flags.String("saat", "", "")
	duration := flags.Int("sure", 0, "")
	deadline := flags.String("deadline", "", "")
	category := flags.String("kategori", "", "")
	note := flags.String("not", "", "")
	priority := flags.Int("oncelik", 0, "")
	remind := flags.Int("hatirlat", -1, "")
	event := flags.Bool("etkinlik", false, "")
	title, err := parse(flags, args)
	if err != nil {
		return err
	}
	if title == "" {
		return errors.New(`kullanım: takvim ekle "Başlık" [-tarih yarın] [-saat 14:00]`)
	}
	fields := map[string]any{"title": title, "note": *note, "priority": *priority}
	if *event {
		fields["kind"] = planner.KindEvent
	}
	if *date != "" || *clock != "" {
		day, err := a.date(*date)
		if err != nil {
			return err
		}
		if *clock == "" {
			fields["start"], fields["allDay"] = day+"T00:00", true
		} else {
			at, err := time.Parse("15:04", *clock)
			if err != nil {
				return errors.New("-saat 14:30 biçiminde olmalı")
			}
			fields["start"] = day + "T" + at.Format("15:04")
		}
	}
	if *duration != 0 {
		fields["duration"] = *duration
	}
	if *deadline != "" {
		day, at, _ := strings.Cut(strings.Replace(*deadline, "T", " ", 1), " ")
		if day, err = a.date(day); err != nil {
			return err
		}
		if at != "" {
			day += "T" + at
		}
		fields["deadline"] = day
	}
	if *remind >= 0 {
		anchor := "start"
		if fields["start"] == nil {
			anchor = "deadline"
		}
		fields["reminders"] = []planner.Reminder{{Anchor: anchor, Minutes: *remind}}
	}
	if *category != "" {
		id, err := a.category(c, *category)
		if err != nil {
			return err
		}
		fields["categoryId"] = id
	}
	var made struct {
		store.Result
		ID string
	}
	if err := c.call("POST", "/items", fields, &made); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "Eklendi: %s\n", clean(title))
	return a.changed(made.UndoID)
}

func (a *App) category(c client, name string) (string, error) {
	var v view
	if err := c.call("GET", "/view?from="+a.today()+"&to="+shift(a.today(), 1), nil, &v); err != nil {
		return "", err
	}
	var names []string
	for _, k := range v.Categories {
		if planner.SameName(k.Name, name) {
			return k.ID, nil
		}
		names = append(names, clean(k.Name))
	}
	return "", fmt.Errorf("%q kategorisi yok; olanlar: %s", name, strings.Join(names, ", "))
}

func (a *App) setDone(c client, args []string, done bool) error {
	chosen, err := a.pick(strings.Join(args, " "))
	if err != nil {
		return err
	}
	var result store.Result
	if err := c.call("POST", "/items/"+chosen.ID+"/done", map[string]any{"occurrence": chosen.Occurrence, "done": done}, &result); err != nil {
		return err
	}
	text := "Tamamlandı"
	if !done {
		text = "Yeniden açıldı"
	}
	fmt.Fprintf(a.Out, "%s: %s\n", text, clean(chosen.Title))
	return a.changed(result.UndoID)
}

func (a *App) remove(c client, args []string) error {
	flags := flag.NewFlagSet("sil", flag.ContinueOnError)
	all := flags.Bool("hepsi", false, "")
	number, err := parse(flags, args)
	if err != nil {
		return err
	}
	chosen, err := a.pick(number)
	if err != nil {
		return err
	}
	scope := planner.ScopeAll
	if chosen.Occurrence != "" && !*all {
		scope = planner.ScopeThis
	}
	var result store.Result
	if err := c.call("DELETE", "/items/"+chosen.ID, map[string]any{"occurrence": chosen.Occurrence, "scope": scope}, &result); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "Silindi: %s (geri almak için: takvim geri)\n", clean(chosen.Title))
	return a.changed(result.UndoID)
}

func (a *App) undo(c client) error {
	var s state
	if load(a.State, &s); s.Undo == 0 {
		return errors.New("geri alınacak işlem yok")
	}
	if err := c.call("POST", "/undo/"+strconv.FormatInt(s.Undo, 10), nil, nil); err != nil {
		return err
	}
	fmt.Fprintln(a.Out, "Geri alındı.")
	return a.changed(0)
}

// pick son listedeki numaranın öğesini verir.
func (a *App) pick(number string) (item, error) {
	n, err := strconv.Atoi(number)
	if err != nil {
		return item{}, errors.New("listedeki numarayı yaz, örneğin: takvim tamamla 2")
	}
	var s state
	if load(a.State, &s); n < 1 || n > len(s.Items) {
		return item{}, errors.New("bu numara son listede yok; önce `takvim liste` de")
	}
	return s.Items[n-1], nil
}

func (a *App) remember(entries []planner.Entry) error {
	var s state
	load(a.State, &s)
	s.Items = []item{}
	for _, e := range entries {
		s.Items = append(s.Items, item{e.ID, e.Occurrence, e.Title})
	}
	return save(a.State, s)
}

func (a *App) changed(undo int64) error {
	var s state
	load(a.State, &s)
	s.Undo = undo
	return save(a.State, s)
}

// clean başka yerden gelmiş metindeki terminal denetim karakterlerini atar.
func clean(text string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, text)
}
