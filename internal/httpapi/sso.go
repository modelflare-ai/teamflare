package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/modelflare-ai/teamflare/internal/connector"
	"github.com/modelflare-ai/teamflare/internal/modelflare"
	"github.com/modelflare-ai/teamflare/internal/source"
	"github.com/modelflare-ai/teamflare/internal/store"
)

const (
	ssoCookie       = "tf_sso"
	ssoCallbackPath = "/api/v1/auth/sso/callback"
	samlACSPath     = "/api/v1/auth/saml/acs"
	samlMetaPath    = "/api/v1/auth/saml/metadata"
)

// ssoClaims is the signed cookie that carries a company sign-in from the
// redirect to the provider to its return.
type ssoClaims struct {
	Type     string               `json:"type"`
	Login    connector.LoginState `json:"login"`
	ClientID string               `json:"cid"`
	Expires  int64                `json:"exp"`
}

func (s *Server) registerSSO() {
	s.mux.HandleFunc("GET /api/v1/auth/providers", s.providers)
	s.mux.HandleFunc("GET /api/v1/auth/sso/{type}/login", s.ssoLogin)
	s.mux.HandleFunc("GET "+ssoCallbackPath, s.ssoCallback)
	s.mux.HandleFunc("POST "+samlACSPath, s.ssoCallback)
	s.mux.HandleFunc("GET "+samlMetaPath, s.samlMetadata)
}

func endpoints(conn *store.Connection) connector.Endpoints {
	return connector.Endpoints{
		Redirect:     conn.InstanceURL + ssoCallbackPath,
		SAMLACS:      conn.InstanceURL + samlACSPath,
		SAMLEntityID: conn.InstanceURL + samlMetaPath,
	}
}

// providers lists the ways to sign in, for the sign-in screen.
func (s *Server) providers(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	out := []map[string]any{}
	if conn, _ := s.current(); conn != nil {
		// With company sign-in required, Modelflare admits only the owner.
		out = append(out, map[string]any{"type": "modelflare", "owner_only": s.CompanySignInOnly()})
		if settings, err := s.opts.Settings.Load(); err == nil {
			for _, c := range settings.ByCategory(connector.Login) {
				out = append(out, map[string]any{"type": c.Type})
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"providers": out})
}

func (s *Server) ssoLogin(w http.ResponseWriter, r *http.Request) {
	conn, _ := s.current()
	if conn == nil {
		http.Redirect(w, r, s.home(r), http.StatusFound)
		return
	}
	settings, err := s.opts.Settings.Load()
	if err != nil {
		slog.Error("reading integrations failed", "err", err)
		s.signinError(w, r, "sso_failed")
		return
	}
	c, ok := settings.Find(connector.Login, r.PathValue("type"))
	if !ok {
		s.signinError(w, r, "sso_unavailable")
		return
	}
	claims := ssoClaims{
		Type:     c.Type,
		Login:    connector.LoginState{State: randomToken(24), Nonce: randomToken(24), Verifier: randomToken(48)},
		ClientID: conn.ClientID,
		Expires:  time.Now().Add(loginTTL).Unix(),
	}
	target, err := connector.BeginLogin(r.Context(), c, endpoints(conn), claims.Login)
	if err != nil {
		slog.Warn("starting a company sign-in failed", "type", c.Type, "err", err)
		s.signinError(w, r, "sso_failed")
		return
	}
	cookie := &http.Cookie{
		Name: ssoCookie, Value: s.signCookie(claims), Path: s.cookiePath(r),
		MaxAge: int(loginTTL.Seconds()), HttpOnly: true, Secure: s.secureCookies(r), SameSite: http.SameSiteLaxMode,
	}
	// SAML answers arrive as a cross-site POST, which only carries a
	// SameSite=None cookie.
	if c.Type == "saml" && cookie.Secure {
		cookie.SameSite = http.SameSiteNoneMode
	}
	http.SetCookie(w, cookie)
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, target, http.StatusFound)
}

func (s *Server) ssoCallback(w http.ResponseWriter, r *http.Request) {
	conn, live := s.current()
	if conn == nil {
		http.Redirect(w, r, s.home(r), http.StatusFound)
		return
	}
	var claims ssoClaims
	ok := s.readCookie(r, ssoCookie, &claims)
	http.SetCookie(w, &http.Cookie{Name: ssoCookie, Value: "", Path: s.cookiePath(r), MaxAge: -1, HttpOnly: true, Secure: s.secureCookies(r)})
	state := r.URL.Query().Get("state")
	if r.Method == http.MethodPost {
		state = r.PostFormValue("RelayState")
	}
	if !ok || claims.ClientID != conn.ClientID || time.Now().Unix() >= claims.Expires ||
		claims.Login.State == "" || state != claims.Login.State {
		s.signinError(w, r, "expired")
		return
	}
	settings, err := s.opts.Settings.Load()
	if err != nil {
		s.signinError(w, r, "sso_failed")
		return
	}
	c, found := settings.Find(connector.Login, claims.Type)
	if !found {
		s.signinError(w, r, "sso_unavailable")
		return
	}
	ctx := r.Context()
	id, err := connector.FinishLogin(ctx, c, endpoints(conn), r, claims.Login)
	if err != nil {
		if errors.Is(err, connector.ErrDenied) {
			s.signinError(w, r, "access_denied")
			return
		}
		slog.Warn("company sign-in failed", "type", c.Type, "err", err)
		s.signinError(w, r, "sso_failed")
		return
	}
	member, err := memberForIdentity(ctx, live.Client(), id)
	if err != nil {
		if modelflare.IsCode(err, "invalid_admin_key") {
			s.signinError(w, r, "connection_revoked")
			return
		}
		slog.Error("company sign-in member lookup failed", "err", err)
		s.signinError(w, r, "upstream_error")
		return
	}
	if member == nil {
		slog.Info("company sign-in by someone who is not a member", "type", c.Type)
		s.signinError(w, r, "not_a_member")
		return
	}
	if member.Status != "active" {
		s.signinError(w, r, "not_a_member")
		return
	}
	s.newSession(w, r, conn, source.Member{ID: strconv.Itoa(member.ID), Name: member.Name, Role: member.Role}, "", c.Type)
}

// memberForIdentity finds the member who signed in: by the directory ID
// sync stored, else by an email address the provider vouches for.
func memberForIdentity(ctx context.Context, api *modelflare.Client, id connector.Identity) (*modelflare.Member, error) {
	members, err := api.AllMembers(ctx)
	if err != nil {
		return nil, err
	}
	for i := range members {
		if members[i].ExternalID == id.ExternalID {
			return &members[i], nil
		}
	}
	if !id.EmailVerified || id.Email == "" {
		return nil, nil
	}
	for i := range members {
		m := &members[i]
		if strings.EqualFold(m.Email, id.Email) || strings.EqualFold(m.ContactEmail, id.Email) {
			return m, nil
		}
	}
	return nil, nil
}

func (s *Server) samlMetadata(w http.ResponseWriter, r *http.Request) {
	conn, _ := s.current()
	if conn == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/samlmetadata+xml")
	_, _ = w.Write(connector.SAMLMetadata(endpoints(conn)))
}
