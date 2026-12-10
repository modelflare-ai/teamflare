package channel

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelflare-ai/teamflare/internal/connector"
)

// sub2api (github.com/Wei-Shaw/sub2api) has no access tokens. Its
// management MCP endpoint takes an OAuth authorization instead: the console
// registers itself as a client, an administrator approves it on the
// deployment, and the console calls the user tools (keys, usage, groups)
// through MCP. The deployment's operator must have set MCP_PUBLIC_URL, and
// an authorization lasts 30 days.

// grantLifetime is how long sub2api keeps an authorization.
const grantLifetime = 30 * 24 * time.Hour

// pendingTTL is how long an administrator has to approve.
const pendingTTL = 15 * time.Minute

type oauthServer struct {
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	RegistrationEndpoint  string `json:"registration_endpoint"`
	RevocationEndpoint    string `json:"revocation_endpoint"`
}

func getJSON(ctx context.Context, target string, out any) error {
	data, err := send(ctx, http.MethodGet, target, nil, nil)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

// StartSub2API registers the console with a sub2api deployment and returns
// the page where an administrator approves it. replaces renews an existing
// channel's authorization.
func (m *Manager) StartSub2API(ctx context.Context, name, baseURL, redirectURI, by, replaces string) (string, error) {
	if replaces != "" {
		c, err := m.Channel(replaces)
		if err != nil {
			return "", err
		}
		if c.Kind != KindSub2API {
			return "", refuse("not_sub2api", "only sub2api channels are authorized")
		}
		name, baseURL = c.Name, c.BaseURL
	}
	name, err := validName(name)
	if err != nil {
		return "", err
	}
	base, err := normalizeBaseURL(baseURL)
	if err != nil {
		return "", err
	}
	if u, err := url.Parse(redirectURI); err != nil || (u.Scheme != "https" && !loopback(u.Hostname())) {
		return "", refuse("sub2api_needs_https", "sub2api sends approvals only to an https address; open this console over https")
	}
	var meta oauthServer
	var resource struct {
		Resource string `json:"resource"`
	}
	if err := getJSON(ctx, base+"/.well-known/oauth-authorization-server", &meta); err != nil || meta.AuthorizationEndpoint == "" {
		return "", refuse("sub2api_mcp_off", "this sub2api does not offer management access; its operator must set MCP_PUBLIC_URL")
	}
	if err := getJSON(ctx, base+"/.well-known/oauth-protected-resource", &resource); err != nil || resource.Resource == "" {
		return "", refuse("sub2api_mcp_off", "this sub2api does not offer management access; its operator must set MCP_PUBLIC_URL")
	}
	var client struct {
		ClientID string `json:"client_id"`
	}
	data, err := send(ctx, http.MethodPost, meta.RegistrationEndpoint, nil, map[string]any{
		"client_name":                "Teamflare",
		"redirect_uris":              []string{redirectURI},
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(data, &client); err != nil || client.ClientID == "" {
		return "", refuse("channel_unreadable", "sub2api did not register the console")
	}
	p := Pending{
		State: randomHex(16), Verifier: randomHex(32), Name: name, BaseURL: base, ClientID: client.ClientID,
		TokenURL: meta.TokenEndpoint, RevokeURL: meta.RevocationEndpoint, Resource: resource.Resource,
		RedirectURI: redirectURI, By: by, Replaces: replaces, Expires: m.now().Add(pendingTTL).Unix(),
	}
	if _, err := m.update(func(d *Data) error {
		now := m.now().Unix()
		d.Pending = slices.DeleteFunc(d.Pending, func(x Pending) bool { return x.Expires < now })
		d.Pending = append(d.Pending, p)
		return nil
	}); err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(p.Verifier))
	q := url.Values{
		"response_type": {"code"}, "client_id": {p.ClientID}, "redirect_uri": {redirectURI}, "scope": {"mcp"},
		"state": {p.State}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"}, "resource": {p.Resource},
	}
	sep := "?"
	if strings.Contains(meta.AuthorizationEndpoint, "?") {
		sep = "&"
	}
	return meta.AuthorizationEndpoint + sep + q.Encode(), nil
}

func loopback(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

type tokenAnswer struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Error        string `json:"error"`
	Description  string `json:"error_description"`
}

func postForm(ctx context.Context, target string, form url.Values) (tokenAnswer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(form.Encode()))
	if err != nil {
		return tokenAnswer{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", connector.UserAgent)
	resp, err := connector.HTTPClient().Do(req)
	if err != nil {
		return tokenAnswer{}, refuse("channel_unreachable", "cannot reach the channel: %v", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return tokenAnswer{}, err
	}
	var t tokenAnswer
	_ = json.Unmarshal(data, &t)
	if resp.StatusCode >= 300 || t.AccessToken == "" {
		if t.Error == "invalid_grant" {
			return t, ErrReauthorize
		}
		msg := t.Description
		if msg == "" {
			msg = t.Error
		}
		return t, &remoteError{Status: resp.StatusCode, Message: msg}
	}
	return t, nil
}

// FinishSub2API completes an approval: it trades the code for tokens and
// adds the channel, or renews the one it replaces.
func (m *Manager) FinishSub2API(ctx context.Context, state, code string) (Channel, error) {
	var p Pending
	if _, err := m.update(func(d *Data) error {
		for i, x := range d.Pending {
			if x.State == state && state != "" {
				p = x
				d.Pending = slices.Delete(d.Pending, i, i+1)
				return nil
			}
		}
		return nil
	}); err != nil {
		return Channel{}, err
	}
	if p.State == "" || p.Expires < m.now().Unix() {
		return Channel{}, refuse("authorization_expired", "this approval expired; start again from the console")
	}
	t, err := postForm(ctx, p.TokenURL, url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {p.RedirectURI},
		"client_id": {p.ClientID}, "code_verifier": {p.Verifier}, "resource": {p.Resource},
	})
	if err != nil {
		return Channel{}, err
	}
	now := m.now()
	auth := &OAuth{
		ClientID: p.ClientID, TokenURL: p.TokenURL, RevokeURL: p.RevokeURL, Resource: p.Resource,
		RefreshToken: t.RefreshToken, AccessToken: t.AccessToken, AccessExpiry: now.Unix() + t.ExpiresIn,
		GrantExpiry: now.Add(grantLifetime).Unix(),
	}
	if auth.RefreshToken == "" {
		return Channel{}, refuse("channel_unreadable", "sub2api gave no refresh token")
	}
	var c Channel
	var old *OAuth
	_, err = m.update(func(d *Data) error {
		if p.Replaces != "" {
			for i := range d.Channels {
				if d.Channels[i].ID == p.Replaces {
					old = d.Channels[i].OAuth
					d.Channels[i].OAuth = auth
					d.Channels[i].Health.Error = ""
					c = d.Channels[i]
					return nil
				}
			}
			return ErrNotFound
		}
		c = Channel{ID: newChannelID(), Kind: KindSub2API, Name: p.Name, BaseURL: p.BaseURL, OAuth: auth, CreatedAt: now.UTC(), CreatedBy: p.By}
		d.Channels = append(d.Channels, c)
		return nil
	})
	if err != nil {
		return Channel{}, err
	}
	if old != nil {
		revokeOAuth(ctx, old)
	}
	_, _ = m.check(ctx, c)
	return m.Channel(c.ID)
}

// revokeOAuth tells sub2api an authorization is no longer used.
func revokeOAuth(ctx context.Context, a *OAuth) {
	if a.RevokeURL == "" || a.RefreshToken == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, _ = postForm(ctx, a.RevokeURL, url.Values{"token": {a.RefreshToken}, "client_id": {a.ClientID}, "token_type_hint": {"refresh_token"}})
}

// accessToken returns a current access token, refreshing it when it is
// about to expire. sub2api replaces the refresh token on every use, so one
// refresh per channel runs at a time and the new one is saved at once.
func (m *Manager) accessToken(ctx context.Context, id string) (string, string, error) {
	m.mu.Lock()
	mu := m.tokenMu[id]
	if mu == nil {
		mu = &sync.Mutex{}
		m.tokenMu[id] = mu
	}
	m.mu.Unlock()
	mu.Lock()
	defer mu.Unlock()
	c, err := m.Channel(id)
	if err != nil {
		return "", "", err
	}
	a := c.OAuth
	if a == nil || a.RefreshToken == "" {
		return "", "", ErrReauthorize
	}
	now := m.now().Unix()
	if a.AccessToken != "" && a.AccessExpiry > now+30 {
		return a.AccessToken, a.Resource, nil
	}
	if a.GrantExpiry > 0 && a.GrantExpiry <= now {
		return "", "", ErrReauthorize
	}
	t, err := postForm(ctx, a.TokenURL, url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {a.RefreshToken}, "client_id": {a.ClientID}, "resource": {a.Resource},
	})
	if err != nil {
		if errors.Is(err, ErrReauthorize) {
			m.remember(id, func(h *Health) { h.Error = "reauthorize" })
		}
		return "", "", err
	}
	_, err = m.update(func(d *Data) error {
		for i := range d.Channels {
			if d.Channels[i].ID == id && d.Channels[i].OAuth != nil {
				o := d.Channels[i].OAuth
				o.AccessToken, o.AccessExpiry = t.AccessToken, now+t.ExpiresIn
				if t.RefreshToken != "" {
					o.RefreshToken = t.RefreshToken
				}
			}
		}
		return nil
	})
	return t.AccessToken, a.Resource, err
}

// sub2API calls one deployment's management MCP tools.
type sub2API struct {
	m       *Manager
	channel string
	base    string
}

// tool calls an MCP tool and decodes the data of the API answer it wraps.
func (c *sub2API) tool(ctx context.Context, name string, args map[string]any, out any) error {
	token, resource, err := c.m.accessToken(ctx, c.channel)
	if err != nil {
		return err
	}
	if args == nil {
		args = map[string]any{}
	}
	header := http.Header{
		"Authorization":        {"Bearer " + token},
		"Accept":               {"application/json, text/event-stream"},
		"Mcp-Protocol-Version": {"2025-06-18"},
	}
	data, err := send(ctx, http.MethodPost, resource, header, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args},
	})
	if err != nil {
		if re, ok := err.(*remoteError); ok && re.Status == http.StatusUnauthorized {
			c.m.remember(c.channel, func(h *Health) { h.Error = "reauthorize" })
			return ErrReauthorize
		}
		return err
	}
	data = sseData(data)
	var rpc struct {
		Result *struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(data, &rpc); err != nil {
		return refuse("channel_unreadable", "sub2api answered in a way the console does not read")
	}
	if rpc.Error != nil {
		return &remoteError{Status: http.StatusOK, Message: rpc.Error.Message}
	}
	if rpc.Result == nil || len(rpc.Result.Content) == 0 {
		return refuse("channel_unreadable", "sub2api answered without a result")
	}
	text := rpc.Result.Content[0].Text
	var wrapped struct {
		HTTPStatus int `json:"http_status"`
		Result     struct {
			Code    int             `json:"code"`
			Message string          `json:"message"`
			Data    json.RawMessage `json:"data"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(text), &wrapped); err != nil {
		// A tool refused before reaching the API, such as a read-only grant.
		if strings.Contains(text, "not allowed") {
			return refuse("sub2api_read_only", "the authorization is read-only; authorize again and leave read-only off")
		}
		return &remoteError{Status: http.StatusOK, Message: text}
	}
	if rpc.Result.IsError || wrapped.HTTPStatus >= 300 || wrapped.Result.Code != 0 {
		msg := wrapped.Result.Message
		if msg == "" {
			msg = fmt.Sprintf("sub2api answered HTTP %d", wrapped.HTTPStatus)
		}
		return &remoteError{Status: wrapped.HTTPStatus, Message: msg}
	}
	if out == nil || len(wrapped.Result.Data) == 0 {
		return nil
	}
	return json.Unmarshal(wrapped.Result.Data, out)
}

// sseData takes the JSON out of a one-event stream, for a server that
// streams even when asked for JSON.
func sseData(data []byte) []byte {
	s := strings.TrimSpace(string(data))
	if strings.HasPrefix(s, "{") {
		return data
	}
	for _, line := range strings.Split(s, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "data:"); ok {
			return []byte(strings.TrimSpace(rest))
		}
	}
	return data
}

func (c *sub2API) account(ctx context.Context) (Account, error) {
	var u struct {
		Email    string  `json:"email"`
		Username string  `json:"username"`
		Balance  float64 `json:"balance"`
	}
	if err := c.tool(ctx, "user_get_profile", nil, &u); err != nil {
		return Account{}, err
	}
	name := u.Username
	if name == "" {
		name = u.Email
	}
	return Account{Name: name, BalanceUSD: u.Balance}, nil
}

func (c *sub2API) groups(ctx context.Context) ([]Group, error) {
	var list []struct {
		ID             int64   `json:"id"`
		Name           string  `json:"name"`
		Description    string  `json:"description"`
		Platform       string  `json:"platform"`
		RateMultiplier float64 `json:"rate_multiplier"`
	}
	if err := c.tool(ctx, "user_list_groups", nil, &list); err != nil {
		return nil, err
	}
	out := make([]Group, 0, len(list))
	for _, g := range list {
		label := g.Name
		if g.Platform != "" {
			label += " · " + g.Platform
		}
		out = append(out, Group{ID: strconv.FormatInt(g.ID, 10), Label: label, Description: g.Description, Ratio: g.RateMultiplier})
	}
	return out, nil
}

// models is nil: sub2api limits a key by its group, not by model.
func (c *sub2API) models(context.Context) ([]string, error) { return nil, nil }

type s2Key struct {
	ID        int64  `json:"id"`
	Key       string `json:"key"`
	Name      string `json:"name"`
	GroupID   *int64 `json:"group_id"`
	GroupInfo *struct {
		Name string `json:"name"`
	} `json:"group"`
	Status      string     `json:"status"`
	IPWhitelist []string   `json:"ip_whitelist"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	Quota       float64    `json:"quota"`
	QuotaUsed   float64    `json:"quota_used"`
	ExpiresAt   *time.Time `json:"expires_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

func keyOfS2(k s2Key) Key {
	out := Key{Remote: k.ID, RemoteKey: RemoteKey{
		Name: k.Name, CreatedAt: k.CreatedAt.UTC(), LastUsedAt: k.LastUsedAt, SpendUSD: k.QuotaUsed,
		ExpiresAt: k.ExpiresAt, AllowedIPs: k.IPWhitelist,
	}}
	switch k.Status {
	case "active":
		out.Status = "active"
	case "quota_exhausted":
		out.Status = "exhausted"
	case "expired":
		out.Status = "expired"
	default:
		out.Status = "disabled"
	}
	if k.Quota > 0 {
		out.LimitUSD = floatPtr(k.Quota)
	}
	if k.GroupID != nil {
		out.Group = strconv.FormatInt(*k.GroupID, 10)
		out.GroupLabel = out.Group
	}
	if k.GroupInfo != nil && k.GroupInfo.Name != "" {
		out.GroupLabel = k.GroupInfo.Name
	}
	if k.Key != "" {
		out.Masked = mask(k.Key)
	}
	return out
}

// mask shows the start and end of a secret.
func mask(secret string) string {
	if len(secret) <= 12 {
		return strings.Repeat("*", len(secret))
	}
	return secret[:6] + "…" + secret[len(secret)-4:]
}

func (c *sub2API) keys(ctx context.Context) ([]Key, error) {
	var out []Key
	for page := 1; page <= 20; page++ {
		var p struct {
			Items []s2Key `json:"items"`
			Total int     `json:"total"`
		}
		if err := c.tool(ctx, "user_list_api_keys", map[string]any{"query": map[string]any{"page": page, "page_size": 100}}, &p); err != nil {
			return nil, err
		}
		for _, k := range p.Items {
			out = append(out, keyOfS2(k))
		}
		if len(p.Items) < 100 || len(out) >= p.Total {
			break
		}
	}
	return out, nil
}

func (c *sub2API) key(ctx context.Context, id int64) (Key, error) {
	var k s2Key
	if err := c.tool(ctx, "user_get_api_key", map[string]any{"id": id}, &k); err != nil {
		return Key{}, err
	}
	return keyOfS2(k), nil
}

func s2Body(in KeyChange, creating bool) (map[string]any, error) {
	body := map[string]any{}
	if in.Name != nil {
		body["name"] = *in.Name
	}
	if in.Group != nil && *in.Group != "" {
		id, err := strconv.ParseInt(*in.Group, 10, 64)
		if err != nil {
			return nil, refuse("invalid_group", "choose one of the channel's groups")
		}
		body["group_id"] = id
	}
	if in.LimitUSD != nil {
		body["quota"] = max(*in.LimitUSD, 0)
	}
	if in.AllowedIPs != nil {
		body["ip_whitelist"] = *in.AllowedIPs
	}
	if in.Models != nil && len(*in.Models) > 0 {
		return nil, refuse("models_by_group", "sub2api limits a key by its group, not by model")
	}
	if !creating {
		if in.Enabled != nil {
			body["status"] = map[bool]string{true: "active", false: "inactive"}[*in.Enabled]
		}
		if in.ExpiresAt != nil {
			body["expires_at"] = ""
			if *in.ExpiresAt > 0 {
				body["expires_at"] = unix(*in.ExpiresAt).Format(time.RFC3339)
			}
		}
	}
	return body, nil
}

func (c *sub2API) create(ctx context.Context, in KeyChange) (Key, string, error) {
	body, err := s2Body(in, true)
	if err != nil {
		return Key{}, "", err
	}
	var k s2Key
	if err := c.tool(ctx, "user_create_api_key", map[string]any{"body": body, "idempotency_key": "teamflare-" + randomHex(12)}, &k); err != nil {
		return Key{}, "", err
	}
	secret := k.Key
	// Expiry and status go in a second call: creating takes whole days.
	rest := KeyChange{ExpiresAt: in.ExpiresAt, Enabled: in.Enabled}
	if (in.ExpiresAt != nil && *in.ExpiresAt > 0) || (in.Enabled != nil && !*in.Enabled) {
		changed, err := c.change(ctx, k.ID, rest)
		if err != nil {
			return Key{}, "", err
		}
		changed.Masked = mask(secret)
		return changed, secret, nil
	}
	return keyOfS2(k), secret, nil
}

func (c *sub2API) change(ctx context.Context, id int64, in KeyChange) (Key, error) {
	body, err := s2Body(in, false)
	if err != nil {
		return Key{}, err
	}
	if len(body) == 0 {
		return c.key(ctx, id)
	}
	var k s2Key
	if err := c.tool(ctx, "user_update_api_key", map[string]any{"id": id, "body": body}, &k); err != nil {
		return Key{}, err
	}
	return keyOfS2(k), nil
}

func (c *sub2API) remove(ctx context.Context, id int64) error {
	return c.tool(ctx, "user_delete_api_key", map[string]any{"id": id}, nil)
}

func (c *sub2API) reveal(context.Context, int64) (string, error) { return "", errNoReveal }

type s2Usage struct {
	ID                  int64     `json:"id"`
	APIKeyID            int64     `json:"api_key_id"`
	Model               string    `json:"model"`
	InputTokens         int64     `json:"input_tokens"`
	OutputTokens        int64     `json:"output_tokens"`
	CacheCreationTokens int64     `json:"cache_creation_tokens"`
	CacheReadTokens     int64     `json:"cache_read_tokens"`
	ActualCost          float64   `json:"actual_cost"`
	DurationMs          *int      `json:"duration_ms"`
	CreatedAt           time.Time `json:"created_at"`
}

// usage reads records newer than cursor.ID, newest first, back to the day
// of the cursor (UTC). The first sync starts 30 days back.
func (c *sub2API) usage(ctx context.Context, cursor Cursor, pages int) ([]Record, Cursor, error) {
	from := unix(cursor.Time)
	if cursor.Time == 0 {
		from = time.Now().AddDate(0, 0, -backfillDays)
	}
	q := map[string]any{
		"start_date": from.UTC().Format(time.DateOnly), "end_date": time.Now().UTC().Format(time.DateOnly),
		"timezone": "UTC", "page_size": 100,
	}
	var out []Record
	next := cursor
	for page := 1; pages > 0; page++ {
		q["page"] = page
		var p struct {
			Items []s2Usage `json:"items"`
		}
		if err := c.tool(ctx, "user_list_usage", map[string]any{"query": q}, &p); err != nil {
			// Nothing is kept, so the next sync reads the same records again.
			return nil, cursor, err
		}
		pages--
		done := len(p.Items) < 100
		for _, u := range p.Items {
			if u.ID <= cursor.ID {
				done = true
				continue
			}
			if u.ID > next.ID {
				next = Cursor{ID: u.ID, Time: u.CreatedAt.Unix()}
			}
			r := Record{
				ID: strconv.FormatInt(u.ID, 10), Time: u.CreatedAt.Unix(), Key: u.APIKeyID, Model: u.Model,
				Input: u.InputTokens, Output: u.OutputTokens, CacheRead: u.CacheReadTokens,
				CacheWrite: u.CacheCreationTokens, CostUSD: u.ActualCost,
			}
			if u.DurationMs != nil {
				r.LatencyMs = *u.DurationMs
			}
			out = append(out, r)
		}
		if done {
			break
		}
	}
	return out, next, nil
}
