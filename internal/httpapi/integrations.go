package httpapi

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelflare-ai/teamflare/internal/connector"
	"github.com/modelflare-ai/teamflare/internal/dirsync"
	"github.com/modelflare-ai/teamflare/internal/plugin"
	"github.com/modelflare-ai/teamflare/internal/scim"
	"github.com/modelflare-ai/teamflare/internal/source"
	"github.com/modelflare-ai/teamflare/internal/store"
)

// integrationView is one card of the integrations page: what the catalog
// offers, and for a connected console how it is set up.
type integrationView struct {
	source.Integration
	Fields       []connector.Field `json:"fields"`
	Shows        map[string]string `json:"shows,omitempty"`
	Config       map[string]string `json:"config,omitempty"`
	SecretsSet   []string          `json:"secrets_set,omitempty"`
	Pulls        bool              `json:"pulls,omitempty"`
	OwnerOnly    bool              `json:"owner_only"`
	LastRun      *dirsync.Run      `json:"last_run,omitempty"`
	LastDelivery *Delivery         `json:"last_delivery,omitempty"`
}

// ownerOnly: sign-in and directory settings decide who gets into the
// company's account, so only its owner changes them.
func ownerOnly(category string) bool { return category != connector.Notify }

func (s *Server) registerIntegrations() {
	s.mux.HandleFunc("GET /api/v1/integrations", s.handle(adminOnly(s.listIntegrations)))
	s.mux.HandleFunc("PUT /api/v1/integrations/{category}/{type}", s.handle(adminOnly(writeOnly(s.saveIntegration))))
	s.mux.HandleFunc("DELETE /api/v1/integrations/{category}/{type}", s.handle(adminOnly(writeOnly(s.deleteIntegration))))
	s.mux.HandleFunc("POST /api/v1/integrations/{category}/{type}/sync", s.handle(adminOnly(writeOnly(s.syncNow))))
	s.mux.HandleFunc("POST /api/v1/integrations/{category}/{type}/token", s.handle(adminOnly(writeOnly(s.rotateToken))))
	s.mux.HandleFunc("POST /api/v1/integrations/{category}/{type}/test", s.handle(adminOnly(writeOnly(s.testChannel))))
	s.mux.HandleFunc("GET /api/v1/integrations/runs", s.handle(adminOnly(s.listRuns)))
}

func (s *Server) shows(spec connector.Spec, conn *store.Connection) map[string]string {
	base := "https://teamflare.example"
	if conn != nil {
		base = conn.InstanceURL
	}
	ep := connector.Endpoints{Redirect: base + ssoCallbackPath, SAMLACS: base + samlACSPath, SAMLEntityID: base + samlMetaPath}
	out := map[string]string{}
	for _, key := range spec.Shows {
		switch key {
		case "redirect_uri":
			out[key] = ep.Redirect
		case "saml_acs":
			out[key] = ep.SAMLACS
		case "saml_entity_id", "saml_metadata":
			out[key] = ep.SAMLEntityID
		case "scim_url":
			out[key] = base + "/scim/v2"
		}
	}
	return out
}

func (s *Server) listIntegrations(c *plugin.Call) (any, error) {
	conn, _ := s.current()
	var views []integrationView
	if c.Guest {
		demo, err := c.Source.Integrations(c.Context())
		if err != nil {
			return nil, err
		}
		for _, in := range demo {
			v := integrationView{Integration: in, Fields: []connector.Field{}, OwnerOnly: ownerOnly(in.Category)}
			if spec, ok := connector.Lookup(in.Category, in.ID); ok {
				v.Fields, v.Shows, v.Pulls = spec.Fields, s.shows(spec, nil), in.Category == connector.Directory && connector.Pulls(spec.Type)
			}
			views = append(views, v)
		}
		return views, nil
	}
	settings, err := s.opts.Settings.Load()
	if err != nil {
		return nil, err
	}
	state, err := s.opts.State.Load()
	if err != nil {
		return nil, err
	}
	for _, spec := range connector.Catalog() {
		v := integrationView{
			Integration: source.Integration{ID: spec.Type, Category: spec.Category, Region: spec.Region, Status: "available"},
			Fields:      spec.Fields,
			Shows:       s.shows(spec, conn),
			Pulls:       spec.Category == connector.Directory && connector.Pulls(spec.Type),
			OwnerOnly:   ownerOnly(spec.Category),
		}
		if v.Fields == nil {
			v.Fields = []connector.Field{}
		}
		if stored, ok := settings.Find(spec.Category, spec.Type); ok {
			v.Status = "connected"
			v.Config, v.SecretsSet = connector.Public(spec, stored.Config)
			if spec.Category == connector.Directory {
				for i := range state.Runs {
					if state.Runs[i].Connector == spec.Key() {
						run := state.Runs[i]
						v.LastRun = &run
						if run.Error == "" {
							at := run.FinishedAt
							v.SyncedAt, v.SyncedUser = &at, run.People
						}
						break
					}
				}
			}
			if spec.Category == connector.Notify {
				for i := range state.Deliveries {
					if state.Deliveries[i].Channel == spec.Type {
						d := state.Deliveries[i]
						v.LastDelivery = &d
						break
					}
				}
			}
		}
		views = append(views, v)
	}
	return views, nil
}

