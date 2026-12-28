package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type withKey struct{ key string }

func (k withKey) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+k.key)
	r.Host = "takvim.example.com" // ters vekil arkasındaki gibi
	return http.DefaultTransport.RoundTrip(r)
}

// Gerçek bir MCP istemcisiyle bütün araçlar.
func TestMCP(t *testing.T) {
	h, _ := setup(t)
	web := httptest.NewServer(h)
	defer web.Close()
	var made struct{ Key string }
	signIn(t, h, "a@example.com").must("POST", "/api/keys", `{"name":"claude"}`, &made)

	connect := func(key string) (*mcp.ClientSession, error) {
		client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
		return client.Connect(t.Context(), &mcp.StreamableClientTransport{
			Endpoint: web.URL + "/mcp", HTTPClient: &http.Client{Transport: withKey{key}}, DisableStandaloneSSE: true,
		}, nil)
	}
	if _, err := connect("yanlış"); err == nil {
		t.Fatal("geçersiz anahtarla bağlandı")
	}
	session, err := connect(made.Key)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.ListTools(t.Context(), nil)
	if err != nil || len(tools.Tools) != 8 {
		t.Fatalf("%+v %v", tools, err)
	}
	// Gösterim düzeni hem talimatta hem listeleyen araçların açıklamasında istemciye ulaşır.
	if text := session.InitializeResult().Instructions; !strings.Contains(text, "kendi satırında") {
		t.Fatal(text)
	}
	for _, tool := range tools.Tools {
		lists := tool.Name == "list_items" || tool.Name == "search_items"
		if strings.Contains(tool.Description, mcpLayout) != lists {
			t.Fatal(tool.Name, tool.Description)
		}
	}

	// call aracı çağırır; araç hata verdiyse metnini döndürür.
	call := func(name, args string, out any) string {
		t.Helper()
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: json.RawMessage(args)})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		text := result.Content[0].(*mcp.TextContent).Text
		if result.IsError {
			return text
		}
		if out != nil {
			if err := json.Unmarshal([]byte(text), out); err != nil {
				t.Fatal(err)
			}
		}
		return ""
	}
	list := func() []mcpEntry {
		t.Helper()
		var v mcpList
		if problem := call("list_items", `{"from":"2026-12-24","to":"2026-12-26"}`, &v); problem != "" {
			t.Fatal(problem)
		}
		if v.Now != "2026-12-24T12:00" || len(v.Categories) != 5 {
			t.Fatalf("%+v", v)
		}
		return v.Items
	}
	var change mcpChange
	if p := call("add_item", `{"title":"Ders","start":"2026-12-24T10:00","minutes":90,"category":"okul","subtasks":[{"title":"Kitap"}],"recurrence":{"freq":"daily","interval":1,"weekdays":null,"until":"","count":0}}`, &change); p != "" {
		t.Fatal(p)
	}
	id := change.ID
	if items := list(); len(items) != 3 || items[1].Occurrence != "2026-12-25" || items[1].Category != "Okul" || items[1].Minutes != 90 {
		t.Fatalf("%+v", items)
	}
	if p := call("edit_item", `{"id":"`+id+`","changes":{"title":"x"}}`, nil); !strings.Contains(p, "occurrence") {
		t.Fatalf("yol gösteren hata bekleniyordu: %q", p)
	}

	// Alt görev yalnızca o günde tamamlanır; seri bölünmez.
	subtask := list()[0].Subtasks[0].ID
	if p := call("complete_subtask", `{"id":"`+id+`","subtaskId":"`+subtask+`","done":true}`, nil); !strings.Contains(p, "occurrence") {
		t.Fatalf("yol gösteren hata bekleniyordu: %q", p)
	}
	if p := call("complete_subtask", `{"id":"`+id+`","subtaskId":"yok","occurrence":"2026-12-24","done":true}`, nil); !strings.Contains(p, "alt görev yok") {
		t.Fatal(p)
	}
	for _, done := range []bool{true, false} {
		if p := call("complete_subtask", fmt.Sprintf(`{"id":%q,"subtaskId":%q,"occurrence":"2026-12-24","done":%v}`, id, subtask, done), nil); p != "" {
			t.Fatal(p)
		}
		items := list()
		if len(items) != 3 || items[0].Subtasks[0].Done != done || items[1].Subtasks[0].Done || items[0].Done {
			t.Fatalf("%v: %+v", done, items)
		}
	}

	if p := call("edit_item", `{"id":"`+id+`","occurrence":"2026-12-25","scope":"this","changes":{"title":"Laboratuvar","start":"2026-12-25T15:00"}}`, nil); p != "" {
		t.Fatal(p)
	}
	if p := call("complete_item", `{"id":"`+id+`","occurrence":"2026-12-24","done":true}`, nil); p != "" {
		t.Fatal(p)
	}
	if p := call("delete_item", `{"id":"`+id+`","occurrence":"2026-12-26","scope":"this"}`, &change); p != "" {
		t.Fatal(p)
	}
	items := list()
	if len(items) != 2 || !items[0].Done && !items[1].Done {
		t.Fatalf("%+v", items)
	}
	if p := call("undo", `{"undoId":`+jsonNumber(change.UndoID)+`}`, nil); p != "" || len(list()) != 3 {
		t.Fatalf("geri alınmadı: %s", p)
	}
	var found mcpList
	if p := call("search_items", `{"query":"labo"}`, &found); p != "" || len(found.Items) != 1 {
		t.Fatalf("%s %+v", p, found)
	}
	if p := call("add_item", `{"title":"x","category":"Yok"}`, nil); !strings.Contains(p, `"Yok" kategorisi yok; olanlar: Acil, `) {
		t.Fatal(p)
	}
	if p := call("add_item", `{"title":"Rapor","category":"iş"}`, nil); p != "" {
		t.Fatal(p)
	}
	if p := call("search_items", `{"query":"rapor"}`, &found); p != "" || len(found.Items) != 1 || found.Items[0].Category != "İş" {
		t.Fatalf("%s %+v", p, found)
	}
}

// Tarayıcı oturumu MCP için yetmez.
func TestMCPRejectsCookies(t *testing.T) {
	h, _ := setup(t)
	if code := signIn(t, h, "a@example.com").do("POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, nil); code != 401 {
		t.Fatal(code)
	}
}
