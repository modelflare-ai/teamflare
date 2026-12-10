package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/modelflare-ai/teamflare/internal/channel"
	"github.com/modelflare-ai/teamflare/internal/plugin"
)

// Self-built channels are the company's own New API or sub2api, connected
// from the settings page. Modelflare stays the default everywhere; a
// channel only adds a place keys can be made on (see package channel).

// channelView is a channel as the console shows it, without credentials.
// Members get only what picking a channel for their own key needs.
type channelView struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	Name       string     `json:"name"`
	BaseURL    string     `json:"base_url"`
	CreatedAt  *time.Time `json:"created_at,omitempty"`
	CreatedBy  string     `json:"created_by,omitempty"`
	Account    string     `json:"account,omitempty"`
	BalanceUSD *float64   `json:"balance_usd,omitempty"`
	Error      string     `json:"error,omitempty"`
	CheckedAt  *time.Time `json:"checked_at,omitempty"`
	SyncedAt   *time.Time `json:"synced_at,omitempty"`
	// AuthorizedUntil is when a sub2api authorization runs out.
	AuthorizedUntil *time.Time `json:"authorized_until,omitempty"`
	Keys            int        `json:"keys"`
}

func (s *Server) viewOf(c channel.Channel, admin bool) channelView {
	v := channelView{ID: c.ID, Kind: c.Kind, Name: c.Name, BaseURL: c.BaseURL}
	if !admin {
		return v
	}
	created := c.CreatedAt
	v.CreatedAt, v.CreatedBy = &created, c.CreatedBy
	v.Account, v.BalanceUSD, v.Error = c.Health.Account, c.Health.BalanceUSD, c.Health.Error
	v.CheckedAt, v.SyncedAt = c.Health.CheckedAt, c.Health.SyncedAt
	if c.OAuth != nil && c.OAuth.GrantExpiry > 0 {
		t := time.Unix(c.OAuth.GrantExpiry, 0).UTC()
		v.AuthorizedUntil = &t
	}
	v.Keys = s.opts.Channels.KeyCount(c.ID)
	return v
}

func (s *Server) registerChannels() {
	s.mux.HandleFunc("GET /api/v1/channels", s.handle(s.listChannels))
	s.mux.HandleFunc("GET /api/v1/channels/{id}/options", s.handle(s.channelOptions))
	s.mux.HandleFunc("GET /api/v1/channels/callback", s.channelCallback)
	s.mux.HandleFunc("POST /api/v1/channels", s.handle(adminOnly(writeOnly(s.addChannel))))
	s.mux.HandleFunc("POST /api/v1/channels/authorize", s.handle(adminOnly(writeOnly(s.authorizeChannel))))
	s.mux.HandleFunc("PATCH /api/v1/channels/{id}", s.handle(adminOnly(writeOnly(s.updateChannel))))
	s.mux.HandleFunc("DELETE /api/v1/channels/{id}", s.handle(adminOnly(writeOnly(s.removeChannel))))
	s.mux.HandleFunc("POST /api/v1/channels/{id}/sync", s.handle(adminOnly(writeOnly(s.syncChannel))))
}

// listChannels lists the connected channels: none in the demo.
func (s *Server) listChannels(c *plugin.Call) (any, error) {
	out := []channelView{}
	if c.Guest || s.opts.Channels == nil {
		return out, nil
	}
	list, err := s.opts.Channels.Channels()
	if err != nil {
		return nil, err
	}
	for _, ch := range list {
		out = append(out, s.viewOf(ch, c.Actor.IsAdmin()))
	}
	return out, nil
}

// channelOptions are the pricing groups and models a key on a channel may
// use. Models is null where the channel limits keys by group only.
func (s *Server) channelOptions(c *plugin.Call) (any, error) {
	if c.Guest || s.opts.Channels == nil {
		return nil, plugin.Errorf(http.StatusNotFound, "not_found", "not found")
	}
	ch, err := s.opts.Channels.Channel(c.PathValue("id"))
	if err != nil {
		return nil, err
	}
	return s.opts.Channels.Options(c.Context(), ch)
}

