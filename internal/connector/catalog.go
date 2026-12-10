// Package connector holds the company integrations a console can be wired
// to: sign-in providers, directories to sync people from and channels to
// send alerts to. Their settings are kept encrypted in the data directory.
package connector

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Categories.
const (
	Login     = "login"
	Directory = "directory"
	Notify    = "notify"
)

// Field is one setting of a connector, as the console's form shows it.
// Kind is "text", "secret", "url", "textarea", "secret_textarea" or
// "select".
type Field struct {
	Key      string   `json:"key"`
	Kind     string   `json:"kind"`
	Required bool     `json:"required"`
	Default  string   `json:"default,omitempty"`
	Options  []string `json:"options,omitempty"`
}

// IsSecret reports whether the field's value is never sent back.
func (f Field) IsSecret() bool { return f.Kind == "secret" || f.Kind == "secret_textarea" }

// Spec is an integration the console offers.
type Spec struct {
	Category string  `json:"category"`
	Type     string  `json:"type"`
	Region   string  `json:"region"`
	Fields   []Field `json:"fields"`
	// Shows names values the console displays for the administrator to copy
	// into the other side: "redirect_uri", "saml_acs", "saml_entity_id",
	// "saml_metadata" or "scim_url".
	Shows []string `json:"shows,omitempty"`
}

// Key is "<category>:<type>".
func (s Spec) Key() string { return s.Category + ":" + s.Type }

func text(key string, required bool) Field { return Field{Key: key, Kind: "text", Required: required} }
func secret(key string, required bool) Field {
	return Field{Key: key, Kind: "secret", Required: required}
}
func link(key string, required bool) Field { return Field{Key: key, Kind: "url", Required: required} }
func language(def string) Field {
	return Field{Key: "language", Kind: "select", Required: true, Default: def, Options: []string{"en", "zh-CN"}}
}

