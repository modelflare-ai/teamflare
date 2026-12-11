// Package httpapi serves the console: /api/v1 for the web app and the
// embedded web app itself.
//
// An instance runs in one of three states. Before it is connected to a
// Modelflare enterprise every visitor is a guest in the read-only demo
// workspace. Once connected, visitors sign in with Modelflare or the
// company's own sign-in: owners and admins get the whole console, other
// members their own keys and usage. An instance started with DemoOnly never
// connects.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/modelflare-ai/teamflare/internal/channel"
	"github.com/modelflare-ai/teamflare/internal/connector"
	"github.com/modelflare-ai/teamflare/internal/modelflare"
	"github.com/modelflare-ai/teamflare/internal/plugin"
	"github.com/modelflare-ai/teamflare/internal/secret"
	"github.com/modelflare-ai/teamflare/internal/source"
	"github.com/modelflare-ai/teamflare/internal/source/mfsource"
	"github.com/modelflare-ai/teamflare/internal/store"
)

// Options configures a Server.
type Options struct {
	// Demo serves the guest workspace.
	Demo source.Source
	// Plugins are mounted in order. Built-in plugins go to /api/v1/,
	// the rest to /api/v1/plugins/<id>/.
	Plugins []plugin.Plugin
	// Web holds the built web app. Nil or empty serves a placeholder page.
	Web fs.FS
	// Version is reported by /api/v1/session.
	Version string

	// Store keeps the Modelflare connection and Keys sign sessions. Settings
	// keeps the company integrations and State what the console's jobs
	// remember. All are required unless DemoOnly.
	Store    *store.Store
	Keys     *secret.Keys
	Settings *store.Sealed[connector.Settings]
	State    *store.Sealed[State]
	// Channels keeps the company's self-built channels (New API, sub2api).
	// Nil in a demo-only console.
	Channels *channel.Manager
	// ModelflareURL is the Modelflare to connect to.
	ModelflareURL string
	// PublicURL is this console's public base URL. When empty it is taken
	// from the request that starts connecting.
	PublicURL string
	// InstanceName is shown to the administrator who approves connecting.
	InstanceName string
	// DemoOnly serves the demo workspace and never connects, for public
	// demo deployments.
	DemoOnly bool
	// StartURL, for a demo-only console, is where visitors start using
	// Teamflare for real.
	StartURL string

	// Connection, set by Modelflare's hosted service, is the console's fixed
	// connection. Such a console never connects or disconnects, and its
	// "Sign in with Modelflare" is run by the hosted service.
	Connection *store.Connection
	// Mount is the path the console is served under when the request does
	// not say (see Frame); "" at the root.
	Mount string
}

// Server is the console's HTTP handler.
type Server struct {
	opts      Options
	mux       *http.ServeMux
	manifests []plugin.Manifest
	web       http.Handler

	mu        sync.RWMutex
	conn      *store.Connection
	live      *mfsource.Source
	pending   *pendingConnect
	discovery *modelflare.Discovery

	checks  memberChecks
	running runningJobs
	scim    scimServers
	stop    chan struct{}
	once    sync.Once
}

// Close stops the console's background jobs.
func (s *Server) Close() {
	s.once.Do(func() { close(s.stop) })
}

