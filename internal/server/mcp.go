package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"takvim/internal/planner"
	"takvim/internal/store"
)

const mcpInstructions = `Kullanıcının kişisel takvimi ve yapılacaklar listesi.
Bütün saatler Türkiye saatidir (UTC+3) ve YYYY-MM-DDTHH:MM biçimindedir.
Görev (task) tamamlanabilir; etkinlik (event) tamamlanmaz. start boşsa görev saatsizdir.
Tekrarlanan öğenin her günü id ve occurrence ile belirlenir; değiştirirken scope da gerekir.
Değiştiren her araç undoId döndürür; yanlış bir işlem undo aracıyla geri alınır.

Öğeleri kullanıcıya gösterirken bu düzen kullanılır:
- Her öğe kendi satırında, "- " ile başlar. Birden çok öğe tek cümlede sayılmaz.
- Her gün ayrı bölümdür; başlığı gün ve öğe sayısıdır: "Bugün (28 Aralık Pazartesi), 3 öğe:"
- Saatli öğe "14:00–15:00 Diş hekimi" diye yazılır ve saate göre sıralanır; tüm gün öğeleri önce gelir.
- Gecikenler (overdue) ve saatsiz görevler ayrı bölümlerdir. Gecikende önce tarih yazılır: "- 25 Aralık: Rapor"
- Boş bölüm yazılmaz. Tamamlananlar yalnızca sorulursa gösterilir.
- Tarih "28 Aralık" biçimindedir; id, occurrence ve undoId kullanıcıya gösterilmez.
- Listeden sonra en çok bir kısa cümle eklenir.
- Ekleme veya değişiklikten sonra tek satır yeter: "Eklendi: 2 Ocak Cumartesi 14:00–15:00 Diş hekimi"`

// mcpLayout düzenin özetidir. Sunucu talimatını yapay zekaya iletmeyen uygulama olabilir; araç açıklaması ise hep görünür.
const mcpLayout = ` Kullanıcıya gün gün bölümlerle, her öğe "- " ile ayrı satırda gösterilir; gecikenler ayrı bölümdedir.`

// mcpHandler yapay zekanın takvime eriştiği MCP uç noktasıdır. Yalnızca erişim anahtarı ve OAuth erişim kodu kabul edilir:
// tarayıcı çerezi geçerli olsaydı başka bir site kullanıcının adına istek atmayı deneyebilirdi.
func (s *Server) mcpHandler() http.Handler {
	type userKey struct{}
	transport := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		return s.mcpServer(r.Context().Value(userKey{}).(store.User))
	}, &mcp.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, MaxRequestBodyBytes: maxBody,
		// Sunucu ters vekilin arkasındadır: istek 127.0.0.1'den gelir, Host başlığı sitenin adıdır.
		DisableLocalhostProtection: true,
	})
	return handler(func(w http.ResponseWriter, r *http.Request) error {
		user, err := s.mcpUser(r.Context(), bearer(r))
		if errors.Is(err, store.ErrNotFound) {
			challenge := fmt.Sprintf("Bearer resource_metadata=%q, scope=%q", origin(r)+resourcePath+"/mcp", oauthScope)
			if bearer(r) != "" {
				challenge += `, error="invalid_token"`
			}
			w.Header().Set("WWW-Authenticate", challenge)
			return apiError{http.StatusUnauthorized, "bad_key"}
		} else if err != nil {
			return err
		}
		transport.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey{}, user)))
		return nil
	})
}

// mcpEntry öğenin yapay zekaya verilen kısa halidir.
type mcpEntry struct {
	ID         string              `json:"id"`
	Occurrence string              `json:"occurrence,omitempty"`
	Kind       string              `json:"kind"`
	Title      string              `json:"title"`
	Start      string              `json:"start,omitempty"`
	Minutes    int                 `json:"minutes,omitempty"`
	AllDay     bool                `json:"allDay,omitempty"`
	Deadline   string              `json:"deadline,omitempty"`
	Done       bool                `json:"done,omitempty"`
	Overdue    bool                `json:"overdue,omitempty"`
	Priority   int                 `json:"priority,omitempty"`
	Category   string              `json:"category,omitempty"`
	Note       string              `json:"note,omitempty"`
	Subtasks   []planner.Subtask   `json:"subtasks,omitempty"`
	Recurrence *planner.Recurrence `json:"recurrence,omitempty"`
	Reminders  []planner.Reminder  `json:"reminders,omitempty"`
}

