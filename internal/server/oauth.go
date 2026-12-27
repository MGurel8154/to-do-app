package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"takvim/internal/store"
)

// Claude, ChatGPT ve Gemini'nin web ve telefon uygulamaları MCP'ye OAuth 2.1 ile bağlanır:
// uygulama kendini kaydettirir (RFC 7591), kullanıcı sitede izin verir, uygulama tek kullanımlık kodu
// PKCE ile erişim koduna çevirir. Erişim kodu yalnızca /mcp'de geçerlidir, /api'de değil.
const (
	oauthScope    = "calendar"
	codeLength    = 5 * time.Minute
	accessLength  = time.Hour
	refreshLength = 180 * 24 * time.Hour
	resourcePath  = "/.well-known/oauth-protected-resource"
)

func isLoopback(host string) bool {
	return host == "localhost" || net.ParseIP(host).IsLoopback()
}

// origin sitenin dışarıdan görünen adresidir. HTTPS'i ters vekil sağlar; yalnızca bu bilgisayardaki deneme http'dir.
func origin(r *http.Request) string {
	host := (&url.URL{Host: r.Host}).Hostname()
	if isLoopback(host) {
		return "http://" + r.Host
	}
	return "https://" + r.Host
}

func (s *Server) resourceMetadata(w http.ResponseWriter, r *http.Request) error {
	return respond(w, map[string]any{
		"resource": origin(r) + "/mcp", "resource_name": "Takvim", "authorization_servers": []string{origin(r)},
		"scopes_supported": []string{oauthScope}, "bearer_methods_supported": []string{"header"},
	})
}

