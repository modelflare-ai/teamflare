package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/modelflare-ai/teamflare/internal/source/demo"
)

// Only the console Modelflare shows under its own header may be framed, and
// only by its own site; its plain links open in the whole window. Every
// other console refuses frames.
func TestOnlyTheFramedConsoleMayBeFramed(t *testing.T) {
	srv, err := New(Options{
		Demo: demo.New(), DemoOnly: true,
		Web: fstest.MapFS{"index.html": {Data: []byte("<html><head><title>x</title></head></html>")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	get := func(f *Frame) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/members", nil)
		if f != nil {
			r = WithFrame(r, *f)
		}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		return w
	}

	own := get(&Frame{Mount: "/console"})
	if got := own.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("own address: X-Frame-Options %q, want DENY", got)
	}
	if !strings.Contains(own.Body.String(), `<base href="/console/">`) {
		t.Errorf("own address: page %s, want a plain base tag", own.Body.String())
	}

	framed := get(&Frame{Mount: "/org-frame", Framed: true})
	if got := framed.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Errorf("framed: X-Frame-Options %q, want SAMEORIGIN", got)
	}
	if got := framed.Header().Get("Content-Security-Policy"); got != "frame-ancestors 'self'" {
		t.Errorf("framed: Content-Security-Policy %q", got)
	}
	if !strings.Contains(framed.Body.String(), `<base href="/org-frame/" target="_top">`) {
		t.Errorf("framed: page %s, want links to open in the whole window", framed.Body.String())
	}
}
