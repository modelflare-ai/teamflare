package httpapi

import (
	"testing"

	"github.com/modelflare-ai/teamflare/internal/connector"
	"github.com/modelflare-ai/teamflare/internal/plugin"
	"github.com/modelflare-ai/teamflare/internal/secret"
	"github.com/modelflare-ai/teamflare/internal/store"
)

// A plugin is off until an administrator turns it on, in the first-run guide
// or on the plugins page; switching it off again keeps it off. The demo
// workspace shows every plugin on.
func TestPluginsStartOff(t *testing.T) {
	dir := t.TempDir()
	keys, err := secret.Load(dir, "0123456789abcdef0123456789abcdef-test")
	if err != nil {
		t.Fatal(err)
	}
	settings := store.NewSealed[connector.Settings](dir, "settings.enc", keys)
	s := &Server{opts: Options{Settings: settings}}
	member := &plugin.Call{}
	on := func(id string) bool {
		t.Helper()
		_, ok, err := s.pluginConfig(member, id)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if on("usage-insights") {
		t.Fatal("a plugin nobody turned on is on")
	}
	if _, err := settings.Update(func(v *connector.Settings) error {
		v.Plugins = map[string]connector.PluginConfig{
			"usage-insights": {},
			"cost-advisor":   {Disabled: true},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !on("usage-insights") {
		t.Error("a plugin turned on is off")
	}
	if on("cost-advisor") {
		t.Error("a plugin switched off is on")
	}
	if _, ok, _ := s.pluginConfig(&plugin.Call{Guest: true}, "cost-advisor"); !ok {
		t.Error("the demo workspace hides a plugin")
	}
}