type mcpList struct {
	Now        string     `json:"now"`
	Categories []string   `json:"categories,omitempty"`
	Items      []mcpEntry `json:"items"`
}

type mcpChange struct {
	ID     string `json:"id,omitempty"`
	UndoID int64  `json:"undoId"`
}

// mcpFields öğenin yazılabilen alanlarıdır; verilmeyen alan değişmez.
type mcpFields struct {
	Title      *string             `json:"title,omitempty"`
	Kind       *string             `json:"kind,omitempty" jsonschema:"task veya event; varsayılan task"`
	Start      *string             `json:"start,omitempty" jsonschema:"YYYY-MM-DDTHH:MM; tüm gün için T00:00; saatsiz görev için boş metin"`
	Minutes    *int                `json:"minutes,omitempty" jsonschema:"süre, dakika; tüm gün öğesinde gün başına 1440"`
	AllDay     *bool               `json:"allDay,omitempty"`
	Deadline   *string             `json:"deadline,omitempty" jsonschema:"YYYY-MM-DD veya YYYY-MM-DDTHH:MM; kaldırmak için boş metin"`
	Priority   *int                `json:"priority,omitempty" jsonschema:"0 yok, 1 düşük, 2 orta, 3 yüksek"`
	Category   *string             `json:"category,omitempty" jsonschema:"var olan bir kategorinin adı; kaldırmak için boş metin"`
	Note       *string             `json:"note,omitempty"`
	Subtasks   *[]mcpSubtask       `json:"subtasks,omitempty" jsonschema:"listenin tamamı; eskisinin yerine geçer"`
	Reminders  *[]planner.Reminder `json:"reminders,omitempty" jsonschema:"anchor start veya deadline ise minutes kadar önce, at ise at anında; verilmezse yeni öğe son eklenenin hatırlatmalarını alır"`
	Recurrence *planner.Recurrence `json:"recurrence,omitempty" jsonschema:"freq daily, weekly veya monthly; weekdays 0 pazartesi; until YYYY-MM-DD; count 0 sınırsız"`
}

type mcpSubtask struct {
	ID    string `json:"id,omitempty" jsonschema:"var olan alt görevin kimliği; yenide boş"`
	Title string `json:"title"`
	Done  bool   `json:"done,omitempty"`
}

type mcpTarget struct {
	ID         string `json:"id"`
	Occurrence string `json:"occurrence,omitempty" jsonschema:"tekrarlanan öğede günün tarihi, YYYY-MM-DD"`
	Scope      string `json:"scope,omitempty" jsonschema:"tekrarlanan öğede this, following veya all"`
}