func (s *Server) addChannel(c *plugin.Call) (any, error) {
	var in struct {
		Kind    string `json:"kind"`
		Name    string `json:"name"`
		BaseURL string `json:"base_url"`
		Token   string `json:"token"`
	}
	if err := c.DecodeJSON(&in); err != nil {
		return nil, err
	}
	if in.Kind != channel.KindNewAPI {
		return nil, plugin.Errorf(http.StatusBadRequest, "invalid_kind", "add New API with a token; sub2api is authorized instead")
	}
	ch, err := s.opts.Channels.AddNewAPI(c.Context(), in.Name, in.BaseURL, in.Token, c.Actor.Name)
	if err != nil {
		return nil, err
	}
	s.syncSoon(ch.ID)
	return s.viewOf(ch, true), nil
}

// channelCallbackPath is where sub2api sends an approval back.
const channelCallbackPath = "/api/v1/channels/callback"

// channelRedirect is the address sub2api sends the approval to: where this
// console is open now, so a framed console gets it back inside Modelflare.
func (s *Server) channelRedirect(r *http.Request) string {
	f := s.frame(r)
	base := s.instanceURL(r)
	if f.Framed || f.Identity != nil {
		base = requestScheme(r) + "://" + requestHost(r)
	}
	return base + f.Mount + channelCallbackPath
}

func (s *Server) authorizeChannel(c *plugin.Call) (any, error) {
	var in struct {
		Name    string `json:"name"`
		BaseURL string `json:"base_url"`
		// ChannelID renews an existing channel's authorization.
		ChannelID string `json:"channel_id"`
	}
	if err := c.DecodeJSON(&in); err != nil {
		return nil, err
	}
	u, err := s.opts.Channels.StartSub2API(c.Context(), in.Name, in.BaseURL, s.channelRedirect(c.Request), c.Actor.Name, in.ChannelID)
	if err != nil {
		return nil, err
	}
	return map[string]string{"url": u}, nil
}

// channelCallback finishes a sub2api approval and opens the settings page,
// with ?channel=connected or ?channel_error=<code>.
func (s *Server) channelCallback(w http.ResponseWriter, r *http.Request) {
	settings := s.frame(r).Mount + "/settings"
	back := func(key, value string) {
		http.Redirect(w, r, settings+"?"+url.Values{key: {value}}.Encode(), http.StatusSeeOther)
	}
	c, ok := s.call(r)
	if !ok || c.Guest || s.opts.Channels == nil || !c.Actor.IsAdmin() {
		back("channel_error", "signin_required")
		return
	}
	q := r.URL.Query()
	if e := q.Get("error"); e != "" {
		back("channel_error", "access_denied")
		return
	}
	ch, err := s.opts.Channels.FinishSub2API(c.Context(), q.Get("state"), q.Get("code"))
	if err != nil {
		_, code, _, known := channel.Describe(err)
		if !known {
			slog.Error("finishing a sub2api authorization failed", "err", err)
			code = "internal"
		}
		back("channel_error", code)
		return
	}
	s.syncSoon(ch.ID)
	back("channel", "connected")
}

func (s *Server) updateChannel(c *plugin.Call) (any, error) {
	var in struct {
		Name  *string `json:"name"`
		Token *string `json:"token"`
	}
	if err := c.DecodeJSON(&in); err != nil {
		return nil, err
	}
	ch, err := s.opts.Channels.Update(c.Context(), c.PathValue("id"), in.Name, in.Token)
	if err != nil {
		return nil, err
	}
	return s.viewOf(ch, true), nil
}

func (s *Server) removeChannel(c *plugin.Call) (any, error) {
	if err := s.opts.Channels.Remove(c.Context(), c.PathValue("id")); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, nil
}

func (s *Server) syncChannel(c *plugin.Call) (any, error) {
	id := c.PathValue("id")
	ctx, cancel := context.WithTimeout(c.Context(), 2*time.Minute)
	defer cancel()
	if err := s.opts.Channels.Sync(ctx, id, s.reportZone(ctx)); err != nil {
		return nil, err
	}
	ch, err := s.opts.Channels.Channel(id)
	if err != nil {
		return nil, err
	}
	return s.viewOf(ch, true), nil
}

// reportZone is the workspace's report time zone, "" (UTC) when unknown.
func (s *Server) reportZone(ctx context.Context) string {
	_, live := s.current()
	if live == nil {
		return ""
	}
	f, err := live.Features(ctx)
	if err != nil {
		return ""
	}
	return f.ReportTimezone
}

// syncSoon reads a new channel's keys and usage in the background.
func (s *Server) syncSoon(id string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		if err := s.opts.Channels.Sync(ctx, id, s.reportZone(ctx)); err != nil {
			slog.Warn("first sync of a channel failed", "channel", id, "err", err)
		}
	}()
}