func (s *Server) specFor(c *plugin.Call) (connector.Spec, error) {
	spec, ok := connector.Lookup(c.PathValue("category"), c.PathValue("type"))
	if !ok {
		return connector.Spec{}, plugin.Errorf(http.StatusNotFound, "not_found", "no such integration")
	}
	if ownerOnly(spec.Category) && c.Actor.Role != "owner" {
		return connector.Spec{}, plugin.Errorf(http.StatusForbidden, "owner_only", "only the owner can change sign-in and directory settings")
	}
	return spec, nil
}

func scimSpec(spec connector.Spec) bool {
	return spec.Category == connector.Directory && slices.Contains(spec.Shows, "scim_url")
}

// newSCIMToken returns a token and the hash the settings keep.
func newSCIMToken() (string, string) {
	token := "tfscim_" + randomToken(32)
	sum := sha256.Sum256([]byte(token))
	return token, hex.EncodeToString(sum[:])
}

func (s *Server) saveIntegration(c *plugin.Call) (any, error) {
	spec, err := s.specFor(c)
	if err != nil {
		return nil, err
	}
	var in struct {
		Config map[string]string `json:"config"`
	}
	if err := c.DecodeJSON(&in); err != nil {
		return nil, err
	}
	var token string
	_, err = s.opts.Settings.Update(func(settings *connector.Settings) error {
		now := time.Now().UTC()
		for i := range settings.Connectors {
			stored := &settings.Connectors[i]
			if stored.Category != spec.Category || stored.Type != spec.Type {
				continue
			}
			merged, err := connector.Merge(spec, stored.Config, in.Config)
			if err != nil {
				return err
			}
			stored.Config, stored.UpdatedAt = merged, now
			return nil
		}
		merged, err := connector.Merge(spec, nil, in.Config)
		if err != nil {
			return err
		}
		if scimSpec(spec) {
			token, merged["token_hash"] = newSCIMToken()
		}
		settings.Connectors = append(settings.Connectors, connector.Connector{
			Category: spec.Category, Type: spec.Type, Config: merged, CreatedAt: now, UpdatedAt: now, CreatedBy: c.Actor.Name,
		})
		return nil
	})
	if errors.Is(err, connector.ErrInvalid) {
		return nil, plugin.Errorf(http.StatusBadRequest, "invalid_settings", "%s", strings.TrimPrefix(err.Error(), connector.ErrInvalid.Error()+": "))
	}
	if err != nil {
		return nil, err
	}
	s.scim.forget()
	out := map[string]any{"status": "connected"}
	if token != "" {
		out["token"] = token
	}
	return out, nil
}

