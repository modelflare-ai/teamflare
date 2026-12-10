package httpapi

import (
	"log/slog"
	"net/http"
	"slices"

	"github.com/modelflare-ai/teamflare/internal/connector"
	"github.com/modelflare-ai/teamflare/internal/plugin"
	"github.com/modelflare-ai/teamflare/internal/source"
)

// Workspace settings are the features kept on Modelflare and how people
// sign in to this console, kept in its settings store. Each plugin's own
// settings (on or off, who sees it, its options) are in the same store and
// set from the plugins page. The demo shows all of it read-only, with
// every plugin on and seen by administrators.

type settingsView struct {
	Features source.Features `json:"features"`
	SignIn   signInView      `json:"sign_in"`
}

// signInView is how people sign in. Providers are the company sign-ins
// connected, by type; CompanyOnly takes effect while there is one.
type signInView struct {
	CompanyOnly bool     `json:"company_only"`
	Providers   []string `json:"providers"`
}

func signInOf(v connector.Settings) signInView {
	out := signInView{CompanyOnly: v.CompanySignInOnly, Providers: []string{}}
	for _, c := range v.ByCategory(connector.Login) {
		out.Providers = append(out.Providers, c.Type)
	}
	return out
}

// CompanySignInOnly reports whether this console admits everyone but the
// owner through a company sign-in only. It needs one connected, so removing
// the last never locks anyone out. Unreadable settings count as required:
// the owner can still come in and fix them.
func (s *Server) CompanySignInOnly() bool {
	if s.opts.Settings == nil {
		return false
	}
	v, err := s.opts.Settings.Load()
	if err != nil {
		slog.Error("reading settings failed", "err", err)
		return true
	}
	return v.CompanySignInOnly && len(v.ByCategory(connector.Login)) > 0
}

// RefusesModelflare reports whether someone with role must use a company
// sign-in instead of their Modelflare account. The owner never does, so a
// broken company sign-in cannot lock the company out.
func (s *Server) RefusesModelflare(role string) bool {
	return role != "owner" && s.CompanySignInOnly()
}

// pluginView is a plugin as the console lists it. Visible says whether the
// caller sees it in the sidebar; Access is "admins", "everyone" or
// "departments"; Values are its options as set.
type pluginView struct {
	plugin.Manifest
	Enabled     bool            `json:"enabled"`
	Visible     bool            `json:"visible"`
	Access      string          `json:"access"`
	Departments []string        `json:"departments"`
	Values      map[string]bool `json:"values"`
}

func (s *Server) registerSettings() {
	s.mux.HandleFunc("GET /api/v1/settings", s.handle(adminOnly(s.getSettings)))
	s.mux.HandleFunc("PUT /api/v1/settings/features", s.handle(adminOnly(writeOnly(s.saveFeatures))))
	s.mux.HandleFunc("PUT /api/v1/settings/sign-in", s.handle(adminOnly(writeOnly(s.saveSignIn))))
	s.mux.HandleFunc("PUT /api/v1/settings/setup", s.handle(adminOnly(writeOnly(s.finishSetup))))
	s.mux.HandleFunc("PUT /api/v1/settings/plugins/{id}", s.handle(adminOnly(writeOnly(s.savePlugin))))
}

// pluginConfig is how the workspace set up a plugin, and whether it is on.
// A plugin is off until an administrator turns it on, so a new workspace
// starts with none. The demo workspace shows every plugin on.
func (s *Server) pluginConfig(c *plugin.Call, id string) (connector.PluginConfig, bool, error) {
	if c.Guest || s.opts.Settings == nil {
		return connector.PluginConfig{}, true, nil
	}
	settings, err := s.opts.Settings.Load()
	if err != nil {
		return connector.PluginConfig{}, false, err
	}
	cfg, set := settings.Plugins[id]
	return cfg, set && !cfg.Disabled, nil
}

// optionsOf is a plugin's options: its defaults, overridden by cfg.
func (s *Server) optionsOf(id string, cfg connector.PluginConfig) map[string]bool {
	out := map[string]bool{}
	for _, o := range s.manifestOf(id).Options {
		out[o.Key] = o.Default
		if v, ok := cfg.Options[o.Key]; ok {
			out[o.Key] = v
		}
	}
	return out
}

// viewer is who a call is for, looked up once: the signed-in member, or the
// demo member a guest looks at the console as.
type viewer struct {
	done             bool
	role, department string
}

func (v *viewer) load(c *plugin.Call) error {
	if v.done {
		return nil
	}
	v.done = true
	id := c.Self
	if c.Actor != nil {
		v.role, id = c.Actor.Role, c.Actor.MemberID
		if c.Actor.IsAdmin() {
			return nil
		}
	}
	if id == "" {
		return nil
	}
	m, err := c.Source.Member(c.Context(), id)
	if err != nil {
		return err
	}
	v.role, v.department = m.Role, m.DepartmentID
	return nil
}

// sees reports whether the caller may open a plugin set up as cfg. Owners
// and administrators always may.
func (s *Server) sees(c *plugin.Call, cfg connector.PluginConfig, v *viewer) (bool, error) {
	if err := v.load(c); err != nil {
		return false, err
	}
	switch {
	case v.role == "owner" || v.role == "admin":
		return true, nil
	case cfg.Access == connector.PluginAccessEveryone:
		return true, nil
	case cfg.Access == connector.PluginAccessDepartments:
		return v.department != "" && slices.Contains(cfg.Departments, v.department), nil
	}
	return false, nil
}

