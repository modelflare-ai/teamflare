// Package hosted is Teamflare as Modelflare runs it: the enterprise console
// of every Modelflare enterprise, from one deployment. Each enterprise gets
// the same console a self-hosted instance runs, with its own folder under the
// data directory for its integrations and job state, and its own background
// jobs. It reaches the Admin API with the hosted key, which Modelflare gives
// only this service, naming the enterprise in each call; nobody connects.
//
// The console is served under three paths:
//
//   - /guest is the demo workspace, read-only, for anyone.
//   - /console is the console on teamflare.dev. People sign in with
//     Modelflare and land in their own enterprise. A company's own address,
//     /console/t/<handle>, also offers its company sign-in, and serves its
//     sign-in callbacks, SAML and SCIM.
//   - /org-frame is the console inside modelflare.dev, shown in a frame by
//     Modelflare's page at /org under Modelflare's own header. The
//     Modelflare gateway forwards it here with the signed-in user, signed
//     with the hosted key, so nobody signs in again.
package hosted

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelflare-ai/teamflare/internal/channel"
	"github.com/modelflare-ai/teamflare/internal/connector"
	"github.com/modelflare-ai/teamflare/internal/httpapi"
	"github.com/modelflare-ai/teamflare/internal/modelflare"
	"github.com/modelflare-ai/teamflare/internal/plugin"
	"github.com/modelflare-ai/teamflare/internal/secret"
	"github.com/modelflare-ai/teamflare/internal/source"
	"github.com/modelflare-ai/teamflare/internal/source/mfsource"
	"github.com/modelflare-ai/teamflare/internal/store"
)

const (
	guestMount   = "/guest"
	consoleMount = "/console"
	// embedMount is the console's page on modelflare.dev: Modelflare's own
	// page, with its header, showing the console from frameMount in a frame.
	embedMount = "/org"
	frameMount = "/org-frame"

	tenantCookie = "tf_tenant"
	// pendingCookie was set for someone without an enterprise to open one
	// from the console; it is only cleared now, for browsers that hold it.
	pendingCookie = "tf_open"
	loginCookie   = "tf_login"
	loginTTL      = 10 * time.Minute
	callbackPath  = "/api/v1/auth/callback"

	userHeader      = "X-Modelflare-User"
	signatureHeader = "X-Modelflare-Signature"
	// enterpriseHeader is the workspace the person chose on modelflare.dev.
	// The gateway sets it on every forwarded request; Modelflare checks the
	// person belongs to it.
	enterpriseHeader = "X-Modelflare-Enterprise"
	// embedSkew is how old a forwarded request's signature may be.
	embedSkew = 5 * time.Minute
	// membershipTTL is how long who-belongs-where answers are reused, so a
	// removed or demoted member loses access within minutes.
	membershipTTL = 2 * time.Minute
)

var handlePattern = regexp.MustCompile(`^[a-z2-7]{12}$`)

// Config is the hosted deployment.
type Config struct {
	// Template carries what every console shares: the demo, plugins, web
	// app and version.
	Template      httpapi.Options
	DataDir       string
	Keys          *secret.Keys
	PublicURL     string // https://teamflare.dev
	ModelflareURL string // https://modelflare.dev
	// HostedKey is the hosted key (mfhost_...), also used to check the
	// signature on requests the Modelflare gateway forwards.
	HostedKey string
	// ClientID and ClientSecret are the "Sign in with Modelflare" client
	// registered for PublicURL/console.
	ClientID     string
	ClientSecret string
}

// Handler routes each request to its enterprise's console.
type Handler struct {
	cfg   Config
	api   *modelflare.Client
	guest *httpapi.Server

	mu      sync.Mutex
	tenants map[int]*tenant
	handles map[string]int

	members   sync.Map // person key -> membershipEntry
	discovery *modelflare.Discovery
}

type tenant struct {
	srv  *httpapi.Server
	meta tenantMeta
	file *store.Sealed[tenantMeta]
}

// tenantMeta is what the hosted service remembers about an enterprise.
type tenantMeta struct {
	Handle    string `json:"handle"`
	Name      string `json:"name"`
	KeyPrefix string `json:"key_prefix"`
}

