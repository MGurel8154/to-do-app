package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"takvim/internal/notify"
	"takvim/internal/store"
)

// Gerçek bir MCP istemcisi yalnızca adresi bilerek bağlanır: keşif, kayıt, izin, kod ve erişim.
func TestOAuthWithRealClient(t *testing.T) {
	h, _ := setup(t)
	web := httptest.NewServer(h)
	defer web.Close()
	c := signIn(t, h, "a@example.com")
	authorizer, err := auth.NewAuthorizationCodeHandler(&auth.AuthorizationCodeHandlerConfig{
		DynamicClientRegistrationConfig: &auth.DynamicClientRegistrationConfig{Metadata: &oauthex.ClientRegistrationMetadata{
			ClientName: "Deneme", RedirectURIs: []string{"http://localhost:3118/callback"}}},
		AuthorizationCodeFetcher: func(_ context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
			u, err := url.Parse(args.URL)
			if err != nil {
				return nil, err
			}
			var answer struct{ Redirect string }
			c.doHost(u.Host, "POST", "/api/authorize?"+u.RawQuery, `{"allow":true}`, &answer)
			back, err := url.Parse(answer.Redirect)
			if err != nil {
				return nil, err
			}
			q := back.Query()
			return &auth.AuthorizationResult{Code: q.Get("code"), State: q.Get("state"), Iss: q.Get("iss")}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(t.Context(),
		&mcp.StreamableClientTransport{Endpoint: web.URL + "/mcp", OAuthHandler: authorizer, DisableStandaloneSSE: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "add_item", Arguments: map[string]any{"title": "OAuth'tan"}}); err != nil {
		t.Fatal(err)
	}
	if entries := c.entries(); len(entries) != 1 || entries[0].Title != "OAuth'tan" {
		t.Fatalf("%+v", entries)
	}
	var apps []struct{ Name, Host, UsedAt string }
	c.must("GET", "/api/connections", "", &apps)
	if len(apps) != 1 || apps[0].Name != "Deneme" || apps[0].Host != "localhost" || apps[0].UsedAt == "" {
		t.Fatalf("%+v", apps)
	}
}

func (c *client) doHost(host, method, path, body string, out any) int {
	c.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Host = host
	r.Header.Set("Content-Type", "application/json")
	if c.cookie != nil {
		r.AddCookie(c.cookie)
	}
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
		c.t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
	}
	return w.Code
}

const (
	verifier  = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk" // RFC 7636, ek B
	challenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	claude    = "https://claude.ai/api/mcp/auth_callback"
)

type oauthSetup struct {
	*client
	st  *store.Store
	now time.Time
}

func oauth(t *testing.T) *oauthSetup {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "v.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	for _, email := range []string{"a@example.com", "b@example.com"} {
		if err := st.CreateUser(t.Context(), email, HashPassword(password)); err != nil {
			t.Fatal(err)
		}
	}
	notifier, err := notify.New(t.Context(), st)
	if err != nil {
		t.Fatal(err)
	}
	o := &oauthSetup{st: st, now: time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)}
	h := newServer(st, notifier, func() time.Time { return o.now }).routes(fstest.MapFS{"index.html": {Data: []byte("sayfa")}})
	o.client = signIn(t, h, "a@example.com")
	return o
}

type answer map[string]any

func (o *oauthSetup) post(path, contentType, body string, headers ...string) (int, answer) {
	o.t.Helper()
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	r.Header.Set("Content-Type", contentType)
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	o.h.ServeHTTP(w, r)
	var a answer
	if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
		o.t.Fatalf("%s: %d %s", path, w.Code, w.Body)
	}
	return w.Code, a
}

func (o *oauthSetup) register(method string, uris ...string) answer {
	o.t.Helper()
	body, _ := json.Marshal(map[string]any{"client_name": "Claude\u202e", "redirect_uris": uris, "token_endpoint_auth_method": method, "application_type": "web"})
	code, a := o.post("/oauth/register", "application/json", string(body))
	if code != 201 {
		o.t.Fatal(code, a)
	}
	return a
}

func query(clientID, redirect string, changes ...string) string {
	q := url.Values{"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {redirect}, "code_challenge": {challenge},
		"code_challenge_method": {"S256"}, "state": {"durum&1"}, "resource": {"https://example.com/mcp"}}
	for i := 0; i < len(changes); i += 2 {
		q.Set(changes[i], changes[i+1])
	}
	return "/api/authorize?" + q.Encode()
}