// New builds the handler and loads the saved connection.
func New(opts Options) (*Server, error) {
	if opts.ModelflareURL == "" {
		opts.ModelflareURL = modelflare.DefaultURL
	}
	if opts.InstanceName == "" {
		opts.InstanceName = "Teamflare"
	}
	if !opts.DemoOnly && (opts.Store == nil && opts.Connection == nil || opts.Keys == nil || opts.Settings == nil || opts.State == nil) {
		return nil, errors.New("stores and keys are required unless the instance is demo-only")
	}
	s := &Server{opts: opts, mux: http.NewServeMux()}
	if opts.Connection != nil {
		s.setConnection(opts.Connection)
	} else if !opts.DemoOnly {
		conn, err := opts.Store.Load()
		if err != nil {
			return nil, err
		}
		if conn != nil {
			s.setConnection(conn)
		}
	}

	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok"))
	})
	s.mux.HandleFunc("GET /api/v1/session", s.public(s.session))
	s.mux.HandleFunc("POST /api/v1/connect/start", s.public(s.connectStart))
	s.mux.HandleFunc("POST /api/v1/connect/poll", s.public(s.connectPoll))
	s.mux.HandleFunc("GET /api/v1/auth/login", s.login)
	s.mux.HandleFunc("GET /api/v1/auth/callback", s.callback)
	s.mux.HandleFunc("POST /api/v1/auth/logout", s.logout)
	s.registerSSO()
	s.registerIntegrations()
	s.registerSettings()
	s.registerChannels()
	s.mux.Handle("/scim/v2/", http.HandlerFunc(s.serveSCIM))
	s.mux.HandleFunc("GET /api/v1/plugins", s.handle(s.listPlugins))
	for _, p := range opts.Plugins {
		m := p.Manifest()
		r := &router{server: s, prefix: "/api/v1/plugins/" + m.ID, plugin: m.ID}
		if m.Builtin {
			r.prefix, r.plugin = "/api/v1", ""
		}
		p.Register(r)
		s.manifests = append(s.manifests, m)
	}
	s.mux.HandleFunc("/api/", s.public(func(*plugin.Call) (any, error) {
		return nil, plugin.Errorf(http.StatusNotFound, "not_found", "no such endpoint")
	}))
	s.web = s.spaHandler(opts.Web)
	s.mux.Handle("/", s.web)
	s.stop = make(chan struct{})
	if !opts.DemoOnly {
		go s.runJobs()
	}
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	if s.frame(r).Framed {
		// Modelflare shows the console under its own header at /org.
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Content-Security-Policy", "frame-ancestors 'self'")
	} else {
		h.Set("X-Frame-Options", "DENY")
	}
	// The identity provider posts SAML answers from its own site.
	if strings.HasPrefix(r.URL.Path, "/api/") && !safeMethod(r.Method) && r.URL.Path != samlACSPath && !s.sameOrigin(r) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": plugin.Errorf(http.StatusForbidden, "cross_origin", "cross-origin request refused")})
		return
	}
	s.mux.ServeHTTP(w, r)
}

func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

// sameOrigin refuses state-changing requests a browser sends from another
// site. Requests without an Origin header do not come from a cross-site page.
func (s *Server) sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if s.opts.PublicURL != "" {
		if p, err := url.Parse(s.opts.PublicURL); err == nil && strings.EqualFold(p.Host, u.Host) {
			return true
		}
	}
	return strings.EqualFold(u.Host, requestHost(r))
}

func (s *Server) setConnection(conn *store.Connection) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.conn = conn
	s.live = nil
	s.discovery = nil
	if conn != nil {
		s.live = mfsource.New(clientFor(conn))
	}
}

// SetConnection replaces a hosted console's connection, when its
// enterprise's name changes.
func (s *Server) SetConnection(conn *store.Connection) { s.setConnection(conn) }

// hosted reports whether Modelflare's hosted service runs this console.
func (s *Server) hosted() bool { return s.opts.Connection != nil }

func clientFor(conn *store.Connection) *modelflare.Client {
	if conn.Hosted {
		return modelflare.NewHosted(conn.ModelflareURL, conn.AdminKey, conn.EnterpriseID)
	}
	return modelflare.New(conn.ModelflareURL, conn.AdminKey)
}

func (s *Server) current() (*store.Connection, *mfsource.Source) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.conn, s.live
}

// router mounts one plugin's routes; plugin is empty for built-in ones,
// which cannot be switched off.
type router struct {
	server *Server
	prefix string
	plugin string
}

// Get serves a read. Built-in reads are for administrators; a plugin's
// reads are for whoever its settings let see it.
func (r *router) Get(p string, h plugin.Handler) {
	if r.plugin == "" {
		h = adminOnly(h)
	}
	r.server.mux.HandleFunc("GET "+r.join(p), r.server.handle(r.gate(h)))
}

func (r *router) Write(method, p string, h plugin.Handler) {
	r.server.mux.HandleFunc(method+" "+r.join(p), r.server.handle(adminOnly(writeOnly(r.gate(h)))))
}

