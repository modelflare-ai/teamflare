package hosted

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelflare-ai/teamflare/internal/modelflare"
)

// Requests to /org-frame carry the Modelflare user the gateway vouches for. Only a
// fresh signature over that user, made with the hosted key in the format the
// gateway sends, may get through.
func TestEmbeddedUserNeedsTheGatewaySignature(t *testing.T) {
	h := &Handler{cfg: Config{HostedKey: "mfhost_0123456789abcdef0123456789abcdef"}}
	sign := func(key string, at time.Time, user string) string {
		ts := strconv.FormatInt(at.Unix(), 10)
		mac := hmac.New(sha256.New, []byte(key))
		mac.Write([]byte("teamflare-embed:" + ts + ":" + user))
		return "t=" + ts + ",v1=" + hex.EncodeToString(mac.Sum(nil))
	}
	now := time.Now()
	cases := []struct {
		name, user, sig string
		ok              bool
	}{
		{"signed", "42", sign(h.cfg.HostedKey, now, "42"), true},
		{"no signature", "42", "", false},
		{"other key", "42", sign("mfhost_ffffffffffffffffffffffffffffffff", now, "42"), false},
		{"signed for someone else", "43", sign(h.cfg.HostedKey, now, "42"), false},
		{"stale", "42", sign(h.cfg.HostedKey, now.Add(-10*time.Minute), "42"), false},
		{"not a user", "0", sign(h.cfg.HostedKey, now, "0"), false},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/org-frame/api/v1/session", nil)
		r.Header.Set(userHeader, c.user)
		if c.sig != "" {
			r.Header.Set(signatureHeader, c.sig)
		}
		if _, ok := h.verifyEmbed(r); ok != c.ok {
			t.Errorf("%s: accepted=%v, want %v", c.name, ok, c.ok)
		}
	}
}

// The gateway answers modelflare.dev/org-frame/ with a redirect to
// /org-frame before it forwards anything, so /org-frame must be the console
// itself: sending it on to /org-frame/ would loop until the browser gave up.
// An unsigned request reaching the console is refused, not redirected.
func TestEmbeddedHomeIsServedWithoutTrailingSlash(t *testing.T) {
	h := &Handler{cfg: Config{HostedKey: "mfhost_0123456789abcdef0123456789abcdef"}}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/org-frame", nil))
	if w.Code != 401 || w.Header().Get("Location") != "" {
		t.Fatalf("/org-frame: status %d, location %q; want the console's 401, no redirect", w.Code, w.Header().Get("Location"))
	}
	// Nothing is served at /org any more: that is Modelflare's page.
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/org", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("/org: status %d; want 404", w.Code)
	}
	// teamflare.dev's own mounts still add the slash; no gateway there.
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/guest", nil))
	if w.Code != 302 || w.Header().Get("Location") != "/guest/" {
		t.Fatalf("/guest: status %d, location %q; want a redirect to /guest/", w.Code, w.Header().Get("Location"))
	}
}

// Someone signed in to Modelflare without an enterprise is sent to apply for
// one on Modelflare; the console never opens one itself. The page is in a
// frame, so it moves the whole window rather than redirecting the frame.
func TestNoEnterpriseGoesToTheApplication(t *testing.T) {
	mf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/enterprise/v1/hosted/membership" {
			t.Errorf("unexpected call %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":"member_not_found","message":"not a member"}}`))
	}))
	defer mf.Close()
	key := "mfhost_0123456789abcdef0123456789abcdef"
	h := &Handler{
		cfg: Config{HostedKey: key, ModelflareURL: "https://modelflare.dev"},
		api: modelflare.NewHosted(mf.URL, key, 0),
	}
	signed := func(path string) *http.Request {
		r := httptest.NewRequest("GET", path, nil)
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		mac := hmac.New(sha256.New, []byte(key))
		mac.Write([]byte("teamflare-embed:" + ts + ":42"))
		r.Header.Set(userHeader, "42")
		r.Header.Set(signatureHeader, "t="+ts+",v1="+hex.EncodeToString(mac.Sum(nil)))
		return r
	}
	for _, path := range []string{"/org-frame", "/org-frame/", "/org-frame/members"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, signed(path))
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `window.top.location.replace("https://modelflare.dev/enterprise-partnership")`) {
			t.Errorf("%s: status %d, body %s; want the whole window sent to the application page", path, w.Code, w.Body.String())
		}
	}
	for _, path := range []string{"/org-frame/api/v1/session", "/org-frame/api/v1/hosted/open"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, signed(path))
		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "no_enterprise") {
			t.Errorf("%s: status %d, body %s; want 403 no_enterprise", path, w.Code, w.Body.String())
		}
	}
}

// A page of the frame opened on its own (a new tab, a pasted link) goes to
// the same page on /org, under Modelflare's header. The frame itself and the
// console's API calls are served.
func TestFramePageOpenedOnItsOwnGoesToOrg(t *testing.T) {
	h := &Handler{cfg: Config{HostedKey: "mfhost_0123456789abcdef0123456789abcdef"}}
	cases := []struct{ path, dest, want string }{
		{"/org-frame", "document", "/org"},
		{"/org-frame/", "document", "/org"},
		{"/org-frame/members?tab=keys", "document", "/org/members?tab=keys"},
		{"/org-frame/members", "iframe", ""},
		{"/org-frame/api/v1/session", "document", ""},
		{"/org-frame/members", "", ""},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", c.path, nil)
		if c.dest != "" {
			r.Header.Set("Sec-Fetch-Dest", c.dest)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if got := w.Header().Get("Location"); got != c.want {
			t.Errorf("%s (%s): location %q, want %q", c.path, c.dest, got, c.want)
		}
	}
}
