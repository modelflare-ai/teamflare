package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelflare-ai/teamflare/internal/modelflare"
	"github.com/modelflare-ai/teamflare/internal/source"
	"github.com/modelflare-ai/teamflare/internal/source/mfsource"
	"github.com/modelflare-ai/teamflare/internal/store"
)

const (
	sessionCookie = "tf_session"
	loginCookie   = "tf_login"
	sessionTTL    = 12 * time.Hour
	loginTTL      = 10 * time.Minute
	callbackPath  = "/api/v1/auth/callback"
)

// sessionClaims is the signed session cookie. ClientID ties it to one
// connection, so reconnecting signs everyone out. Subject is set for people
// who signed in with Modelflare; Via names how they signed in.
type sessionClaims struct {
	Subject  string `json:"sub,omitempty"`
	MemberID string `json:"mid"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Via      string `json:"via,omitempty"`
	ClientID string `json:"cid"`
	Expires  int64  `json:"exp"`
}

// memberCheckTTL is how long a session's membership and role are trusted
// before they are read again, so disabling or demoting someone takes
// effect within minutes.
const memberCheckTTL = 2 * time.Minute

type memberCheck struct {
	role string
	ok   bool
	at   time.Time
}

type memberChecks struct {
	mu   sync.Mutex
	seen map[string]memberCheck
}

// checkMember returns the session member's current role, or false when they
// are no longer an active member.
func (s *Server) checkMember(ctx context.Context, live *mfsource.Source, sess *sessionClaims) (string, bool) {
	key := sess.ClientID + "|" + sess.MemberID
	s.checks.mu.Lock()
	cached, found := s.checks.seen[key]
	s.checks.mu.Unlock()
	if found && time.Since(cached.at) < memberCheckTTL {
		return cached.role, cached.ok
	}
	var m modelflare.Member
	err := live.Client().Get(ctx, "/members/"+url.PathEscape(sess.MemberID), nil, &m)
	if err != nil && !modelflare.IsCode(err, "member_not_found") {
		// Modelflare being briefly unreachable should not sign anyone out.
		slog.Warn("checking a signed-in member failed", "err", err)
		return sess.Role, true
	}
	check := memberCheck{role: m.Role, ok: err == nil && m.Status == "active", at: time.Now()}
	s.checks.mu.Lock()
	if s.checks.seen == nil || len(s.checks.seen) > 10000 {
		s.checks.seen = map[string]memberCheck{}
	}
	s.checks.seen[key] = check
	s.checks.mu.Unlock()
	return check.role, check.ok
}

// newSession signs someone in and sends them to the console.
func (s *Server) newSession(w http.ResponseWriter, r *http.Request, conn *store.Connection, member source.Member, subject, via string) {
	s.setSession(w, r, conn, member, subject, via)
	http.Redirect(w, r, s.home(r), http.StatusFound)
}

func (s *Server) setSession(w http.ResponseWriter, r *http.Request, conn *store.Connection, member source.Member, subject, via string) {
	session := sessionClaims{
		Subject:  subject,
		MemberID: member.ID,
		Name:     member.Name,
		Role:     member.Role,
		Via:      via,
		ClientID: conn.ClientID,
		Expires:  time.Now().Add(sessionTTL).Unix(),
	}
	s.checks.mu.Lock()
	delete(s.checks.seen, conn.ClientID+"|"+member.ID)
	s.checks.mu.Unlock()
	s.setCookie(w, r, sessionCookie, s.signCookie(session), s.cookiePath(r), sessionTTL)
}

type loginClaims struct {
	State    string `json:"state"`
	Verifier string `json:"verifier"`
	ClientID string `json:"cid"`
	Expires  int64  `json:"exp"`
}

func idString(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func randomToken(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}

func (s *Server) signCookie(v any) string {
	payload, _ := json.Marshal(v)
	return s.opts.Keys.Sign(payload)
}

func (s *Server) readCookie(r *http.Request, name string, v any) bool {
	cookie, err := r.Cookie(name)
	if err != nil {
		return false
	}
	payload, ok := s.opts.Keys.Verify(cookie.Value)
	if !ok {
		return false
	}
	return json.Unmarshal(payload, v) == nil
}

func (s *Server) readSession(r *http.Request, conn *store.Connection) *sessionClaims {
	if id := s.frame(r).Identity; id != nil {
		// The hosting site vouched for this request; it has no cookie.
		return &sessionClaims{
			MemberID: id.MemberID, Name: id.Name, Role: id.Role, Via: "modelflare",
			ClientID: conn.ClientID, Expires: time.Now().Add(time.Minute).Unix(),
		}
	}
	var claims sessionClaims
	if !s.readCookie(r, sessionCookie, &claims) {
		return nil
	}
	if claims.ClientID != conn.ClientID || time.Now().Unix() >= claims.Expires || claims.MemberID == "" {
		return nil
	}
	return &claims
}

// secureCookies: cookies are Secure unless the console runs on plain http
// (local development).
func (s *Server) secureCookies(r *http.Request) bool {
	if conn, _ := s.current(); conn != nil {
		return strings.HasPrefix(conn.InstanceURL, "https://")
	}
	return requestScheme(r) == "https"
}

func (s *Server) setCookie(w http.ResponseWriter, r *http.Request, name, value, path string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     path,
		MaxAge:   int(ttl.Seconds()),
		HttpOnly: true,
		Secure:   s.secureCookies(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearCookie(w http.ResponseWriter, r *http.Request, name, path string) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: "", Path: path, MaxAge: -1,
		HttpOnly: true, Secure: s.secureCookies(r), SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) discover(ctx context.Context, conn *store.Connection) (*modelflare.Discovery, error) {
	s.mu.RLock()
	d := s.discovery
	s.mu.RUnlock()
	if d != nil {
		return d, nil
	}
	d, err := modelflare.Discover(ctx, conn.Issuer)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	if s.conn == conn {
		s.discovery = d
	}
	s.mu.Unlock()
	return d, nil
}

// signinError sends the browser back to the console with a code it shows.
func (s *Server) signinError(w http.ResponseWriter, r *http.Request, code string) {
	http.Redirect(w, r, s.home(r)+"?signin_error="+url.QueryEscape(code), http.StatusFound)
}

// login starts "Sign in with Modelflare".
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	conn, _ := s.current()
	if conn == nil || s.hosted() {
		http.Redirect(w, r, s.home(r), http.StatusFound)
		return
	}
	d, err := s.discover(r.Context(), conn)
	if err != nil {
		slog.Error("modelflare discovery failed", "err", err)
		s.signinError(w, r, "upstream_error")
		return
	}
	claims := loginClaims{
		State:    randomToken(24),
		Verifier: randomToken(48),
		ClientID: conn.ClientID,
		Expires:  time.Now().Add(loginTTL).Unix(),
	}
	s.setCookie(w, r, loginCookie, s.signCookie(claims), s.cookiePath(r), loginTTL)
	challenge := sha256.Sum256([]byte(claims.Verifier))
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {conn.ClientID},
		"redirect_uri":          {conn.InstanceURL + callbackPath},
		"scope":                 {"openid profile"},
		"state":                 {claims.State},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, d.AuthorizationEndpoint+"?"+q.Encode(), http.StatusFound)
}

// callback finishes signing in with Modelflare. Active members of the
// connected enterprise get a session; owners and admins see the whole
// console.
func (s *Server) callback(w http.ResponseWriter, r *http.Request) {
	conn, live := s.current()
	if conn == nil || s.hosted() {
		http.Redirect(w, r, s.home(r), http.StatusFound)
		return
	}
	var claims loginClaims
	ok := s.readCookie(r, loginCookie, &claims)
	s.clearCookie(w, r, loginCookie, s.cookiePath(r))
	q := r.URL.Query()
	if code := q.Get("error"); code != "" {
		s.signinError(w, r, "access_denied")
		return
	}
	if !ok || claims.ClientID != conn.ClientID || time.Now().Unix() >= claims.Expires ||
		claims.State == "" || q.Get("state") != claims.State || q.Get("code") == "" {
		s.signinError(w, r, "expired")
		return
	}
	ctx := r.Context()
	d, err := s.discover(ctx, conn)
	if err != nil {
		slog.Error("modelflare discovery failed", "err", err)
		s.signinError(w, r, "upstream_error")
		return
	}
	token, err := modelflare.ExchangeCode(ctx, d, conn.ClientID, conn.ClientSecret, q.Get("code"), conn.InstanceURL+callbackPath, claims.Verifier)
	if err != nil {
		slog.Warn("sign-in code exchange failed", "err", err)
		s.signinError(w, r, "expired")
		return
	}
	user, err := modelflare.FetchUserInfo(ctx, d, token)
	if err != nil {
		slog.Warn("sign-in userinfo failed", "err", err)
		s.signinError(w, r, "upstream_error")
		return
	}
	member, err := live.MemberBySubject(ctx, user.Subject)
	if err != nil {
		if modelflare.IsCode(err, "invalid_admin_key") {
			s.signinError(w, r, "connection_revoked")
			return
		}
		if modelflare.IsCode(err, "member_not_found") {
			s.signinError(w, r, "not_a_member")
			return
		}
		slog.Error("sign-in member lookup failed", "err", err)
		s.signinError(w, r, "upstream_error")
		return
	}
	if member.Status != "active" {
		s.signinError(w, r, "not_a_member")
		return
	}
	if s.RefusesModelflare(member.Role) {
		s.signinError(w, r, "company_only")
		return
	}
	s.newSession(w, r, conn, member, user.Subject, "modelflare")
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.clearCookie(w, r, sessionCookie, s.cookiePath(r))
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// requestScheme is the scheme the browser used, behind a proxy too.
func requestScheme(r *http.Request) string {
	if p := r.Header.Get("X-Forwarded-Proto"); p != "" {
		return strings.ToLower(strings.TrimSpace(strings.Split(p, ",")[0]))
	}
	if r.TLS != nil {
		return "https"
	}
	return "http"
}

func requestHost(r *http.Request) string {
	if h := r.Header.Get("X-Forwarded-Host"); h != "" {
		return strings.TrimSpace(strings.Split(h, ",")[0])
	}
	return r.Host
}

// instanceURL is this console's public base URL.
func (s *Server) instanceURL(r *http.Request) string {
	if s.opts.PublicURL != "" {
		return strings.TrimRight(s.opts.PublicURL, "/")
	}
	return requestScheme(r) + "://" + requestHost(r)
}