func (r *router) Self(method, p string, h plugin.Handler) {
	if method != http.MethodGet {
		h = writeOnly(h)
	}
	r.server.mux.HandleFunc(method+" "+r.join(p), r.server.handle(r.gate(h)))
}

// gate applies a plugin's settings to its routes: 404 while it is off, 403
// for members outside its access, and its options on the call.
func (r *router) gate(h plugin.Handler) plugin.Handler {
	if r.plugin == "" {
		return h
	}
	return func(c *plugin.Call) (any, error) {
		cfg, on, err := r.server.pluginConfig(c, r.plugin)
		if err != nil {
			return nil, err
		}
		if !on {
			return nil, plugin.Errorf(http.StatusNotFound, "plugin_disabled", "this plugin is switched off")
		}
		if !c.Guest {
			ok, err := r.server.sees(c, cfg, &viewer{})
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, plugin.Errorf(http.StatusForbidden, "plugin_hidden", "this plugin is not shared with you")
			}
		}
		c.Options = r.server.optionsOf(r.plugin, cfg)
		return h(c)
	}
}

// adminOnly keeps ordinary members out of the routes that manage the
// workspace. Guests see the whole demo.
func adminOnly(h plugin.Handler) plugin.Handler {
	return func(c *plugin.Call) (any, error) {
		if !c.Guest && !c.Actor.IsAdmin() {
			return nil, plugin.Errorf(http.StatusForbidden, "admin_only", "only owners and admins can do this")
		}
		return h(c)
	}
}

// writeOnly refuses changes in the read-only demo workspace.
func writeOnly(h plugin.Handler) plugin.Handler {
	return func(c *plugin.Call) (any, error) {
		if c.Guest || c.Writer == nil {
			return nil, plugin.Errorf(http.StatusForbidden, "guest_readonly",
				"the demo workspace is read-only; connect Modelflare to make changes")
		}
		return h(c)
	}
}

func (r *router) join(p string) string {
	return r.prefix + "/" + strings.TrimPrefix(p, "/")
}

// call resolves who is calling. ok is false when the instance is connected
// and nobody is signed in.
func (s *Server) call(r *http.Request) (c *plugin.Call, ok bool) {
	lang := r.URL.Query().Get("lang")
	if lang == "" {
		lang = r.Header.Get("Accept-Language")
	}
	lang = source.NormalizeLang(lang)
	r = r.WithContext(source.WithLang(r.Context(), lang))
	conn, live := s.current()
	if conn == nil {
		c := &plugin.Call{Request: r, Source: s.opts.Demo, Guest: true, Lang: lang}
		// Self routes act for whoever the guest looks at the demo as,
		// named by ?viewer=; the owner unless they chose the member.
		people := s.demoViewers(r.Context())
		if len(people) > 0 {
			c.Self = people[0].ID
		}
		for _, p := range people {
			if p.ID == r.URL.Query().Get("viewer") {
				c.Self = p.ID
			}
		}
		return c, true
	}
	sess := s.readSession(r, conn)
	if sess == nil {
		return &plugin.Call{Request: r, Lang: lang}, false
	}
	role, ok := s.checkMember(r.Context(), live, sess)
	if !ok || (sess.Via == "modelflare" && s.RefusesModelflare(role)) {
		return &plugin.Call{Request: r, Lang: lang}, false
	}
	// Modelflare records every change as made by this member and limits
	// ordinary members to reading and their own keys.
	r = r.WithContext(modelflare.WithMember(r.Context(), sess.MemberID))
	var src source.Source = live
	var w source.Writer = live
	if s.opts.Channels != nil {
		merged := s.opts.Channels.Wrap(live, live)
		src, w = merged, merged
	}
	return &plugin.Call{
		Request: r,
		Source:  src,
		Writer:  w,
		Actor:   &plugin.Actor{MemberID: sess.MemberID, Name: sess.Name, Role: role, Via: sess.Via},
		Self:    sess.MemberID,
		Lang:    lang,
	}, true
}

// handle serves a workspace endpoint: guests in the demo, signed-in
// administrators once connected.
func (s *Server) handle(h plugin.Handler) http.HandlerFunc {
	return s.serve(h, true)
}