var catalog = []Spec{
	{Category: Login, Type: "okta", Region: "global", Fields: []Field{text("domain", true), text("client_id", true), secret("client_secret", true)}, Shows: []string{"redirect_uri"}},
	{Category: Login, Type: "entra", Region: "global", Fields: []Field{text("tenant_id", true), text("client_id", true), secret("client_secret", true)}, Shows: []string{"redirect_uri"}},
	{Category: Login, Type: "google", Region: "global", Fields: []Field{text("client_id", true), secret("client_secret", true), text("domain", false)}, Shows: []string{"redirect_uri"}},
	{Category: Login, Type: "oidc", Region: "global", Fields: []Field{link("issuer", true), text("client_id", true), secret("client_secret", true)}, Shows: []string{"redirect_uri"}},
	{Category: Login, Type: "saml", Region: "global", Fields: []Field{link("metadata_url", false), {Key: "metadata_xml", Kind: "textarea"}}, Shows: []string{"saml_acs", "saml_entity_id", "saml_metadata"}},
	{Category: Login, Type: "feishu", Region: "cn", Fields: []Field{text("app_id", true), secret("app_secret", true)}, Shows: []string{"redirect_uri"}},
	{Category: Login, Type: "lark", Region: "global", Fields: []Field{text("app_id", true), secret("app_secret", true)}, Shows: []string{"redirect_uri"}},
	{Category: Login, Type: "wecom", Region: "cn", Fields: []Field{text("corp_id", true), text("agent_id", true), secret("secret", true)}, Shows: []string{"redirect_uri"}},
	{Category: Login, Type: "dingtalk", Region: "cn", Fields: []Field{text("client_id", true), secret("client_secret", true)}, Shows: []string{"redirect_uri"}},

	{Category: Directory, Type: "okta", Region: "global", Shows: []string{"scim_url"}},
	{Category: Directory, Type: "entra", Region: "global", Shows: []string{"scim_url"}},
	{Category: Directory, Type: "google", Region: "global", Fields: []Field{{Key: "service_account_json", Kind: "secret_textarea", Required: true}, text("admin_email", true)}},
	{Category: Directory, Type: "scim", Region: "global", Shows: []string{"scim_url"}},
	{Category: Directory, Type: "ldap", Region: "global", Fields: []Field{
		link("url", true), text("bind_dn", true), secret("bind_password", true), text("base_dn", true),
		{Key: "user_filter", Kind: "text", Required: true, Default: "(&(objectClass=user)(mail=*))"},
		{Key: "id_attribute", Kind: "text", Required: true, Default: "objectGUID"},
	}},
	{Category: Directory, Type: "feishu", Region: "cn", Fields: []Field{text("app_id", true), secret("app_secret", true)}},
	{Category: Directory, Type: "lark", Region: "global", Fields: []Field{text("app_id", true), secret("app_secret", true)}},
	{Category: Directory, Type: "wecom", Region: "cn", Fields: []Field{text("corp_id", true), secret("secret", true)}},
	{Category: Directory, Type: "dingtalk", Region: "cn", Fields: []Field{text("client_id", true), secret("client_secret", true)}},

	{Category: Notify, Type: "email", Region: "global", Fields: []Field{
		text("smtp_host", true), {Key: "smtp_port", Kind: "text", Required: true, Default: "587"},
		text("smtp_username", false), secret("smtp_password", false), text("from", true), text("to", false), language("en"),
	}},
	{Category: Notify, Type: "webhook", Region: "global", Fields: []Field{link("url", true), secret("signing_secret", false), language("en")}},
	{Category: Notify, Type: "slack", Region: "global", Fields: []Field{{Key: "webhook_url", Kind: "secret", Required: true}, language("en")}},
	{Category: Notify, Type: "teams", Region: "global", Fields: []Field{{Key: "webhook_url", Kind: "secret", Required: true}, language("en")}},
	{Category: Notify, Type: "feishu", Region: "cn", Fields: []Field{{Key: "webhook_url", Kind: "secret", Required: true}, secret("signing_secret", false), language("zh-CN")}},
	{Category: Notify, Type: "lark", Region: "global", Fields: []Field{{Key: "webhook_url", Kind: "secret", Required: true}, secret("signing_secret", false), language("en")}},
	{Category: Notify, Type: "wecom", Region: "cn", Fields: []Field{{Key: "webhook_url", Kind: "secret", Required: true}, language("zh-CN")}},
	{Category: Notify, Type: "dingtalk", Region: "cn", Fields: []Field{{Key: "webhook_url", Kind: "secret", Required: true}, secret("signing_secret", false), language("zh-CN")}},
}

// Catalog lists every integration the console offers, in display order.
func Catalog() []Spec { return slices.Clone(catalog) }

// Lookup returns the spec for "<category>:<type>".
func Lookup(category, typ string) (Spec, bool) {
	for _, s := range catalog {
		if s.Category == category && s.Type == typ {
			return s, true
		}
	}
	return Spec{}, false
}

