package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/modelflare-ai/teamflare/internal/connector"
	"github.com/modelflare-ai/teamflare/internal/secret"
	"github.com/modelflare-ai/teamflare/internal/source/demo"
	"github.com/modelflare-ai/teamflare/internal/store"
)

// The SCIM endpoint creates, changes and disables members. Only the bearer
// token shown when the directory was connected may reach it.
func TestSCIMRequiresTheDirectoryToken(t *testing.T) {
	dir := t.TempDir()
	keys, err := secret.Load(dir, "0123456789abcdef0123456789abcdef-test")
	if err != nil {
		t.Fatal(err)
	}
	st := store.New(dir, keys)
	// No request below reaches Modelflare: the token check comes first, and
	// ServiceProviderConfig is answered locally.
	if err := st.Save(&store.Connection{
		ModelflareURL: "https://modelflare.invalid", InstanceURL: "https://console.example",
		EnterpriseID: 1, ClientID: "client", AdminKey: "mfadm_unused", ConnectedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	settings := store.NewSealed[connector.Settings](dir, "settings.enc", keys)
	const token = "tfscim_the-right-token"
	sum := sha256.Sum256([]byte(token))
	if _, err := settings.Update(func(s *connector.Settings) error {
		s.Connectors = append(s.Connectors, connector.Connector{
			Category: connector.Directory, Type: "okta", Config: map[string]string{"token_hash": hex.EncodeToString(sum[:])},
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	srv, err := New(Options{
		Demo: demo.New(), Keys: keys, Store: st, Settings: settings,
		State: store.NewSealed[State](dir, "state.enc", keys),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)

	cases := []struct {
		name   string
		header string
		want   int
	}{
		{"no token", "", http.StatusUnauthorized},
		{"wrong token", "Bearer tfscim_someone-elses", http.StatusUnauthorized},
		{"token without the Bearer scheme", token, http.StatusUnauthorized},
		{"basic auth", "Basic " + token, http.StatusUnauthorized},
		{"the directory's token", "Bearer " + token, http.StatusOK},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodGet, "/scim/v2/ServiceProviderConfig", nil)
		if c.header != "" {
			req.Header.Set("Authorization", c.header)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.name, rec.Code, c.want)
		}
	}
}