// public serves an endpoint that works signed out.
func (s *Server) public(h plugin.Handler) http.HandlerFunc {
	return s.serve(h, false)
}

func (s *Server) serve(h plugin.Handler, needWorkspace bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		c, ok := s.call(r)
		w.Header().Set("Cache-Control", "no-store")
		var v any
		var err error
		if needWorkspace && !ok {
			err = plugin.Errorf(http.StatusUnauthorized, "signin_required", "sign in with Modelflare to continue")
		} else {
			v, err = h(c)
		}
		if err != nil {
			apiErr := toAPIError(err, r)
			writeJSON(w, apiErr.Status, map[string]any{"error": apiErr})
			return
		}
		if rs, ok := v.(plugin.Responder); ok {
			rs.Respond(w, c.Request)
			return
		}
		writeJSON(w, http.StatusOK, v)
		if d := time.Since(start); d > 2*time.Second {
			slog.Warn("slow api call", "path", r.URL.Path, "duration", d)
		}
	}
}

// toAPIError maps an error onto what the console shows. Modelflare's own
// client errors pass through with their codes.
func toAPIError(err error, r *http.Request) *plugin.Error {
	var apiErr *plugin.Error
	if errors.As(err, &apiErr) {
		return apiErr
	}
	if errors.Is(err, source.ErrNotFound) {
		return plugin.Errorf(http.StatusNotFound, "not_found", "not found")
	}
	if status, code, msg, ok := channel.Describe(err); ok {
		return plugin.Errorf(status, code, "%s", msg)
	}
	if errors.Is(err, source.ErrUnavailable) {
		return plugin.Errorf(http.StatusNotImplemented, "unavailable", "not available for this workspace yet")
	}
	var mfErr *modelflare.APIError
	if errors.As(err, &mfErr) {
		switch {
		case mfErr.Code == "invalid_admin_key":
			return plugin.Errorf(http.StatusConflict, "connection_revoked",
				"this console was disconnected on Modelflare; an owner can reconnect it")
		case mfErr.Status == http.StatusForbidden:
			return plugin.Errorf(http.StatusForbidden, mfErr.Code, "%s", mfErr.Message)
		case mfErr.Status >= 400 && mfErr.Status < 500:
			return plugin.Errorf(mfErr.Status, mfErr.Code, "%s", mfErr.Message)
		}
		slog.Error("modelflare call failed", "path", r.URL.Path, "err", err)
		return plugin.Errorf(http.StatusBadGateway, "upstream_error", "Modelflare did not answer; try again")
	}
	slog.Error("api call failed", "path", r.URL.Path, "err", err)
	return plugin.Errorf(http.StatusInternalServerError, "internal", "internal error")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Debug("write response", "err", err)
	}
}

// Session is what the web app needs to render its shell. Mode is "guest"
// (demo workspace), "signin" (connected, nobody signed in), "admin" (an
// owner or admin) or "member" (anyone else, who sees only their own keys and
// usage).
type Session struct {
	Mode       string           `json:"mode"`
	ReadOnly   bool             `json:"readonly"`
	CanConnect bool             `json:"can_connect"`
	Workspace  source.Workspace `json:"workspace"`
	User       *plugin.Actor    `json:"user,omitempty"`
	Version    string           `json:"version"`
	// ConsoleURL is this console's address, for sharing with the company.
	ConsoleURL string `json:"console_url,omitempty"`
	// Hosted is set for the console Modelflare hosts for every enterprise,
	// which is never connected or disconnected.
	Hosted bool `json:"hosted,omitempty"`
	// Embedded is set when the console is part of modelflare.dev, which
	// signs people in and out.
	Embedded bool `json:"embedded,omitempty"`
	// AlternateURL is the other address of the same console; HomeURL is
	// where "back" leads from an embedded console.
	AlternateURL string `json:"alternate_url,omitempty"`
	HomeURL      string `json:"home_url,omitempty"`
	// StartURL, in a demo-only console, is where to start for real.
	StartURL string `json:"start_url,omitempty"`
	// ModelflareURL, in the demo and before signing in, is where people
	// sign up and apply for an enterprise account.
	ModelflareURL string `json:"modelflare_url,omitempty"`
	// DemoURL, on the hosted sign-in page, is the demo to look around first.
	DemoURL string `json:"demo_url,omitempty"`
	// SupportURL is Modelflare's support page, opened in this enterprise's
	// workspace so that what people send there is filed as the
	// enterprise's ticket.
	SupportURL string `json:"support_url,omitempty"`
	// Notice is a sign-in problem to show, such as not_a_member.
	Notice string `json:"notice,omitempty"`
	// SetupPending opens the first-run guide for an administrator.
	SetupPending bool `json:"setup_pending,omitempty"`
	// Viewers are, in the demo, the people a guest can look at it as: the
	// owner, then an ordinary member.
	Viewers []plugin.Actor `json:"viewers,omitempty"`
}