// Connector is one configured integration.
type Connector struct {
	Category  string            `json:"category"`
	Type      string            `json:"type"`
	Config    map[string]string `json:"config"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
	CreatedBy string            `json:"created_by"`
}

// Key is "<category>:<type>".
func (c Connector) Key() string { return c.Category + ":" + c.Type }

// Get returns a setting, or its default.
func (c Connector) Get(key string) string {
	if v := strings.TrimSpace(c.Config[key]); v != "" {
		return v
	}
	if spec, ok := Lookup(c.Category, c.Type); ok {
		for _, f := range spec.Fields {
			if f.Key == key {
				return f.Default
			}
		}
	}
	return ""
}

// Settings is what the console stores about its integrations and plugins.
type Settings struct {
	Connectors []Connector `json:"connectors"`
	// Plugins holds each plugin's settings by plugin ID. A plugin missing
	// here is off until an administrator turns it on, in the first-run
	// guide or on the plugins page; once on it is seen by administrators
	// only, with its default options, unless set otherwise.
	Plugins map[string]PluginConfig `json:"plugins,omitempty"`
	// CompanySignInOnly admits everyone but the owner through a company
	// sign-in only. It takes effect while one is connected.
	CompanySignInOnly bool `json:"company_sign_in_only,omitempty"`
	// SetupDone is set once an administrator finished or skipped the
	// first-run guide.
	SetupDone bool `json:"setup_done,omitempty"`
}

// Who besides owners and administrators can open a plugin.
const (
	PluginAccessAdmins      = ""
	PluginAccessEveryone    = "everyone"
	PluginAccessDepartments = "departments"
)

// PluginConfig is how an administrator set up one plugin. Owners and
// administrators always see an enabled plugin; Access widens that to every
// member or to the members of Departments. Options overrides the plugin's
// own switches.
type PluginConfig struct {
	Disabled    bool            `json:"disabled,omitempty"`
	Access      string          `json:"access,omitempty"`
	Departments []string        `json:"departments,omitempty"`
	Options     map[string]bool `json:"options,omitempty"`
}

// Find returns the connector with the key.
func (s *Settings) Find(category, typ string) (Connector, bool) {
	for _, c := range s.Connectors {
		if c.Category == category && c.Type == typ {
			return c, true
		}
	}
	return Connector{}, false
}

// ByCategory returns the connectors of a category.
func (s *Settings) ByCategory(category string) []Connector {
	var out []Connector
	for _, c := range s.Connectors {
		if c.Category == category {
			out = append(out, c)
		}
	}
	return out
}

// ErrInvalid is returned for settings that cannot be saved.
var ErrInvalid = errors.New("invalid connector settings")

// Merge applies submitted settings onto the stored ones and checks them.
// A secret submitted empty keeps its stored value, so the console never has
// to show a secret to edit the other settings. Unknown keys are refused.
func Merge(spec Spec, stored map[string]string, submitted map[string]string) (map[string]string, error) {
	out := map[string]string{}
	known := map[string]Field{}
	for _, f := range spec.Fields {
		known[f.Key] = f
	}
	for k := range submitted {
		if _, ok := known[k]; !ok {
			return nil, fmt.Errorf("%w: unknown setting %q", ErrInvalid, k)
		}
	}
	for _, f := range spec.Fields {
		v := strings.TrimSpace(submitted[f.Key])
		if f.Kind == "textarea" || f.Kind == "secret_textarea" {
			v = strings.TrimSpace(strings.ReplaceAll(submitted[f.Key], "\r\n", "\n"))
		}
		if v == "" && f.IsSecret() {
			v = stored[f.Key]
		}
		if v == "" {
			v = f.Default
		}
		if len(v) > 64<<10 {
			return nil, fmt.Errorf("%w: %s is too long", ErrInvalid, f.Key)
		}
		if v == "" && f.Required {
			return nil, fmt.Errorf("%w: %s is required", ErrInvalid, f.Key)
		}
		if v != "" && f.Kind == "url" {
			u, err := url.Parse(v)
			if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "ldaps" && u.Scheme != "ldap") {
				return nil, fmt.Errorf("%w: %s must be a URL", ErrInvalid, f.Key)
			}
		}
		if v != "" && f.Kind == "select" && !slices.Contains(f.Options, v) {
			return nil, fmt.Errorf("%w: %s must be one of %s", ErrInvalid, f.Key, strings.Join(f.Options, ", "))
		}
		if v != "" {
			out[f.Key] = v
		}
	}
	// Settings that are not form fields (a SCIM token's hash) are kept.
	for k, v := range stored {
		if _, ok := known[k]; !ok {
			out[k] = v
		}
	}
	if spec.Key() == "login:saml" && out["metadata_url"] == "" && out["metadata_xml"] == "" {
		return nil, fmt.Errorf("%w: metadata_url or metadata_xml is required", ErrInvalid)
	}
	return out, nil
}

// Public returns the settings the console may show: every secret is left
// out and listed in secretsSet instead.
func Public(spec Spec, config map[string]string) (public map[string]string, secretsSet []string) {
	public = map[string]string{}
	for _, f := range spec.Fields {
		v, ok := config[f.Key]
		if !ok || v == "" {
			continue
		}
		if f.IsSecret() {
			secretsSet = append(secretsSet, f.Key)
			continue
		}
		public[f.Key] = v
	}
	return public, secretsSet
}