func (s *Server) view(c *plugin.Call, m plugin.Manifest, v *viewer) (pluginView, error) {
	out := pluginView{Manifest: m, Enabled: true, Visible: true, Access: "admins", Departments: []string{}, Values: map[string]bool{}}
	if m.Builtin {
		return out, nil
	}
	cfg, on, err := s.pluginConfig(c, m.ID)
	if err != nil {
		return out, err
	}
	out.Enabled = on
	if cfg.Access != connector.PluginAccessAdmins {
		out.Access = cfg.Access
	}
	if cfg.Departments != nil {
		out.Departments = cfg.Departments
	}
	out.Values = s.optionsOf(m.ID, cfg)
	if out.Enabled {
		if out.Visible, err = s.sees(c, cfg, v); err != nil {
			return out, err
		}
	} else {
		out.Visible = false
	}
	return out, nil
}

// listPlugins is every plugin this console runs, as the caller sees it.
func (s *Server) listPlugins(c *plugin.Call) (any, error) {
	v := &viewer{}
	out := make([]pluginView, 0, len(s.manifests))
	for _, m := range s.manifests {
		p, err := s.view(c, m, v)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *Server) getSettings(c *plugin.Call) (any, error) {
	features, err := c.Source.Features(c.Context())
	if err != nil {
		return nil, err
	}
	out := settingsView{Features: features, SignIn: signInView{Providers: []string{}}}
	if !c.Guest && s.opts.Settings != nil {
		v, err := s.opts.Settings.Load()
		if err != nil {
			return nil, err
		}
		out.SignIn = signInOf(v)
	}
	return out, nil
}

// saveSignIn sets whether only company sign-ins admit people. Like the
// sign-in integrations themselves, only the owner decides.
func (s *Server) saveSignIn(c *plugin.Call) (any, error) {
	if c.Actor == nil || c.Actor.Role != "owner" {
		return nil, plugin.Errorf(http.StatusForbidden, "owner_only", "only the enterprise owner can change how people sign in")
	}
	var in struct {
		CompanyOnly bool `json:"company_only"`
	}
	if err := c.DecodeJSON(&in); err != nil {
		return nil, err
	}
	v, err := s.opts.Settings.Update(func(v *connector.Settings) error {
		if in.CompanyOnly && len(v.ByCategory(connector.Login)) == 0 {
			return plugin.Errorf(http.StatusBadRequest, "no_company_sign_in", "connect a company sign-in first")
		}
		v.CompanySignInOnly = in.CompanyOnly
		return nil
	})
	if err != nil {
		return nil, err
	}
	return signInOf(v), nil
}

func (s *Server) saveFeatures(c *plugin.Call) (any, error) {
	var in source.FeaturesUpdate
	if err := c.DecodeJSON(&in); err != nil {
		return nil, err
	}
	return c.Writer.UpdateFeatures(c.Context(), in)
}

// savePlugin replaces a plugin's settings.
func (s *Server) savePlugin(c *plugin.Call) (any, error) {
	m := s.manifestOf(c.Request.PathValue("id"))
	if m.Version == "" || m.Builtin {
		return nil, plugin.Errorf(http.StatusNotFound, "not_found", "no such plugin")
	}
	var in struct {
		Enabled     bool            `json:"enabled"`
		Access      string          `json:"access"`
		Departments []string        `json:"departments"`
		Values      map[string]bool `json:"values"`
	}
	if err := c.DecodeJSON(&in); err != nil {
		return nil, err
	}
	cfg := connector.PluginConfig{Disabled: !in.Enabled, Options: map[string]bool{}}
	switch in.Access {
	case "admins", "":
	case connector.PluginAccessEveryone:
		cfg.Access = in.Access
	case connector.PluginAccessDepartments:
		departments, err := c.Source.Departments(c.Context())
		if err != nil {
			return nil, err
		}
		for _, id := range in.Departments {
			if !slices.ContainsFunc(departments, func(d source.Department) bool { return d.ID == id }) {
				return nil, plugin.Errorf(http.StatusBadRequest, "invalid_department", "no such department: %s", id)
			}
		}
		cfg.Access, cfg.Departments = in.Access, slices.Compact(slices.Sorted(slices.Values(in.Departments)))
	default:
		return nil, plugin.Errorf(http.StatusBadRequest, "invalid_access", "access must be admins, everyone or departments")
	}
	for key, value := range in.Values {
		if !slices.ContainsFunc(m.Options, func(o plugin.Option) bool { return o.Key == key }) {
			return nil, plugin.Errorf(http.StatusBadRequest, "invalid_option", "no such option: %s", key)
		}
		cfg.Options[key] = value
	}
	_, err := s.opts.Settings.Update(func(v *connector.Settings) error {
		if v.Plugins == nil {
			v.Plugins = map[string]connector.PluginConfig{}
		}
		v.Plugins[m.ID] = cfg
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.view(c, m, &viewer{})
}

// setupPending reports whether nobody has finished or skipped the first-run
// guide yet; the console then opens it for administrators.
func (s *Server) setupPending() bool {
	if s.opts.Settings == nil {
		return false
	}
	v, err := s.opts.Settings.Load()
	return err == nil && !v.SetupDone
}

// finishSetup records that the first-run guide was finished or skipped, so
// it no longer opens by itself.
func (s *Server) finishSetup(*plugin.Call) (any, error) {
	_, err := s.opts.Settings.Update(func(v *connector.Settings) error {
		v.SetupDone = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, nil
}

func (s *Server) manifestOf(id string) plugin.Manifest {
	for _, m := range s.manifests {
		if m.ID == id {
			return m
		}
	}
	return plugin.Manifest{}
}