// allow izin verir ve dönüş adresindeki değerleri verir.
func (o *oauthSetup) allow(path string) url.Values {
	o.t.Helper()
	var a struct{ Redirect string }
	o.must("POST", path, `{"allow":true}`, &a)
	u, err := url.Parse(a.Redirect)
	if err != nil {
		o.t.Fatal(err)
	}
	return u.Query()
}

func (o *oauthSetup) token(fields ...string) (int, answer) {
	o.t.Helper()
	form := url.Values{}
	for i := 0; i < len(fields); i += 2 {
		form.Set(fields[i], fields[i+1])
	}
	return o.post("/oauth/token", "application/x-www-form-urlencoded", form.Encode())
}

func (o *oauthSetup) redeem(id, code string) (int, answer) {
	return o.token("grant_type", "authorization_code", "client_id", id, "code", code, "code_verifier", verifier, "redirect_uri", claude)
}

func (o *oauthSetup) refresh(id string, token any) (int, answer) {
	return o.token("grant_type", "refresh_token", "client_id", id, "refresh_token", token.(string))
}

// works erişim kodunun /mcp'de geçip geçmediğini söyler.
func (o *oauthSetup) works(token any) bool {
	r := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("Authorization", "Bearer "+token.(string))
	w := httptest.NewRecorder()
	o.h.ServeHTTP(w, r)
	if w.Code == 401 && !strings.Contains(w.Header().Get("WWW-Authenticate"), `resource_metadata="https://example.com/.well-known/oauth-protected-resource/mcp"`) {
		o.t.Fatal(w.Header())
	}
	return w.Code == 200
}

func TestOAuthTokens(t *testing.T) {
	o := oauth(t)
	id := o.register("none", claude)["client_id"].(string)
	var info struct {
		Name, Host string
		Local      bool
	}
	o.must("GET", query(id, claude), "", &info)
	if info.Name != "Claude" || info.Host != "claude.ai" || info.Local {
		t.Fatalf("%+v", info)
	}
	back := o.allow(query(id, claude))
	if back.Get("state") != "durum&1" || back.Get("iss") != "https://example.com" {
		t.Fatal(back)
	}
	code := back.Get("code")
	for name, fields := range map[string][]string{
		"yanlış doğrulayıcı": {"client_id", id, "code", code, "code_verifier", "x"},
		"doğrulayıcı yok":    {"client_id", id, "code", code},
		"başka adres":        {"client_id", id, "code", code, "code_verifier", verifier, "redirect_uri", "https://kotu.example/"},
		"başka uygulama":     {"client_id", o.register("none", claude)["client_id"].(string), "code", code, "code_verifier", verifier},
	} {
		if status, a := o.token(append(fields, "grant_type", "authorization_code")...); status != 400 || a["error"] != "invalid_grant" {
			t.Errorf("%s: %d %v", name, status, a)
		}
	}
	status, first := o.redeem(id, code)
	if status != 200 || first["token_type"] != "Bearer" || first["expires_in"] != 3600.0 || !o.works(first["access_token"]) {
		t.Fatal(status, first)
	}
	// Erişim kodu yalnızca MCP içindir; yenileme kodu erişim yerine geçmez.
	r := httptest.NewRequest("GET", "/api/me", nil)
	r.Header.Set("Authorization", "Bearer "+first["access_token"].(string))
	w := httptest.NewRecorder()
	o.h.ServeHTTP(w, r)
	if w.Code != 401 || o.works(first["refresh_token"]) {
		t.Fatal(w.Code)
	}

	o.now = o.now.Add(time.Hour + time.Second)
	if o.works(first["access_token"]) {
		t.Fatal("süresi dolan kod çalıştı")
	}
	_, second := o.refresh(id, first["refresh_token"])
	if !o.works(second["access_token"]) || second["refresh_token"] == first["refresh_token"] {
		t.Fatal(second)
	}
	// Yanıtı alamayan uygulama hemen yeniden sorabilir; ikisi de çalışır.
	o.now = o.now.Add(30 * time.Second)
	if status, again := o.refresh(id, first["refresh_token"]); status != 200 || !o.works(again["access_token"]) || !o.works(second["access_token"]) {
		t.Fatal(status, again)
	}
	// Eski yenileme kodu sonradan gelirse çalınmıştır: bağlantı bütünüyle kapanır.
	o.now = o.now.Add(2 * time.Minute)
	if status, a := o.refresh(id, first["refresh_token"]); status != 400 || a["error"] != "invalid_grant" {
		t.Fatal(status, a)
	}
	if o.works(second["access_token"]) {
		t.Fatal("çalınma sonrası bağlantı açık kaldı")
	}

	// Aynı kod ikinci kez kullanılırsa ilk alınan erişim de kapanır.
	code = o.allow(query(id, claude)).Get("code")
	_, first = o.redeem(id, code)
	if status, _ := o.redeem(id, code); status != 400 || o.works(first["access_token"]) {
		t.Fatal(status)
	}
	code = o.allow(query(id, claude)).Get("code")
	o.now = o.now.Add(codeLength)
	if status, _ := o.redeem(id, code); status != 400 {
		t.Fatal("süresi dolan kod kabul edildi")
	}
}