func (s *Server) mcpServer(u store.User) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "takvim", Version: "1"}, &mcp.ServerOptions{Instructions: mcpInstructions})
	reads := &mcp.ToolAnnotations{ReadOnlyHint: true}
	no := false
	writes, deletes := &mcp.ToolAnnotations{DestructiveHint: &no}, &mcp.ToolAnnotations{}

	addTool(server, "list_items", "Verilen günlerdeki öğeleri, gecikenleri ve saatsiz görevleri verir. En çok 62 gün."+mcpLayout, reads,
		func(ctx context.Context, in struct {
			From string `json:"from" jsonschema:"ilk gün, YYYY-MM-DD"`
			To   string `json:"to" jsonschema:"son gün (dahil), YYYY-MM-DD"`
		}) (mcpList, error) {
			from, fromErr := time.ParseInLocation(planner.DateLayout, in.From, planner.Zone)
			to, toErr := time.ParseInLocation(planner.DateLayout, in.To, planner.Zone)
			to = to.AddDate(0, 0, 1)
			if fromErr != nil || toErr != nil || !from.Before(to) || to.Sub(from) > maxDays*24*time.Hour {
				return mcpList{}, errMCP("from ve to geçerli olmalı, arada en çok 62 gün olabilir")
			}
			items, err := s.store.Visible(ctx, u.ID, from, to, s.now())
			if err != nil {
				return mcpList{}, err
			}
			return s.mcpEntries(ctx, u, planner.Entries(items, from, to, s.now()))
		})
	addTool(server, "search_items", "Bütün takvimde başlık, not ve alt görevlerde arar."+mcpLayout, reads,
		func(ctx context.Context, in struct {
			Query string `json:"query"`
		}) (mcpList, error) {
			if len(in.Query) > 200 {
				return mcpList{}, planner.ErrInvalid
			}
			items, err := s.store.All(ctx, u.ID)
			if err != nil {
				return mcpList{}, err
			}
			return s.mcpEntries(ctx, u, planner.Search(items, in.Query, s.now()))
		})
	addTool(server, "add_item", "Yeni görev veya etkinlik ekler. title gereklidir; event için start da gereklidir.", writes,
		func(ctx context.Context, in mcpFields) (mcpChange, error) {
			patch, err := s.mcpPatch(ctx, u, in)
			if err != nil {
				return mcpChange{}, err
			}
			reminders, err := s.store.LastReminders(ctx, u.ID)
			if err != nil {
				return mcpChange{}, err
			}
			it, err := planner.New(patch, reminders, store.NewID)
			if err != nil {
				return mcpChange{}, err
			}
			result, err := s.store.Add(ctx, u.ID, it)
			return mcpChange{ID: it.ID, UndoID: result.UndoID}, err
		})
	addTool(server, "edit_item", "Öğenin yalnızca verilen alanlarını değiştirir. Tekrarlanan öğede scope following veya all iken alt görevlerin done alanı yok sayılır; onun için complete_subtask kullanılır.", writes,
		func(ctx context.Context, in struct {
			mcpTarget
			Changes          mcpFields `json:"changes"`
			RemoveRecurrence bool      `json:"removeRecurrence,omitempty" jsonschema:"tekrarı kaldırır, verilen gün kalır"`
		}) (mcpChange, error) {
			patch, err := s.mcpPatch(ctx, u, in.Changes)
			if err != nil {
				return mcpChange{}, err
			}
			if in.RemoveRecurrence {
				patch.Recurrence = json.RawMessage("null")
			}
			return s.mcpUpdate(ctx, u, in.ID, func(it planner.Item) ([]planner.Item, error) {
				return planner.Edit(it, patch, planner.Scope(in.Scope), in.Occurrence, store.NewID)
			})
		})
	addTool(server, "complete_item", "Görevi tamamlar; done false ise yeniden açar.", writes,
		func(ctx context.Context, in struct {
			ID         string `json:"id"`
			Occurrence string `json:"occurrence,omitempty" jsonschema:"tekrarlanan görevde günün tarihi"`
			Done       bool   `json:"done"`
		}) (mcpChange, error) {
			return s.mcpUpdate(ctx, u, in.ID, func(it planner.Item) ([]planner.Item, error) {
				return planner.SetDone(it, in.Occurrence, in.Done, s.now())
			})
		})
	addTool(server, "complete_subtask", "Tek alt görevi tamamlar; done false ise yeniden açar. Tekrarlanan öğede yalnızca verilen günü etkiler, seriyi bölmez.", writes,
		func(ctx context.Context, in struct {
			ID         string `json:"id"`
			SubtaskID  string `json:"subtaskId" jsonschema:"list_items veya search_items sonucundaki alt görev kimliği"`
			Occurrence string `json:"occurrence,omitempty" jsonschema:"tekrarlanan öğede günün tarihi"`
			Done       bool   `json:"done"`
		}) (mcpChange, error) {
			return s.mcpUpdate(ctx, u, in.ID, func(it planner.Item) ([]planner.Item, error) {
				if !slices.ContainsFunc(it.Subtasks, func(v planner.Subtask) bool { return v.ID == in.SubtaskID }) {
					return nil, errMCP("bu öğede böyle bir alt görev yok; subtaskId değerini list_items verir")
				}
				return planner.SetSubtaskDone(it, in.Occurrence, in.SubtaskID, in.Done)
			})
		})
	addTool(server, "delete_item", "Öğeyi siler. Silinen 30 gün çöp kutusunda kalır.", deletes,
		func(ctx context.Context, in mcpTarget) (mcpChange, error) {
			return s.mcpUpdate(ctx, u, in.ID, func(it planner.Item) ([]planner.Item, error) {
				return planner.Delete(it, planner.Scope(in.Scope), in.Occurrence, s.now())
			})
		})
	addTool(server, "undo", "Bir işlemi geri alır. Dönen undoId ile yeniden çağırmak işlemi ileri alır.", writes,
		func(ctx context.Context, in struct {
			UndoID int64 `json:"undoId"`
		}) (mcpChange, error) {
			result, err := s.store.Undo(ctx, u.ID, in.UndoID)
			return mcpChange{UndoID: result.UndoID}, err
		})
	return server
}