type membershipEntry struct {
	m   *modelflare.Membership
	err error
	at  time.Time
}

// New loads every enterprise under DataDir/enterprises and starts their jobs.
func New(cfg Config) (*Handler, error) {
	cfg.PublicURL = strings.TrimRight(cfg.PublicURL, "/")
	cfg.ModelflareURL = strings.TrimRight(cfg.ModelflareURL, "/")
	switch {
	case !strings.HasPrefix(cfg.PublicURL, "https://"):
		return nil, errors.New("hosted mode needs TEAMFLARE_PUBLIC_URL set to its https address")
	case !strings.HasPrefix(cfg.HostedKey, "mfhost_"):
		return nil, errors.New("hosted mode needs TEAMFLARE_HOSTED_KEY, the mfhost_ key Modelflare issued")
	case cfg.ClientID == "" || cfg.ClientSecret == "":
		return nil, errors.New("hosted mode needs TEAMFLARE_OIDC_CLIENT_ID and TEAMFLARE_OIDC_CLIENT_SECRET")
	}
	// One company's webhook, metadata or directory address must not reach
	// the deployment's own network.
	connector.BlockPrivateNetworks = true
	h := &Handler{
		cfg:     cfg,
		api:     modelflare.NewHosted(cfg.ModelflareURL, cfg.HostedKey, 0),
		tenants: map[int]*tenant{},
		handles: map[string]int{},
	}
	guest := cfg.Template
	guest.DemoOnly = true
	guest.Mount = guestMount
	guest.StartURL = cfg.PublicURL + consoleMount + "/"
	srv, err := httpapi.New(guest)
	if err != nil {
		return nil, err
	}
	h.guest = srv
	dir := filepath.Join(cfg.DataDir, "enterprises")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		id, err := strconv.Atoi(e.Name())
		if err != nil || id <= 0 || !e.IsDir() {
			continue
		}
		if _, err := h.load(id, nil); err != nil {
			return nil, err
		}
	}
	slog.Info("hosted mode", "enterprises", len(h.tenants))
	return h, nil
}

// load returns the enterprise's console, creating its folder the first time.
// m, when known, refreshes the enterprise's name.
func (h *Handler) load(id int, m *modelflare.Membership) (*tenant, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if t := h.tenants[id]; t != nil {
		if m != nil && (m.Enterprise.Name != t.meta.Name || m.Enterprise.KeyPrefix != t.meta.KeyPrefix) {
			t.meta.Name, t.meta.KeyPrefix = m.Enterprise.Name, m.Enterprise.KeyPrefix
			if err := saveMeta(t.file, t.meta); err != nil {
				return nil, err
			}
			t.srv.SetConnection(h.connection(id, t.meta))
		}
		return t, nil
	}
	dir := filepath.Join(h.cfg.DataDir, "enterprises", strconv.Itoa(id))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	file := store.NewSealed[tenantMeta](dir, "enterprise.enc", h.cfg.Keys)
	saved, err := file.Load()
	if err != nil {
		return nil, err
	}
	meta := saved
	if !handlePattern.MatchString(meta.Handle) {
		meta.Handle = newHandle()
	}
	if m != nil {
		meta.Name, meta.KeyPrefix = m.Enterprise.Name, m.Enterprise.KeyPrefix
	}
	if saved != meta {
		if err := saveMeta(file, meta); err != nil {
			return nil, err
		}
	}
	opts := h.cfg.Template
	opts.Keys = h.cfg.Keys
	opts.PublicURL = h.cfg.PublicURL
	opts.ModelflareURL = h.cfg.ModelflareURL
	opts.Mount = consoleMount
	opts.Connection = h.connection(id, meta)
	opts.Settings = store.NewSealed[connector.Settings](dir, "settings.enc", h.cfg.Keys)
	opts.State = store.NewSealed[httpapi.State](dir, "state.enc", h.cfg.Keys)
	opts.Channels = channel.NewManager(dir, h.cfg.Keys)
	srv, err := httpapi.New(opts)
	if err != nil {
		return nil, err
	}
	t := &tenant{srv: srv, meta: meta, file: file}
	h.tenants[id] = t
	h.handles[meta.Handle] = id
	return t, nil
}