func (s *Server) deleteIntegration(c *plugin.Call) (any, error) {
	spec, err := s.specFor(c)
	if err != nil {
		return nil, err
	}
	_, err = s.opts.Settings.Update(func(settings *connector.Settings) error {
		settings.Connectors = slices.DeleteFunc(settings.Connectors, func(k connector.Connector) bool {
			return k.Category == spec.Category && k.Type == spec.Type
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.scim.forget()
	return map[string]string{"status": "available"}, nil
}

func (s *Server) rotateToken(c *plugin.Call) (any, error) {
	spec, err := s.specFor(c)
	if err != nil {
		return nil, err
	}
	if !scimSpec(spec) {
		return nil, plugin.Errorf(http.StatusBadRequest, "no_token", "this integration has no token")
	}
	token, hash := newSCIMToken()
	_, err = s.opts.Settings.Update(func(settings *connector.Settings) error {
		for i := range settings.Connectors {
			if settings.Connectors[i].Key() == spec.Key() {
				settings.Connectors[i].Config["token_hash"] = hash
				settings.Connectors[i].UpdatedAt = time.Now().UTC()
				return nil
			}
		}
		return plugin.Errorf(http.StatusNotFound, "not_connected", "connect this directory first")
	})
	if err != nil {
		return nil, err
	}
	s.scim.forget()
	return map[string]string{"token": token}, nil
}

func (s *Server) syncNow(c *plugin.Call) (any, error) {
	spec, ok := connector.Lookup(c.PathValue("category"), c.PathValue("type"))
	if !ok || spec.Category != connector.Directory || !connector.Pulls(spec.Type) {
		return nil, plugin.Errorf(http.StatusBadRequest, "not_pulled", "this directory pushes changes itself")
	}
	settings, err := s.opts.Settings.Load()
	if err != nil {
		return nil, err
	}
	stored, ok := settings.Find(spec.Category, spec.Type)
	if !ok {
		return nil, plugin.Errorf(http.StatusNotFound, "not_connected", "connect this directory first")
	}
	_, live := s.current()
	run, err := s.syncDirectory(c.Context(), live, stored)
	if err != nil {
		return nil, err
	}
	return run, nil
}

func (s *Server) testChannel(c *plugin.Call) (any, error) {
	spec, err := s.specFor(c)
	if err != nil {
		return nil, err
	}
	if spec.Category != connector.Notify {
		return nil, plugin.Errorf(http.StatusBadRequest, "not_a_channel", "only notification channels can be tested")
	}
	settings, err := s.opts.Settings.Load()
	if err != nil {
		return nil, err
	}
	stored, ok := settings.Find(spec.Category, spec.Type)
	if !ok {
		return nil, plugin.Errorf(http.StatusNotFound, "not_connected", "connect this channel first")
	}
	conn, live := s.current()
	admins, err := adminEmails(c.Context(), live.Client())
	if err != nil {
		return nil, err
	}
	msg := testMessage(conn)
	if err := connector.Send(c.Context(), stored, msg, admins); err != nil {
		s.recordDelivery(stored.Type, msg.Event, err)
		return nil, plugin.Errorf(http.StatusBadGateway, "delivery_failed", "%v", err)
	}
	s.recordDelivery(stored.Type, msg.Event, nil)
	return map[string]string{"status": "sent"}, nil
}

func (s *Server) listRuns(c *plugin.Call) (any, error) {
	if c.Guest {
		return []dirsync.Run{}, nil
	}
	state, err := s.opts.State.Load()
	if err != nil {
		return nil, err
	}
	if state.Runs == nil {
		return []dirsync.Run{}, nil
	}
	return state.Runs, nil
}

// scimServers keeps one SCIM server per directory, so its short member
// cache lasts across a directory's burst of requests.
type scimServers struct {
	mu      sync.Mutex
	servers map[string]*scim.Server
}

func (s *scimServers) get(key string, make func() *scim.Server) *scim.Server {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.servers == nil {
		s.servers = map[string]*scim.Server{}
	}
	if srv, ok := s.servers[key]; ok {
		return srv
	}
	srv := make()
	s.servers[key] = srv
	return srv
}

func (s *scimServers) forget() {
	s.mu.Lock()
	s.servers = nil
	s.mu.Unlock()
}

// serveSCIM authenticates a directory by its bearer token and hands the
// request to that directory's SCIM server.
func (s *Server) serveSCIM(w http.ResponseWriter, r *http.Request) {
	fail := func(status int, detail string) {
		w.Header().Set("Content-Type", "application/scim+json; charset=utf-8")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"schemas": []string{"urn:ietf:params:scim:api:messages:2.0:Error"},
			"status":  strconv.Itoa(status),
			"detail":  detail,
		})
	}
	conn, live := s.current()
	if conn == nil {
		fail(http.StatusNotFound, "this console is not connected to Modelflare")
		return
	}
	header := r.Header.Get("Authorization")
	token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	if token == "" || token == header {
		fail(http.StatusUnauthorized, "a bearer token is required")
		return
	}
	sum := sha256.Sum256([]byte(token))
	hash := hex.EncodeToString(sum[:])
	settings, err := s.opts.Settings.Load()
	if err != nil {
		fail(http.StatusInternalServerError, "settings are unreadable")
		return
	}
	var found *connector.Connector
	for i, c := range settings.Connectors {
		if c.Category == connector.Directory && subtle.ConstantTimeCompare([]byte(c.Config["token_hash"]), []byte(hash)) == 1 {
			found = &settings.Connectors[i]
		}
	}
	if found == nil {
		fail(http.StatusUnauthorized, "the token is not valid")
		return
	}
	typ := found.Type
	srv := s.scim.get(conn.ClientID+"|"+typ, func() *scim.Server {
		return &scim.Server{API: live.Client(), Type: typ, Base: conn.InstanceURL + "/scim/v2"}
	})
	r2 := r.Clone(r.Context())
	r2.URL.Path = strings.TrimPrefix(r.URL.Path, "/scim/v2")
	w.Header().Set("Cache-Control", "no-store")
	srv.ServeHTTP(w, r2)
}