var mcpErrors = map[error]string{
	planner.ErrTitle:          "title gerekli",
	planner.ErrInvalid:        "alanlardan birinin değeri veya biçimi geçersiz",
	planner.ErrDuration:       "minutes en az 5 olmalı",
	planner.ErrEventStart:     "event için start gerekli",
	planner.ErrRepeatStart:    "tekrar için start gerekli",
	planner.ErrRepeatDeadline: "tekrarlanan öğede deadline kullanılamaz",
	planner.ErrRepeatThis:     "tekrar kuralı yalnızca scope following veya all ile değişir",
	planner.ErrOccurrence:     "bu öğe tekrarlanıyor: var olan bir günü occurrence ile, kapsamı scope ile ver",
	planner.ErrNotTask:        "etkinlik tamamlanmaz",
	store.ErrNotFound:         "böyle bir öğe veya işlem yok",
	store.ErrConflict:         "öğe bu arada değişti; yeniden oku",
	store.ErrTooMany:          "hesabın öğe sınırına ulaşıldı",
}

// errMCP yapay zekaya gösterilebilecek hatadır; diğerleri günlüğe yazılır.
type errMCP string

func (e errMCP) Error() string { return string(e) }

func addTool[In, Out any](server *mcp.Server, name, description string, hints *mcp.ToolAnnotations, run func(context.Context, In) (Out, error)) {
	mcp.AddTool(server, &mcp.Tool{Name: name, Description: description, Annotations: hints},
		func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
			out, err := run(ctx, in)
			if err == nil {
				return nil, out, nil
			}
			for known, text := range mcpErrors {
				if errors.Is(err, known) {
					return nil, out, errMCP(text)
				}
			}
			var shown errMCP
			if !errors.As(err, &shown) {
				slog.Error("mcp aracı başarısız", "tool", name, "err", err)
				err = errMCP("sunucuda hata oluştu")
			}
			return nil, out, err
		})
}

func (s *Server) mcpUpdate(ctx context.Context, u store.User, id string, fn func(planner.Item) ([]planner.Item, error)) (mcpChange, error) {
	result, err := s.store.Update(ctx, u.ID, id, 0, fn)
	return mcpChange{ID: id, UndoID: result.UndoID}, err
}

func (s *Server) mcpPatch(ctx context.Context, u store.User, in mcpFields) (planner.Patch, error) {
	p := planner.Patch{Kind: in.Kind, Title: in.Title, Note: in.Note, Priority: in.Priority, Start: in.Start,
		Duration: in.Minutes, AllDay: in.AllDay, Deadline: in.Deadline, Reminders: in.Reminders}
	if in.Subtasks != nil {
		subtasks := []planner.Subtask{}
		for _, v := range *in.Subtasks {
			subtasks = append(subtasks, planner.Subtask(v))
		}
		p.Subtasks = &subtasks
	}
	if in.Recurrence != nil {
		rule, err := json.Marshal(in.Recurrence)
		if err != nil {
			return p, err
		}
		p.Recurrence = rule
	}
	if in.Category != nil {
		id := ""
		if *in.Category != "" {
			categories, err := s.store.Categories(ctx, u.ID)
			if err != nil {
				return p, err
			}
			i := slices.IndexFunc(categories, func(c store.Category) bool { return planner.SameName(c.Name, *in.Category) })
			if i < 0 {
				names := make([]string, len(categories))
				for i, c := range categories {
					names[i] = c.Name
				}
				return p, errMCP(fmt.Sprintf("%q kategorisi yok; olanlar: %s", *in.Category, strings.Join(names, ", ")))
			}
			id = categories[i].ID
		}
		p.CategoryID = &id
	}
	return p, nil
}

func (s *Server) mcpEntries(ctx context.Context, u store.User, entries []planner.Entry) (mcpList, error) {
	categories, err := s.store.Categories(ctx, u.ID)
	if err != nil {
		return mcpList{}, err
	}
	names := map[string]string{}
	list := mcpList{Now: s.now().In(planner.Zone).Format(planner.LocalLayout), Items: []mcpEntry{}}
	for _, c := range categories {
		names[c.ID] = c.Name
		list.Categories = append(list.Categories, c.Name)
	}
	for _, e := range entries {
		v := mcpEntry{ID: e.ID, Occurrence: e.Occurrence, Kind: e.Kind, Title: e.Title, Start: e.Start, AllDay: e.AllDay,
			Deadline: e.Deadline, Done: e.Done, Overdue: e.Overdue, Priority: e.Priority, Category: names[e.CategoryID],
			Note: e.Note, Subtasks: e.Subtasks, Recurrence: e.Recurrence, Reminders: e.Reminders}
		if e.Start != "" {
			v.Minutes = e.Duration
		}
		list.Items = append(list.Items, v)
	}
	return list, nil
}