func (s *Server) authServerMetadata(w http.ResponseWriter, r *http.Request) error {
	base := origin(r)
	return respond(w, map[string]any{
		"issuer":                                         base,
		"authorization_endpoint":                         base + "/oauth/authorize",
		"token_endpoint":                                 base + "/oauth/token",
		"registration_endpoint":                          base + "/oauth/register",
		"response_types_supported":                       []string{"code"},
		"response_modes_supported":                       []string{"query"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"token_endpoint_auth_methods_supported":          []string{"none", "client_secret_post", "client_secret_basic"},
		"code_challenge_methods_supported":               []string{"S256"},
		"scopes_supported":                               []string{oauthScope},
		"authorization_response_iss_parameter_supported": true,
	})
}

// oauthError uygulamaya OAuth'un kendi biçiminde dönen hatadır.
type oauthError struct {
	status int
	code   string
}

func (e oauthError) Error() string { return e.code }

func oauthHandler(next handler) http.Handler {
	return handler(func(w http.ResponseWriter, r *http.Request) error {
		err := next(w, r)
		var known oauthError
		if err == nil || r.Context().Err() != nil {
			return nil
		} else if !errors.As(err, &known) {
			slog.Error("istek başarısız", "method", r.Method, "path", r.URL.Path, "err", err)
			known = oauthError{http.StatusInternalServerError, "server_error"}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(known.status)
		return json.NewEncoder(w).Encode(map[string]string{"error": known.code})
	})
}

// validRedirect: kod yalnızca şifreli bir siteye ya da kullanıcının kendi bilgisayarındaki programa gider.
func validRedirect(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2000 || u.Hostname() == "" || u.User != nil || strings.Contains(raw, "#") {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http" && isLoopback(u.Hostname())
}

// sameRedirect kayıtlı adresle tam eşleşme ister. Bilgisayardaki program her seferinde başka kapı açtığı için
// yalnızca onun kapı numarası serbesttir (RFC 8252, 7.3).
func sameRedirect(registered, given string) bool {
	if registered == given {
		return true
	}
	a, errA := url.Parse(registered)
	b, errB := url.Parse(given)
	if errA != nil || errB != nil || a.Scheme != "http" || !isLoopback(a.Hostname()) || !validRedirect(given) || a.Hostname() != b.Hostname() {
		return false
	}
	a.Host, b.Host = "", ""
	return a.String() == b.String()
}

func (s *Server) registerClient(w http.ResponseWriter, r *http.Request) error {
	if !s.limiter.allow("oauth "+clientIP(r), s.now()) {
		return oauthError{http.StatusTooManyRequests, "temporarily_unavailable"}
	}
	var body struct {
		Name         string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
		AuthMethod   *string  `json:"token_endpoint_auth_method"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil {
		return oauthError{http.StatusBadRequest, "invalid_client_metadata"}
	}
	if len(body.RedirectURIs) == 0 || len(body.RedirectURIs) > 20 || !slices.ContainsFunc(body.RedirectURIs, validRedirect) {
		return oauthError{http.StatusBadRequest, "invalid_redirect_uri"}
	}
	// Bazı uygulamalar yanında kendi özel adres türünü de yazar (ör. cursor://); o kullanılamaz.
	uris := slices.DeleteFunc(body.RedirectURIs, func(u string) bool { return !validRedirect(u) })
	method := "client_secret_basic" // RFC 7591: yazılmamışsa budur
	if body.AuthMethod != nil {
		method = *body.AuthMethod
	}
	if !slices.Contains([]string{"none", "client_secret_basic", "client_secret_post"}, method) {
		return oauthError{http.StatusBadRequest, "invalid_client_metadata"}
	}
	client := store.OAuthClient{ID: store.NewID(), Name: clientName(body.Name), RedirectURIs: uris}
	answer := map[string]any{
		"client_id": client.ID, "client_name": client.Name, "redirect_uris": uris, "client_id_issued_at": s.now().Unix(),
		"token_endpoint_auth_method": method, "grant_types": []string{"authorization_code", "refresh_token"},
		"response_types": []string{"code"}, "scope": oauthScope,
	}
	if method != "none" {
		secret := rand.Text()
		client.SecretHash = tokenHash(secret)
		answer["client_secret"], answer["client_secret_expires_at"] = secret, 0
	}
	if err := s.store.CreateOAuthClient(r.Context(), client, s.now()); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	return json.NewEncoder(w).Encode(answer)
}

// clientName izin ekranında görünecek adı temizler: görünmez ve yazı yönü değiştiren karakterler kalmaz.
func clientName(name string) string {
	name = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) || unicode.IsSpace(r) {
			return r
		}
		return -1
	}, name)), " ")
	if runes := []rune(name); len(runes) > 60 {
		name = string(runes[:60]) + "…"
	}
	return name
}

type authorization struct {
	client      store.OAuthClient
	redirectURI string
	challenge   string
	state       string
	problem     string // uygulamaya bildirilecek hata
}

// authorization izin isteğini denetler. Uygulama veya dönüş adresi tanınmıyorsa oraya hiç dönülmez,
// hata kullanıcıya gösterilir; diğer hatalar uygulamaya bildirilir.
func (s *Server) authorization(r *http.Request) (authorization, error) {
	q := r.URL.Query()
	client, err := s.store.OAuthClient(r.Context(), q.Get("client_id"))
	if errors.Is(err, store.ErrNotFound) {
		return authorization{}, apiError{http.StatusBadRequest, "unknown_app"}
	} else if err != nil {
		return authorization{}, err
	}
	a := authorization{client: client, redirectURI: q.Get("redirect_uri"), challenge: q.Get("code_challenge"), state: q.Get("state")}
	if !slices.ContainsFunc(client.RedirectURIs, func(u string) bool { return sameRedirect(u, a.redirectURI) }) {
		return authorization{}, apiError{http.StatusBadRequest, "unknown_app"}
	}
	digest, err := base64.RawURLEncoding.DecodeString(a.challenge)
	switch {
	case q.Get("response_type") != "code":
		a.problem = "unsupported_response_type"
	case q.Get("code_challenge_method") != "S256" || err != nil || len(digest) != sha256.Size:
		a.problem = "invalid_request"
	case !validResource(r, q["resource"]):
		a.problem = "invalid_target"
	}
	return a, nil
}

// validResource: uygulama kodu hangi sunucu için istediğini söylüyorsa o biz olmalıyız (RFC 8707).
func validResource(r *http.Request, resources []string) bool {
	base := origin(r)
	return !slices.ContainsFunc(resources, func(v string) bool {
		v = strings.TrimSuffix(v, "/")
		return v != "" && v != base && v != base+"/mcp"
	})
}

// answer uygulamanın dönüş adresini yanıtla birlikte verir. iss, yanıtın bizden geldiğini gösterir (RFC 9207).
func (a authorization) answer(r *http.Request, key, value string) string {
	u, _ := url.Parse(a.redirectURI)
	q := u.Query()
	q.Set(key, value)
	q.Set("iss", origin(r))
	if a.state != "" {
		q.Set("state", a.state)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func redirectHost(uri string) (host string, local bool) {
	u, err := url.Parse(uri)
	if err != nil {
		return "", false
	}
	return u.Hostname(), isLoopback(u.Hostname())
}

// authorizeInfo izin ekranında gösterilecekleri verir.
func (s *Server) authorizeInfo(w http.ResponseWriter, r *http.Request, _ store.User) error {
	a, err := s.authorization(r)
	if err != nil {
		return err
	}
	if a.problem != "" {
		return respond(w, map[string]string{"redirect": a.answer(r, "error", a.problem)})
	}
	host, local := redirectHost(a.redirectURI)
	return respond(w, map[string]any{"name": a.client.Name, "host": host, "local": local})
}

// authorize kullanıcının izin ekranındaki kararını uygular. Yalnızca tarayıcı oturumuyla çağrılabilir.
func (s *Server) authorize(w http.ResponseWriter, r *http.Request, u store.User) error {
	var body struct{ Allow bool }
	if err := decode(r, &body); err != nil {
		return err
	}
	a, err := s.authorization(r)
	if err != nil {
		return err
	}
	if a.problem == "" && !body.Allow {
		a.problem = "access_denied"
	}
	if a.problem != "" {
		return respond(w, map[string]string{"redirect": a.answer(r, "error", a.problem)})
	}
	code := rand.Text()
	if err := s.store.Grant(r.Context(), u.ID, a.client.ID, a.redirectURI, a.challenge, tokenHash(code), s.now(), s.now().Add(codeLength)); err != nil {
		return err
	}
	return respond(w, map[string]string{"redirect": a.answer(r, "code", code)})
}

func (s *Server) token(w http.ResponseWriter, r *http.Request) error {
	invalid := func(code string) error { return oauthError{http.StatusBadRequest, code} }
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		return invalid("invalid_request")
	}
	form := r.PostForm // adres satırındaki değerler geçmez
	client, err := s.tokenClient(r, form)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			if r.Header.Get("Authorization") != "" {
				w.Header().Set("WWW-Authenticate", "Basic")
			}
			return oauthError{http.StatusUnauthorized, "invalid_client"}
		}
		return err
	}
	if !validResource(r, form["resource"]) {
		return invalid("invalid_target")
	}
	access, refresh := rand.Text(), rand.Text()
	tokens := store.Tokens{Access: tokenHash(access), Refresh: tokenHash(refresh),
		AccessExpires: s.now().Add(accessLength), RefreshExpires: s.now().Add(refreshLength)}
	switch form.Get("grant_type") {
	case "authorization_code":
		digest := sha256.Sum256([]byte(form.Get("code_verifier")))
		err = s.store.RedeemCode(r.Context(), tokenHash(form.Get("code")), client.ID, form.Get("redirect_uri"),
			base64.RawURLEncoding.EncodeToString(digest[:]), tokens, s.now())
	case "refresh_token":
		old := form.Get("refresh_token")
		rotate := rotates(client)
		if !rotate {
			refresh = old
		}
		err = s.store.RefreshTokens(r.Context(), tokenHash(old), client.ID, rotate, tokens, s.now())
	default:
		return invalid("unsupported_grant_type")
	}
	if errors.Is(err, store.ErrNotFound) {
		return invalid("invalid_grant")
	} else if err != nil {
		return err
	}
	return respond(w, map[string]any{
		"access_token": access, "token_type": "Bearer", "expires_in": int(accessLength.Seconds()),
		"refresh_token": refresh, "scope": oauthScope,
	})
}

// tokenClient uygulamayı ve varsa sırrını denetler; tanınmıyorsa ErrNotFound döner.
func (s *Server) tokenClient(r *http.Request, form url.Values) (store.OAuthClient, error) {
	id, secret := form.Get("client_id"), form.Get("client_secret")
	if user, password, ok := r.BasicAuth(); ok {
		id, secret = user, password
	}
	client, err := s.store.OAuthClient(r.Context(), id)
	if err != nil {
		return client, err
	}
	if len(client.SecretHash) > 0 && subtle.ConstantTimeCompare(tokenHash(secret), client.SecretHash) != 1 {
		return client, store.ErrNotFound
	}
	return client, nil
}

// rotates: yenileme kodu her kullanımda değişir (OAuth 2.1). Google tersini, hep aynı kodu ister:
// https://developers.google.com/connected-apps/mcp/oauth
func rotates(c store.OAuthClient) bool {
	return !slices.ContainsFunc(c.RedirectURIs, func(uri string) bool {
		host, _ := redirectHost(uri)
		return strings.HasPrefix(host, "oauth-redirect") && strings.HasSuffix(host, ".googleusercontent.com")
	})
}

// mcpUser erişim anahtarının veya OAuth erişim kodunun sahibini verir.
func (s *Server) mcpUser(ctx context.Context, token string) (store.User, error) {
	user, err := s.store.UserByKey(ctx, tokenHash(token), s.now())
	if errors.Is(err, store.ErrNotFound) {
		return s.store.UserByToken(ctx, tokenHash(token), s.now())
	}
	return user, err
}

func (s *Server) listConnections(w http.ResponseWriter, r *http.Request, u store.User) error {
	list, err := s.store.Connections(r.Context(), u.ID)
	if err != nil {
		return err
	}
	type row struct {
		ID     int64  `json:"id"`
		Name   string `json:"name"`
		Host   string `json:"host"`
		UsedAt string `json:"usedAt"`
	}
	rows := []row{}
	for _, c := range list {
		v := row{ID: c.ID, Name: c.Name}
		v.Host, _ = redirectHost(c.RedirectURI)
		if c.UsedAt > 0 {
			v.UsedAt = local(c.UsedAt)
		}
		rows = append(rows, v)
	}
	return respond(w, rows)
}

func (s *Server) deleteConnection(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return store.ErrNotFound
	}
	if err := s.store.DeleteConnection(r.Context(), u.ID, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