// supportURL is the support page of the Modelflare at base, opened in the
// workspace of enterpriseID (none for 0, as in the demo).
func supportURL(base string, enterpriseID int) string {
	base = strings.TrimRight(base, "/")
	if base == "" {
		return ""
	}
	if enterpriseID <= 0 {
		return base + "/support-tickets"
	}
	return base + "/support-tickets?workspace=" + idString(enterpriseID)
}

// demoViewers are the demo company's owner and sample member, when the
// demo source has them.
func (s *Server) demoViewers(ctx context.Context) []source.Member {
	if v, ok := s.opts.Demo.(interface {
		Viewers(context.Context) []source.Member
	}); ok {
		return v.Viewers(ctx)
	}
	return nil
}

func (s *Server) session(c *plugin.Call) (any, error) {
	conn, _ := s.current()
	if conn == nil {
		ws, err := s.opts.Demo.Workspace(c.Context())
		if err != nil {
			return nil, err
		}
		out := Session{
			Mode: "guest", ReadOnly: true, CanConnect: !s.opts.DemoOnly, Workspace: ws, Version: s.opts.Version,
			StartURL:      s.opts.StartURL,
			ModelflareURL: s.opts.ModelflareURL,
			SupportURL:    supportURL(s.opts.ModelflareURL, 0),
		}
		for _, m := range s.demoViewers(c.Context()) {
			out.Viewers = append(out.Viewers, plugin.Actor{MemberID: m.ID, Name: m.Name, Role: m.Role, Via: "demo"})
		}
		return out, nil
	}
	ws := source.Workspace{
		ID: idString(conn.EnterpriseID), Name: conn.EnterpriseName, KeyPrefix: conn.KeyPrefix, APIBaseURL: conn.ModelflareURL,
	}
	f := s.frame(c.Request)
	out := Session{
		Mode: "admin", Workspace: ws, User: c.Actor, Version: s.opts.Version, ConsoleURL: conn.InstanceURL,
		Hosted: s.hosted(), Embedded: f.Identity != nil, AlternateURL: f.AlternateURL, HomeURL: f.HomeURL,
		SupportURL: supportURL(conn.ModelflareURL, conn.EnterpriseID),
	}
	switch {
	case c.Actor == nil:
		out.Mode, out.ReadOnly = "signin", true
		if sess := s.readSession(c.Request, conn); sess != nil && sess.Via == "modelflare" && s.CompanySignInOnly() {
			out.Notice = "company_only"
		}
	case !c.Actor.IsAdmin():
		out.Mode = "member"
	default:
		out.SetupPending = s.setupPending()
	}
	return out, nil
}

// spaHandler serves the built web app, falling back to index.html for
// client-side routes. Hashed assets are cached for a year. index.html gets
// the mount as its base, so one build serves every mount.
func (s *Server) spaHandler(web fs.FS) http.Handler {
	if web == nil {
		return placeholder()
	}
	index, err := fs.ReadFile(web, "index.html")
	if err != nil {
		return placeholder()
	}
	files := http.FileServer(http.FS(web))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name != "" {
			if st, err := fs.Stat(web, name); err == nil && !st.IsDir() {
				if strings.HasPrefix(name, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
			if path.Ext(name) != "" {
				http.NotFound(w, r)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		f := s.frame(r)
		page := withBase(index, f.Mount, f.Framed)
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write(page)
	})
}

func placeholder() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("Teamflare web app is not built. Run `bun run build` in web/ and rebuild.\n"))
	})
}
