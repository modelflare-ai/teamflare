package httpapi

import (
	"context"
	"encoding/json"
	"html"
	"net/http"
	"strings"
	"time"

	"github.com/modelflare-ai/teamflare/internal/secret"
	"github.com/modelflare-ai/teamflare/internal/source"
)

// Frame is how one request reaches the console. A self-hosted console runs
// at the root of its own address. Modelflare's hosted service serves the
// same console under a path on two sites, and inside modelflare.dev already
// knows who is calling; it says so with the frame.
type Frame struct {
	// Mount is the path the console is served under, such as "/console";
	// "" at the root.
	Mount string
	// Identity, when set, is the member the request comes from, vouched for
	// by the site around the console. It replaces the session cookie.
	Identity *Identity
	// AlternateURL is the other address of the same console, offered in the
	// header.
	AlternateURL string
	// HomeURL is where "back" leads when the console is part of another site.
	HomeURL string
	// Framed is set when the site shows the console in a frame on its own
	// pages, under its own header. Only that site may frame it, and links
	// leaving the console open in the whole window.
	Framed bool
}

// Identity is a member a hosting site vouches for.
type Identity struct {
	MemberID string
	Name     string
	Role     string
}

type frameKey struct{}

// WithFrame attaches the frame to the request.
func WithFrame(r *http.Request, f Frame) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), frameKey{}, f))
}

func (s *Server) frame(r *http.Request) Frame {
	if f, ok := r.Context().Value(frameKey{}).(Frame); ok {
		return f
	}
	return Frame{Mount: s.opts.Mount}
}

// home is the console's start page.
func (s *Server) home(r *http.Request) string { return s.frame(r).Mount + "/" }

// cookiePath scopes the console's cookies to its mount.
func (s *Server) cookiePath(r *http.Request) string {
	if m := s.frame(r).Mount; m != "" {
		return m
	}
	return "/"
}

// StartSession signs the member in to this console. The hosted service
// calls it after "Sign in with Modelflare" and after opening an enterprise.
func (s *Server) StartSession(w http.ResponseWriter, r *http.Request, member source.Member, subject, via string) {
	if conn, _ := s.current(); conn != nil {
		s.setSession(w, r, conn, member, subject, via)
	}
}

// SessionClientID returns the connection a request's session cookie belongs
// to, or "" when it has no valid session. The hosted service routes
// requests by it.
func SessionClientID(keys *secret.Keys, r *http.Request) string {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	payload, ok := keys.Verify(cookie.Value)
	if !ok {
		return ""
	}
	var claims sessionClaims
	if json.Unmarshal(payload, &claims) != nil || time.Now().Unix() >= claims.Expires || claims.MemberID == "" {
		return ""
	}
	return claims.ClientID
}

// withBase points the web app's relative links at the mount. In a frame,
// plain links open in the whole window; the app's own links navigate inside
// it.
func withBase(index []byte, mount string, framed bool) []byte {
	tag := `<base href="` + html.EscapeString(mount+"/") + `"`
	if framed {
		tag += ` target="_top"`
	}
	tag += `>`
	return []byte(strings.Replace(string(index), "<head>", "<head>"+tag, 1))
}