func saveMeta(file *store.Sealed[tenantMeta], meta tenantMeta) error {
	_, err := file.Update(func(v *tenantMeta) error {
		*v = meta
		return nil
	})
	return err
}

// connection is an enterprise's fixed connection. Its company address is
// where company sign-in, SAML and SCIM live.
func (h *Handler) connection(id int, meta tenantMeta) *store.Connection {
	return &store.Connection{
		ModelflareURL:  h.cfg.ModelflareURL,
		InstanceURL:    h.cfg.PublicURL + consoleMount + "/t/" + meta.Handle,
		EnterpriseID:   id,
		EnterpriseName: meta.Name,
		KeyPrefix:      meta.KeyPrefix,
		AdminKey:       h.cfg.HostedKey,
		Issuer:         h.cfg.ModelflareURL,
		ClientID:       "hosted:" + strconv.Itoa(id),
		Hosted:         true,
	}
}

func newHandle() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b))[:12]
}

func (h *Handler) byHandle(handle string) *tenant {
	if !handlePattern.MatchString(handle) {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.tenants[h.handles[handle]]
}

func (h *Handler) byID(id int) *tenant {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.tenants[id]
}

// membership asks Modelflare where the person belongs, reusing answers for
// a couple of minutes. Unreachable-Modelflare errors are not reused.
func (h *Handler) membership(ctx context.Context, p modelflare.Person) (*modelflare.Membership, error) {
	key := personKey(p)
	if v, ok := h.members.Load(key); ok {
		e := v.(membershipEntry)
		if time.Since(e.at) < membershipTTL {
			return e.m, e.err
		}
	}
	m, err := h.api.HostedMembership(ctx, p)
	var apiErr *modelflare.APIError
	if err == nil || errors.As(err, &apiErr) && apiErr.Status < 500 {
		h.members.Store(key, membershipEntry{m: m, err: err, at: time.Now()})
	}
	return m, err
}

func personKey(p modelflare.Person) string {
	key := "s:" + p.Subject
	if p.UserID > 0 {
		key = "u:" + strconv.Itoa(p.UserID)
	}
	if p.EnterpriseID > 0 {
		key += ":e:" + strconv.Itoa(p.EnterpriseID)
	}
	return key
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	switch {
	case p == "/healthz":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok"))
	case p == frameMount:
		// The frame's home is /org-frame itself: the gateway's router
		// answers /org-frame/ with a redirect to /org-frame before
		// forwarding it, so sending it on to /org-frame/ would loop. The
		// page carries <base href="/org-frame/">, so its assets and links
		// resolve.
		h.serveEmbedded(w, r, "/")
	case p == guestMount || p == consoleMount:
		http.Redirect(w, r, p+"/", http.StatusFound)
	case strings.HasPrefix(p, guestMount+"/"):
		forward(h.guest, w, r, strings.TrimPrefix(p, guestMount), httpapi.Frame{Mount: guestMount})
	case strings.HasPrefix(p, consoleMount+"/"):
		h.serveConsole(w, r, strings.TrimPrefix(p, consoleMount))
	case strings.HasPrefix(p, frameMount+"/"):
		h.serveEmbedded(w, r, strings.TrimPrefix(p, frameMount))
	default:
		http.NotFound(w, r)
	}
}

// forward hands the request to a console with the path below its mount.
func forward(srv *httpapi.Server, w http.ResponseWriter, r *http.Request, rest string, f httpapi.Frame) {
	r2 := r.Clone(r.Context())
	r2.URL.Path = rest
	r2.URL.RawPath = ""
	srv.ServeHTTP(w, httpapi.WithFrame(r2, f))
}

// serveConsole serves teamflare.dev/console.
func (h *Handler) serveConsole(w http.ResponseWriter, r *http.Request, rest string) {
	f := httpapi.Frame{Mount: consoleMount, AlternateURL: h.cfg.ModelflareURL + embedMount}
	if after, ok := strings.CutPrefix(rest, "/t/"); ok {
		handle, sub, _ := strings.Cut(after, "/")
		t := h.byHandle(handle)
		if t == nil {
			http.NotFound(w, r)
			return
		}
		// Identity providers call SCIM; everything else is a person, whose
		// browser now remembers the company.
		if !strings.HasPrefix(sub, "scim/") {
			h.setCookie(w, tenantCookie, handle, 400*24*time.Hour)
		}
		if sub == "" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			http.Redirect(w, r, consoleMount+"/", http.StatusFound)
			return
		}
		forward(t.srv, w, r, "/"+sub, f)
		return
	}
	switch rest {
	case "/api/v1/auth/login":
		h.login(w, r)
		return
	case callbackPath:
		h.callback(w, r)
		return
	}
	if t := h.consoleTenant(r); t != nil {
		forward(t.srv, w, r, rest, f)
		return
	}
	// Nobody signed in, and no company named.
	h.lobby(w, r, rest, f, httpapi.Session{Mode: "signin", ReadOnly: true})
}