func TestOAuthRevocation(t *testing.T) {
	o := oauth(t)
	id := o.register("none", claude)["client_id"].(string)
	connect := func() any {
		_, a := o.redeem(id, o.allow(query(id, claude)).Get("code"))
		return a["access_token"]
	}
	old := connect()
	token := connect()
	var apps []struct{ ID int64 }
	o.must("GET", "/api/connections", "", &apps)
	if len(apps) != 1 || o.works(old) || !o.works(token) {
		t.Fatalf("yeniden bağlanınca eskisinin yerine geçmeli: %+v", apps)
	}
	path := "/api/connections/" + jsonNumber(apps[0].ID)
	if code := signIn(t, o.h, "b@example.com").do("DELETE", path, "", nil); code != 404 {
		t.Fatal(code)
	}
	if code := o.do("DELETE", path, "", nil); code != 204 || o.works(token) {
		t.Fatal(code)
	}
	token = connect()
	if code := o.do("POST", "/api/password", `{"current":"`+password+`","next":"yeni parola"}`, nil); code != 204 || o.works(token) {
		t.Fatal("parola değişince bağlantı kaldı", code)
	}
	token = connect()
	if err := o.st.Cleanup(t.Context(), o.now.Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	o.must("GET", "/api/connections", "", &apps)
	if len(apps) != 1 {
		t.Fatal("temizlik canlı bağlantıyı sildi")
	}
	if err := o.st.Cleanup(t.Context(), o.now.Add(refreshLength)); err != nil {
		t.Fatal(err)
	}
	user, err := o.st.UserByEmail(t.Context(), "a@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if left, err := o.st.Connections(t.Context(), user.ID); err != nil || len(left) != 0 {
		t.Fatal("ölü bağlantı kaldı", left, err)
	}
}

func TestOAuthRequestChecks(t *testing.T) {
	o := oauth(t)
	local := "http://127.0.0.1/callback"
	id := o.register("none", claude, local, "cursor://geri")["client_id"].(string)
	// Tanınmayan uygulama veya adres: hiçbir yere dönülmez.
	for name, path := range map[string]string{
		"uygulama":        query("yok", claude),
		"adres":           query(id, "https://kotu.example/api/mcp/auth_callback"),
		"adres eki":       query(id, claude+"/x"),
		"sorgu eki":       query(id, claude+"?x=1"),
		"adres yok":       query(id, ""),
		"kapılı site":     query(id, "https://claude.ai:444/api/mcp/auth_callback"),
		"yerel başka yol": query(id, "http://127.0.0.1:99/baska"),
		"yerel başka ad":  query(id, "http://localhost:99/callback"),
		"özel tür":        query(id, "cursor://geri"),
	} {
		if code := o.do("POST", path, `{"allow":true}`, nil); code != 400 {
			t.Errorf("%s: %d", name, code)
		}
	}
	if back := o.allow(query(id, "http://127.0.0.1:51234/callback")); back.Get("code") == "" {
		t.Error("yerel programın kapısı serbest olmalı", back)
	}
	for problem, path := range map[string]string{
		"unsupported_response_type": query(id, claude, "response_type", "token"),
		"invalid_request":           query(id, claude, "code_challenge_method", "plain"),
		"invalid_target":            query(id, claude, "resource", "https://baska.example/mcp"),
	} {
		if back := o.allow(path); back.Get("error") != problem || back.Get("code") != "" || back.Get("iss") == "" {
			t.Errorf("%s: %v", problem, back)
		}
	}
	if back := o.allow(query(id, claude, "code_challenge", "")); back.Get("error") != "invalid_request" {
		t.Error("PKCE'siz istek kabul edildi")
	}
	var refused struct{ Redirect string }
	o.must("POST", query(id, claude), `{"allow":false}`, &refused)
	if !strings.HasPrefix(refused.Redirect, claude+"?error=access_denied&") {
		t.Error(refused)
	}

	// İzni yalnızca oturumu açık olan kullanıcı, bu sitenin kendi sayfasından verebilir.
	if code := (&client{t: t, h: o.h}).do("POST", query(id, claude), `{"allow":true}`, nil); code != 401 {
		t.Error(code)
	}
	r := httptest.NewRequest("POST", query(id, claude), strings.NewReader(`{"allow":true}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	r.AddCookie(o.cookie)
	w := httptest.NewRecorder()
	o.h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Error(w.Code)
	}
	w = httptest.NewRecorder()
	o.h.ServeHTTP(w, httptest.NewRequest("GET", "/oauth/authorize?client_id="+id, nil))
	if w.Code != 200 || w.Body.String() != "sayfa" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Error(w.Code, w.Header())
	}
}

func TestOAuthClientSecretAndGoogle(t *testing.T) {
	o := oauth(t)
	google := "https://oauth-redirect.googleusercontent.com/r/proje"
	made := o.register("client_secret_post", google)
	id, secret := made["client_id"].(string), made["client_secret"].(string)
	code := o.allow(query(id, google)).Get("code")
	fields := []string{"grant_type", "authorization_code", "client_id", id, "code", code, "code_verifier", verifier}
	if status, a := o.token(append(fields, "client_secret", "yanlış")...); status != 401 || a["error"] != "invalid_client" {
		t.Fatal(status, a)
	}
	status, first := o.token(append(fields, "client_secret", secret)...)
	if status != 200 {
		t.Fatal(status, first)
	}
	// Google aynı yenileme kodunu hep kullanır; ömrü her seferinde uzar.
	for range 3 {
		o.now = o.now.Add(refreshLength - time.Hour)
		r := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {first["refresh_token"].(string)}}
		req := httptest.NewRequest("POST", "/oauth/token", strings.NewReader(r.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.SetBasicAuth(id, secret)
		w := httptest.NewRecorder()
		o.h.ServeHTTP(w, req)
		var next answer
		if json.Unmarshal(w.Body.Bytes(), &next); w.Code != 200 || next["refresh_token"] != first["refresh_token"] || !o.works(next["access_token"]) {
			t.Fatal(w.Code, w.Body)
		}
	}
}

func TestOAuthRegistration(t *testing.T) {
	o := oauth(t)
	for _, uris := range []string{`[]`, `["http://claude.ai/x"]`, `["https://a@claude.ai/x"]`, `["https://claude.ai/x#y"]`, `["javascript:alert(1)"]`, `["/x"]`} {
		if code, a := o.post("/oauth/register", "application/json", `{"redirect_uris":`+uris+`}`); code != 400 || a["error"] != "invalid_redirect_uri" {
			t.Errorf("%s: %d %v", uris, code, a)
		}
	}
	for range 4 {
		o.register("none", claude)
	}
	if code, _ := o.post("/oauth/register", "application/json", `{"redirect_uris":["https://x.example/"]}`); code != http.StatusTooManyRequests {
		t.Error("kayıt sınırsız", code)
	}
}

// Grok ve Grok Bot'un bilinen dönüş adresleri. Bot, yanında kullanılamayan bir cursor:// adresi de kaydettirir.
func TestOAuthGrok(t *testing.T) {
	o := oauth(t)
	web := "https://grok.com/connectors-oauth-exchange-code/"
	bot := []string{"cursor://anysphere.cursor-mcp/oauth/callback", "https://www.cursor.com/agents/mcp/oauth/callback", "http://localhost:8787/callback"}
	for uri, id := range map[string]any{
		web:    o.register("none", web)["client_id"],
		bot[1]: o.register("none", bot...)["client_id"],
		bot[2]: o.register("none", bot...)["client_id"],
	} {
		code := o.allow(query(id.(string), uri)).Get("code")
		status, a := o.token("grant_type", "authorization_code", "client_id", id.(string), "code", code, "code_verifier", verifier, "redirect_uri", uri)
		if status != 200 || !o.works(a["access_token"]) {
			t.Errorf("%s: %d %v", uri, status, a)
		}
	}
}
