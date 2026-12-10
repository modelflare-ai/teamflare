// Package channel connects a company's own New API or sub2api deployment to
// its console as a self-built channel. Modelflare stays the default: a
// self-built channel only adds a place keys can be made on. The console
// creates, limits and revokes keys there for members, and reads back what
// they spent, so the same pages show them. Requests on those keys go
// straight to the company's deployment and never pass Modelflare, so
// redaction, usage labels and the other gateway features do not apply.
//
// Paying stays on Modelflare: the console shows a channel's balance and
// nothing more.
package channel

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelflare-ai/teamflare/internal/secret"
	"github.com/modelflare-ai/teamflare/internal/store"
)

// Kinds of self-built channel.
const (
	KindNewAPI  = "newapi"
	KindSub2API = "sub2api"
)

// Channel is one connected deployment. Its credentials never leave the
// console: Token is a New API access token, OAuth a sub2api authorization.
type Channel struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Name      string    `json:"name"`
	BaseURL   string    `json:"base_url"`
	Token     string    `json:"token,omitempty"`
	OAuth     *OAuth    `json:"oauth,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	CreatedBy string    `json:"created_by"`
	Health    Health    `json:"health"`
}

// OAuth is a sub2api authorization. Access tokens last minutes; the
// refresh token is replaced each time it is used, until GrantExpiry, after
// which an administrator authorizes again.
type OAuth struct {
	ClientID     string `json:"client_id"`
	TokenURL     string `json:"token_url"`
	RevokeURL    string `json:"revoke_url,omitempty"`
	Resource     string `json:"resource"`
	RefreshToken string `json:"refresh_token"`
	AccessToken  string `json:"access_token,omitempty"`
	AccessExpiry int64  `json:"access_expiry,omitempty"`
	GrantExpiry  int64  `json:"grant_expiry"`
}

// Health is what the console last learned about a channel.
type Health struct {
	Account    string   `json:"account,omitempty"`
	BalanceUSD *float64 `json:"balance_usd,omitempty"`
	// QuotaPerUnit is how many New API quota units make a dollar.
	QuotaPerUnit float64    `json:"quota_per_unit,omitempty"`
	Error        string     `json:"error,omitempty"`
	CheckedAt    *time.Time `json:"checked_at,omitempty"`
	SyncedAt     *time.Time `json:"synced_at,omitempty"`
}

// Key is a key the console made on a channel, for a member, with what the
// channel last said about it. Gone keys are kept a few days so usage synced
// late is still theirs.
type Key struct {
	ID       string `json:"id"`
	Channel  string `json:"channel"`
	Remote   int64  `json:"remote"`
	MemberID string `json:"member_id"`
	// Secret is kept for sub2api, which shows a key only when it is made.
	Secret string `json:"secret,omitempty"`
	RemoteKey
	// PausedForMember is set when the console turned the key off because
	// its member was disabled, so enabling the member turns it back on.
	PausedForMember bool       `json:"paused_for_member,omitempty"`
	GoneAt          *time.Time `json:"gone_at,omitempty"`
}

// Data is what channels.enc keeps.
type Data struct {
	Channels []Channel `json:"channels"`
	Keys     []Key     `json:"keys"`
	Pending  []Pending `json:"pending,omitempty"`
}

// Pending is a sub2api authorization an administrator has started.
type Pending struct {
	State       string `json:"state"`
	Verifier    string `json:"verifier"`
	Name        string `json:"name"`
	BaseURL     string `json:"base_url"`
	ClientID    string `json:"client_id"`
	TokenURL    string `json:"token_url"`
	RevokeURL   string `json:"revoke_url,omitempty"`
	Resource    string `json:"resource"`
	RedirectURI string `json:"redirect_uri"`
	By          string `json:"by"`
	// Replaces is the channel an authorization renews, "" for a new one.
	Replaces string `json:"replaces,omitempty"`
	Expires  int64  `json:"expires"`
}

// Errors the console shows as such.
var (
	ErrNotFound    = errors.New("channel not found")
	ErrReauthorize = errors.New("the channel's authorization expired; authorize it again")
)

// Error is a refusal with a code the console translates.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

func refuse(code, format string, args ...any) error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Manager keeps a workspace's channels and the keys made on them.
type Manager struct {
	file  *store.Sealed[Data]
	usage *store.Sealed[UsageData]

	mu        sync.Mutex
	data      *Data
	usageData *UsageData
	tokenMu   map[string]*sync.Mutex
	syncMu    sync.Mutex
	now       func() time.Time
}

// NewManager keeps its data in dir: channels.enc for channels and keys,
// channel-usage.enc for the usage read back from them.
func NewManager(dir string, keys *secret.Keys) *Manager {
	return &Manager{
		file:    store.NewSealed[Data](dir, "channels.enc", keys),
		usage:   store.NewSealed[UsageData](dir, "channel-usage.enc", keys),
		tokenMu: map[string]*sync.Mutex{},
		now:     time.Now,
	}
}

// load returns the data, read from disk once.
func (m *Manager) load() (Data, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.data == nil {
		d, err := m.file.Load()
		if err != nil {
			return Data{}, err
		}
		m.data = &d
	}
	return clone(*m.data), nil
}

func clone(d Data) Data {
	d.Channels = slices.Clone(d.Channels)
	d.Keys = slices.Clone(d.Keys)
	d.Pending = slices.Clone(d.Pending)
	return d
}

// update changes the data on disk and in memory together.
func (m *Manager) update(fn func(d *Data) error) (Data, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, err := m.file.Update(fn)
	if err != nil {
		return Data{}, err
	}
	m.data = &d
	return clone(d), nil
}

// Channels lists the connected channels, oldest first.
func (m *Manager) Channels() ([]Channel, error) {
	d, err := m.load()
	return d.Channels, err
}

// Any reports whether a channel is connected. Unreadable data counts as
// none, so a broken file never hides Modelflare.
func (m *Manager) Any() bool {
	d, err := m.load()
	return err == nil && len(d.Channels) > 0
}

// Channel returns one channel.
func (m *Manager) Channel(id string) (Channel, error) {
	d, err := m.load()
	if err != nil {
		return Channel{}, err
	}
	for _, c := range d.Channels {
		if c.ID == id {
			return c, nil
		}
	}
	return Channel{}, ErrNotFound
}

// Keys lists the live keys made on channels.
func (m *Manager) Keys() ([]Key, error) {
	d, err := m.load()
	if err != nil {
		return nil, err
	}
	out := d.Keys[:0:0]
	for _, k := range d.Keys {
		if k.GoneAt == nil {
			out = append(out, k)
		}
	}
	return out, nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func newChannelID() string { return "ch" + randomHex(4) }

// KeyID is the console's ID of a key made on a channel.
func KeyID(channel string, remote int64) string {
	return channel + "-" + strconv.FormatInt(remote, 10)
}

// IsKeyID reports whether id names a key on a self-built channel rather
// than a Modelflare key, whose IDs are numbers.
func IsKeyID(id string) bool {
	return strings.HasPrefix(id, "ch") && strings.Contains(id, "-")
}

// normalizeBaseURL checks a deployment's address: http or https, no query,
// no trailing slash. "/v1" and the console's own paths are trimmed, since
// people paste whatever they use in their tools.
func normalizeBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", refuse("invalid_base_url", "enter the deployment's address, such as https://api.example.com")
	}
	u.RawQuery, u.Fragment = "", ""
	p := strings.TrimRight(u.Path, "/")
	for _, suffix := range []string{"/v1", "/api", "/console", "/dashboard"} {
		p = strings.TrimSuffix(p, suffix)
	}
	u.Path = p
	return strings.TrimRight(u.String(), "/"), nil
}

func validName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 40 {
		return "", refuse("invalid_name", "name the channel in 1 to 40 characters")
	}
	return name, nil
}

// clientFor talks to a channel.
func (m *Manager) clientFor(c Channel) client {
	if c.Kind == KindSub2API {
		return &sub2API{m: m, channel: c.ID, base: c.BaseURL}
	}
	return &newAPI{base: c.BaseURL, token: c.Token, qpu: c.Health.QuotaPerUnit}
}

// remember saves what a check learned, or the error it hit.
func (m *Manager) remember(id string, fn func(h *Health)) {
	_, _ = m.update(func(d *Data) error {
		for i := range d.Channels {
			if d.Channels[i].ID == id {
				fn(&d.Channels[i].Health)
			}
		}
		return nil
	})
}

// check reads a channel's account and balance.
func (m *Manager) check(ctx context.Context, c Channel) (Account, error) {
	acct, err := m.clientFor(c).account(ctx)
	now := m.now().UTC()
	m.remember(c.ID, func(h *Health) {
		h.CheckedAt = &now
		if err != nil {
			h.Error = errorText(err)
			return
		}
		h.Error = ""
		h.Account = acct.Name
		h.BalanceUSD = &acct.BalanceUSD
		if acct.QuotaPerUnit > 0 {
			h.QuotaPerUnit = acct.QuotaPerUnit
		}
	})
	return acct, err
}

func errorText(err error) string {
	if errors.Is(err, ErrReauthorize) {
		return "reauthorize"
	}
	s := err.Error()
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

// AddNewAPI connects a New API deployment with an access token, after
// checking that the token works.
func (m *Manager) AddNewAPI(ctx context.Context, name, baseURL, token, by string) (Channel, error) {
	name, err := validName(name)
	if err != nil {
		return Channel{}, err
	}
	base, err := normalizeBaseURL(baseURL)
	if err != nil {
		return Channel{}, err
	}
	token = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(token), "Bearer "))
	if !strings.HasPrefix(token, "nap_") {
		return Channel{}, refuse("newapi_token_format",
			"use an access token from New API's personal settings; it starts with nap_ (New API releases since late September 2026)")
	}
	c := Channel{ID: newChannelID(), Kind: KindNewAPI, Name: name, BaseURL: base, Token: token, CreatedAt: m.now().UTC(), CreatedBy: by}
	acct, err := m.clientFor(c).account(ctx)
	if err != nil {
		return Channel{}, err
	}
	now := m.now().UTC()
	c.Health = Health{Account: acct.Name, BalanceUSD: &acct.BalanceUSD, QuotaPerUnit: acct.QuotaPerUnit, CheckedAt: &now}
	_, err = m.update(func(d *Data) error {
		d.Channels = append(d.Channels, c)
		return nil
	})
	return c, err
}

// Update renames a channel or replaces its New API token.
func (m *Manager) Update(ctx context.Context, id string, name, token *string) (Channel, error) {
	c, err := m.Channel(id)
	if err != nil {
		return Channel{}, err
	}
	if name != nil {
		if c.Name, err = validName(*name); err != nil {
			return Channel{}, err
		}
	}
	if token != nil {
		if c.Kind != KindNewAPI {
			return Channel{}, refuse("token_not_used", "sub2api channels are authorized, not given a token")
		}
		t := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(*token), "Bearer "))
		if !strings.HasPrefix(t, "nap_") {
			return Channel{}, refuse("newapi_token_format", "use an access token from New API's personal settings; it starts with nap_")
		}
		c.Token = t
		if _, err := m.clientFor(c).account(ctx); err != nil {
			return Channel{}, err
		}
		c.Health.Error = ""
	}
	_, err = m.update(func(d *Data) error {
		for i := range d.Channels {
			if d.Channels[i].ID == id {
				d.Channels[i].Name, d.Channels[i].Token, d.Channels[i].Health.Error = c.Name, c.Token, c.Health.Error
				return nil
			}
		}
		return ErrNotFound
	})
	return c, err
}

// Remove disconnects a channel. The keys made on it stay on the
// deployment and keep working; the console stops managing them.
func (m *Manager) Remove(ctx context.Context, id string) error {
	c, err := m.Channel(id)
	if err != nil {
		return err
	}
	if c.Kind == KindSub2API && c.OAuth != nil {
		revokeOAuth(ctx, c.OAuth)
	}
	if _, err := m.update(func(d *Data) error {
		d.Channels = slices.DeleteFunc(d.Channels, func(x Channel) bool { return x.ID == id })
		d.Keys = slices.DeleteFunc(d.Keys, func(k Key) bool { return k.Channel == id })
		return nil
	}); err != nil {
		return err
	}
	return m.forgetUsage(id)
}

// KeyCount is how many live keys the console made on a channel.
func (m *Manager) KeyCount(id string) int {
	keys, _ := m.Keys()
	n := 0
	for _, k := range keys {
		if k.Channel == id {
			n++
		}
	}
	return n
}

// Describe explains an error from a channel for the console: an HTTP
// status, a code it translates and a message. ok is false for errors that
// are not the channel's.
func Describe(err error) (status int, code, message string, ok bool) {
	var e *Error
	var re *remoteError
	switch {
	case errors.As(err, &e):
		if e.Code == "channel_unreachable" {
			return 502, e.Code, e.Message, true
		}
		return 400, e.Code, e.Message, true
	case errors.Is(err, ErrReauthorize):
		return 409, "channel_reauthorize", err.Error(), true
	case errors.As(err, &re):
		return 502, "channel_error", "the channel answered: " + re.Error(), true
	case errors.Is(err, ErrNotFound):
		return 404, "not_found", "not found", true
	}
	return 0, "", "", false
}