// consoleTenant is the company the browser named with its company address,
// or else the one it is signed in to.
func (h *Handler) consoleTenant(r *http.Request) *tenant {
	if c, err := r.Cookie(tenantCookie); err == nil {
		if t := h.byHandle(c.Value); t != nil {
			return t
		}
	}
	if id, ok := strings.CutPrefix(httpapi.SessionClientID(h.cfg.Keys, r), "hosted:"); ok {
		if n, err := strconv.Atoi(id); err == nil {
			return h.byID(n)
		}
	}
	return nil
}

// serveEmbedded serves the console in the frame on modelflare.dev/org,
// forwarded by the Modelflare gateway with the signed-in user.
func (h *Handler) serveEmbedded(w http.ResponseWriter, r *http.Request, rest string) {
	// Opened on its own, a page of the frame goes to the same page on /org,
	// under Modelflare's header.
	if r.Header.Get("Sec-Fetch-Dest") == "document" && !strings.HasPrefix(rest, "/api/") {
		target := embedMount + strings.TrimSuffix(rest, "/")
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusFound)
		return
	}
	userID, ok := h.verifyEmbed(r)
	if !ok {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("Open the enterprise console from modelflare.dev.\n"))
		return
	}
	// No "back to Modelflare": Modelflare's header is right above.
	f := httpapi.Frame{
		Mount:        frameMount,
		Framed:       true,
		AlternateURL: h.cfg.PublicURL + consoleMount + "/",
	}
	person := modelflare.Person{UserID: userID}
	if id, err := strconv.Atoi(r.Header.Get(enterpriseHeader)); err == nil && id > 0 {
		person.EnterpriseID = id
	}
	m, err := h.membership(r.Context(), person)
	if modelflare.IsCode(err, "member_not_found") {
		h.noEnterprise(w, r, rest)
		return
	}
	notice := ""
	switch {
	case err != nil:
		slog.Error("membership lookup failed", "err", err)
		notice = "upstream_error"
	case m.Member.Status != "active":
		notice = "not_a_member"
	}
	if notice != "" {
		h.lobby(w, r, rest, f, httpapi.Session{Mode: "signin", ReadOnly: true, Embedded: true, Notice: notice})
		return
	}
	t, err := h.load(m.Enterprise.ID, m)
	if err != nil {
		slog.Error("loading an enterprise console failed", "enterprise", m.Enterprise.ID, "err", err)
		http.Error(w, "the console could not start", http.StatusInternalServerError)
		return
	}
	f.Identity = &httpapi.Identity{MemberID: strconv.Itoa(m.Member.ID), Name: m.Member.Name, Role: m.Member.Role}
	forward(t.srv, w, r, rest, f)
}

// verifyEmbed checks the gateway's signature over the user it forwards.
func (h *Handler) verifyEmbed(r *http.Request) (int, bool) {
	id := r.Header.Get(userHeader)
	userID, err := strconv.Atoi(id)
	if err != nil || userID <= 0 {
		return 0, false
	}
	var ts, sig string
	for _, part := range strings.Split(r.Header.Get(signatureHeader), ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch k {
		case "t":
			ts = v
		case "v1":
			sig = v
		}
	}
	at, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return 0, false
	}
	if d := time.Since(time.Unix(at, 0)); d > embedSkew || d < -embedSkew {
		return 0, false
	}
	got, err := hex.DecodeString(sig)
	if err != nil {
		return 0, false
	}
	mac := hmac.New(sha256.New, []byte(h.cfg.HostedKey))
	mac.Write([]byte("teamflare-embed:" + ts + ":" + id))
	return userID, hmac.Equal(got, mac.Sum(nil))
}

// lobby answers for someone not in any enterprise's console yet: the
// session the web app renders, and the web app itself.
func (h *Handler) lobby(w http.ResponseWriter, r *http.Request, rest string, f httpapi.Frame, sess httpapi.Session) {
	switch {
	case rest == "/api/v1/session":
		sess.Workspace = source.Workspace{Name: "Teamflare"}
		sess.Hosted = true
		sess.Version = h.cfg.Template.Version
		sess.AlternateURL, sess.HomeURL = f.AlternateURL, f.HomeURL
		sess.ModelflareURL = h.cfg.ModelflareURL
		sess.DemoURL = h.cfg.PublicURL + guestMount + "/"
		writeJSON(w, http.StatusOK, sess)
	case rest == "/api/v1/auth/providers":
		writeJSON(w, http.StatusOK, map[string]any{"providers": []map[string]string{{"type": "modelflare"}}})
	case rest == "/api/v1/auth/logout":
		h.clearCookie(w, pendingCookie)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case strings.HasPrefix(rest, "/api/"):
		writeError(w, plugin.Errorf(http.StatusUnauthorized, "signin_required", "sign in with Modelflare to continue"))
	default:
		forward(h.guest, w, r, rest, f)
	}
}

// applyURL is where someone without an enterprise creates one on
// Modelflare, at once and without review, never from the console.
func (h *Handler) applyURL() string { return h.cfg.ModelflareURL + "/enterprise-partnership" }

// noEnterprise answers someone signed in to Modelflare who belongs to no
// enterprise: pages send the whole window to Modelflare to create one (a
// redirect would only move the frame), API calls are refused.
func (h *Handler) noEnterprise(w http.ResponseWriter, r *http.Request, rest string) {
	if strings.HasPrefix(rest, "/api/") {
		writeError(w, plugin.Errorf(http.StatusForbidden, "no_enterprise",
			"you are not in an enterprise yet; create one at %s", h.applyURL()))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, `<!doctype html><meta charset="utf-8"><script>window.top.location.replace(`+
		strconv.Quote(h.applyURL())+`)</script>`)
}

type loginClaims struct {
	State    string `json:"state"`
	Verifier string `json:"verifier"`
	Expires  int64  `json:"exp"`
}

func (h *Handler) redirectURI() string { return h.cfg.PublicURL + consoleMount + callbackPath }

func (h *Handler) discover(ctx context.Context) (*modelflare.Discovery, error) {
	h.mu.Lock()
	d := h.discovery
	h.mu.Unlock()
	if d != nil {
		return d, nil
	}
	d, err := modelflare.Discover(ctx, h.cfg.ModelflareURL)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	h.discovery = d
	h.mu.Unlock()
	return d, nil
}

func signinError(w http.ResponseWriter, r *http.Request, code string) {
	http.Redirect(w, r, consoleMount+"/?signin_error="+url.QueryEscape(code), http.StatusFound)
}

// login starts "Sign in with Modelflare" on teamflare.dev.
func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	d, err := h.discover(r.Context())
	if err != nil {
		slog.Error("modelflare discovery failed", "err", err)
		signinError(w, r, "upstream_error")
		return
	}
	claims := loginClaims{State: randomToken(24), Verifier: randomToken(48), Expires: time.Now().Add(loginTTL).Unix()}
	h.setCookie(w, loginCookie, h.sign(claims), loginTTL)
	challenge := sha256.Sum256([]byte(claims.Verifier))
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {h.cfg.ClientID},
		"redirect_uri":          {h.redirectURI()},
		"scope":                 {"openid profile"},
		"state":                 {claims.State},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, d.AuthorizationEndpoint+"?"+q.Encode(), http.StatusFound)
}

// callback finishes signing in: members land in their enterprise's console,
// people without one may open one.
func (h *Handler) callback(w http.ResponseWriter, r *http.Request) {
	var claims loginClaims
	ok := h.readCookie(r, loginCookie, &claims)
	h.clearCookie(w, loginCookie)
	q := r.URL.Query()
	if q.Get("error") != "" {
		signinError(w, r, "access_denied")
		return
	}
	if !ok || time.Now().Unix() >= claims.Expires || claims.State == "" || q.Get("state") != claims.State || q.Get("code") == "" {
		signinError(w, r, "expired")
		return
	}
	ctx := r.Context()
	d, err := h.discover(ctx)
	if err != nil {
		slog.Error("modelflare discovery failed", "err", err)
		signinError(w, r, "upstream_error")
		return
	}
	token, err := modelflare.ExchangeCode(ctx, d, h.cfg.ClientID, h.cfg.ClientSecret, q.Get("code"), h.redirectURI(), claims.Verifier)
	if err != nil {
		slog.Warn("sign-in code exchange failed", "err", err)
		signinError(w, r, "expired")
		return
	}
	user, err := modelflare.FetchUserInfo(ctx, d, token)
	if err != nil {
		slog.Warn("sign-in userinfo failed", "err", err)
		signinError(w, r, "upstream_error")
		return
	}
	person := modelflare.Person{Subject: user.Subject}
	h.members.Delete(personKey(person))
	m, err := h.membership(ctx, person)
	switch {
	case modelflare.IsCode(err, "member_not_found"):
		h.clearCookie(w, pendingCookie)
		http.Redirect(w, r, h.applyURL(), http.StatusFound)
		return
	case err != nil:
		slog.Error("sign-in membership lookup failed", "err", err)
		signinError(w, r, "upstream_error")
		return
	case m.Member.Status != "active":
		signinError(w, r, "not_a_member")
		return
	}
	t, err := h.load(m.Enterprise.ID, m)
	if err != nil {
		slog.Error("loading an enterprise console failed", "enterprise", m.Enterprise.ID, "err", err)
		signinError(w, r, "upstream_error")
		return
	}
	h.clearCookie(w, pendingCookie)
	h.setCookie(w, tenantCookie, t.meta.Handle, 400*24*time.Hour)
	if t.srv.RefusesModelflare(m.Member.Role) {
		// The company's own sign-in page offers its company sign-ins.
		signinError(w, r, "company_only")
		return
	}
	f := httpapi.Frame{Mount: consoleMount}
	t.srv.StartSession(w, httpapi.WithFrame(r, f), mfsource.MemberOf(m.Member), user.Subject, "modelflare")
	http.Redirect(w, r, consoleMount+"/", http.StatusFound)
}

func randomToken(n int) string {
	buf := make([]byte, n)
	_, _ = rand.Read(buf)
	return base64.RawURLEncoding.EncodeToString(buf)
}

func (h *Handler) sign(v any) string {
	payload, _ := json.Marshal(v)
	return h.cfg.Keys.Sign(payload)
}

func (h *Handler) readCookie(r *http.Request, name string, v any) bool {
	c, err := r.Cookie(name)
	if err != nil {
		return false
	}
	payload, ok := h.cfg.Keys.Verify(c.Value)
	return ok && json.Unmarshal(payload, v) == nil
}

func (h *Handler) setCookie(w http.ResponseWriter, name, value string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: consoleMount, MaxAge: int(ttl.Seconds()),
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) clearCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: "", Path: consoleMount, MaxAge: -1,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

// sameOrigin refuses changes a browser sends from another site.
func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	host := r.Host
	if fh := r.Header.Get("X-Forwarded-Host"); fh != "" {
		host = strings.TrimSpace(strings.Split(fh, ",")[0])
	}
	return strings.EqualFold(u.Host, host)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err *plugin.Error) {
	writeJSON(w, err.Status, map[string]any{"error": err})
}
