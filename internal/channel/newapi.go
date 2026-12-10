package channel

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// newAPI talks to New API (github.com/QuantumNous/new-api) with a scoped
// access token: profile, API keys (read, write, reveal) and usage, read.
// Amounts there are quota units; qpu of them make a dollar.
type newAPI struct {
	base  string
	token string
	qpu   float64
}

// New API key statuses.
const (
	naEnabled   = 1
	naDisabled  = 2
	naExpired   = 3
	naExhausted = 4
)

func (c *newAPI) call(ctx context.Context, method, path string, q url.Values, body any, out any) error {
	target := c.base + path
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	data, err := send(ctx, method, target, http.Header{"Authorization": {"Bearer " + c.token}}, body)
	if err != nil {
		if re, ok := err.(*remoteError); ok && (re.Status == http.StatusUnauthorized || re.Status == http.StatusForbidden) {
			return refuse("channel_token_rejected", "New API refused the access token (%s); check that it is valid and has the API keys, usage and profile permissions", re.Error())
		}
		return err
	}
	var env struct {
		Success bool            `json:"success"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return refuse("channel_unreadable", "the address does not answer like New API")
	}
	if !env.Success {
		msg := env.Message
		if msg == "" {
			msg = "New API refused the request"
		}
		return &remoteError{Status: http.StatusOK, Message: msg}
	}
	if out == nil || len(env.Data) == 0 {
		return nil
	}
	return json.Unmarshal(env.Data, out)
}

// quotaPerUnit reads how many quota units make a dollar, 500000 unless the
// deployment changed it.
func (c *newAPI) quotaPerUnit(ctx context.Context) float64 {
	if c.qpu > 0 {
		return c.qpu
	}
	var status struct {
		QuotaPerUnit float64 `json:"quota_per_unit"`
	}
	if err := c.call(ctx, http.MethodGet, "/api/status", nil, nil, &status); err == nil && status.QuotaPerUnit > 0 {
		c.qpu = status.QuotaPerUnit
	} else {
		c.qpu = 500000
	}
	return c.qpu
}

func (c *newAPI) usd(quota int64) float64 {
	return math.Round(float64(quota)/c.qpu*1e6) / 1e6
}

func (c *newAPI) account(ctx context.Context) (Account, error) {
	qpu := c.quotaPerUnit(ctx)
	var u struct {
		Username    string `json:"username"`
		DisplayName string `json:"display_name"`
		Quota       int64  `json:"quota"`
	}
	if err := c.call(ctx, http.MethodGet, "/api/user/self", nil, nil, &u); err != nil {
		return Account{}, err
	}
	name := u.Username
	if u.DisplayName != "" && u.DisplayName != u.Username {
		name = u.DisplayName + " (" + u.Username + ")"
	}
	return Account{Name: name, BalanceUSD: c.usd(u.Quota), QuotaPerUnit: qpu}, nil
}

func (c *newAPI) groups(ctx context.Context) ([]Group, error) {
	var raw map[string]struct {
		Ratio any    `json:"ratio"`
		Desc  string `json:"desc"`
	}
	if err := c.call(ctx, http.MethodGet, "/api/user/self/groups", nil, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]Group, 0, len(raw))
	for id, g := range raw {
		ratio, _ := g.Ratio.(float64)
		out = append(out, Group{ID: id, Label: id, Description: g.Desc, Ratio: ratio})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (c *newAPI) models(ctx context.Context) ([]string, error) {
	var list []string
	if err := c.call(ctx, http.MethodGet, "/api/user/models", nil, nil, &list); err != nil {
		return nil, err
	}
	slices.Sort(list)
	return slices.Compact(list), nil
}

// naToken is a key as New API sends it, masked.
type naToken struct {
	ID                 int64   `json:"id"`
	Key                string  `json:"key"`
	Status             int     `json:"status"`
	Name               string  `json:"name"`
	CreatedTime        int64   `json:"created_time"`
	AccessedTime       int64   `json:"accessed_time"`
	ExpiredTime        int64   `json:"expired_time"`
	RemainQuota        int64   `json:"remain_quota"`
	UnlimitedQuota     bool    `json:"unlimited_quota"`
	ModelLimitsEnabled bool    `json:"model_limits_enabled"`
	ModelLimits        string  `json:"model_limits"`
	AllowIps           *string `json:"allow_ips"`
	UsedQuota          int64   `json:"used_quota"`
	Group              string  `json:"group"`
}

func (c *newAPI) keyOf(t naToken) Key {
	k := Key{Remote: t.ID, RemoteKey: RemoteKey{
		Name:       t.Name,
		Masked:     t.Key,
		CreatedAt:  unix(t.CreatedTime),
		SpendUSD:   c.usd(t.UsedQuota),
		Group:      t.Group,
		GroupLabel: t.Group,
	}}
	if !strings.HasPrefix(k.Masked, "sk-") && k.Masked != "" {
		k.Masked = "sk-" + k.Masked
	}
	switch t.Status {
	case naEnabled:
		k.Status = "active"
	case naExpired:
		k.Status = "expired"
	case naExhausted:
		k.Status = "exhausted"
	default:
		k.Status = "disabled"
	}
	// accessed_time starts at the creation time.
	if t.AccessedTime > t.CreatedTime {
		k.LastUsedAt = unixPtr(t.AccessedTime)
	}
	if !t.UnlimitedQuota {
		k.LimitUSD = floatPtr(c.usd(t.RemainQuota + t.UsedQuota))
	}
	if t.ExpiredTime > 0 {
		k.ExpiresAt = unixPtr(t.ExpiredTime)
	}
	if t.ModelLimitsEnabled {
		for _, m := range strings.Split(t.ModelLimits, ",") {
			if m = strings.TrimSpace(m); m != "" {
				k.Models = append(k.Models, m)
			}
		}
	}
	if t.AllowIps != nil {
		for _, ip := range strings.FieldsFunc(*t.AllowIps, func(r rune) bool { return r == '\n' || r == ',' || r == ' ' }) {
			k.AllowedIPs = append(k.AllowedIPs, ip)
		}
	}
	return k
}

func (c *newAPI) keys(ctx context.Context) ([]Key, error) {
	c.quotaPerUnit(ctx)
	var out []Key
	for page := 1; page <= 20; page++ {
		var p struct {
			Items []naToken `json:"items"`
			Total int       `json:"total"`
		}
		q := url.Values{"p": {strconv.Itoa(page)}, "size": {"100"}}
		if err := c.call(ctx, http.MethodGet, "/api/token/", q, nil, &p); err != nil {
			return nil, err
		}
		for _, t := range p.Items {
			out = append(out, c.keyOf(t))
		}
		if len(p.Items) < 100 || len(out) >= p.Total {
			break
		}
	}
	return out, nil
}

func (c *newAPI) getToken(ctx context.Context, id int64) (naToken, error) {
	var t naToken
	err := c.call(ctx, http.MethodGet, "/api/token/"+strconv.FormatInt(id, 10), nil, nil, &t)
	return t, err
}

func (c *newAPI) key(ctx context.Context, id int64) (Key, error) {
	c.quotaPerUnit(ctx)
	t, err := c.getToken(ctx, id)
	if err != nil {
		return Key{}, err
	}
	return c.keyOf(t), nil
}

// apply writes a change into a key as New API takes it whole.
func (c *newAPI) apply(t *naToken, in KeyChange) {
	if in.Name != nil {
		t.Name = *in.Name
	}
	if in.LimitUSD != nil {
		if *in.LimitUSD <= 0 {
			t.UnlimitedQuota = true
		} else {
			t.UnlimitedQuota = false
			t.RemainQuota = max(int64(math.Round(*in.LimitUSD*c.qpu))-t.UsedQuota, 0)
		}
	}
	if in.ExpiresAt != nil {
		t.ExpiredTime = -1
		if *in.ExpiresAt > 0 {
			t.ExpiredTime = *in.ExpiresAt
		}
	}
	if in.Models != nil {
		t.ModelLimitsEnabled = len(*in.Models) > 0
		t.ModelLimits = strings.Join(*in.Models, ",")
	}
	if in.AllowedIPs != nil {
		ips := strings.Join(*in.AllowedIPs, "\n")
		t.AllowIps = &ips
	}
	if in.Group != nil {
		t.Group = *in.Group
	}
}

func (c *newAPI) body(t naToken) map[string]any {
	ips := ""
	if t.AllowIps != nil {
		ips = *t.AllowIps
	}
	return map[string]any{
		"id": t.ID, "name": t.Name, "expired_time": t.ExpiredTime, "remain_quota": t.RemainQuota,
		"unlimited_quota": t.UnlimitedQuota, "model_limits_enabled": t.ModelLimitsEnabled,
		"model_limits": t.ModelLimits, "allow_ips": ips, "group": t.Group,
	}
}

// create makes the key under a name nobody else uses, finds it by that
// name (New API does not answer with the key), then gives it its real name.
func (c *newAPI) create(ctx context.Context, in KeyChange) (Key, string, error) {
	c.quotaPerUnit(ctx)
	marker := "teamflare-" + randomHex(6)
	t := naToken{Name: marker, ExpiredTime: -1, UnlimitedQuota: true}
	c.apply(&t, in)
	name := t.Name
	t.Name = marker
	body := c.body(t)
	delete(body, "id")
	if err := c.call(ctx, http.MethodPost, "/api/token/", nil, body, nil); err != nil {
		return Key{}, "", err
	}
	var found naToken
	for page := 1; page <= 3 && found.ID == 0; page++ {
		var p struct {
			Items []naToken `json:"items"`
		}
		q := url.Values{"p": {strconv.Itoa(page)}, "size": {"100"}}
		if err := c.call(ctx, http.MethodGet, "/api/token/", q, nil, &p); err != nil {
			return Key{}, "", err
		}
		for _, x := range p.Items {
			if x.Name == marker {
				found = x
				break
			}
		}
		if len(p.Items) < 100 {
			break
		}
	}
	if found.ID == 0 {
		return Key{}, "", refuse("channel_key_lost", "New API made the key but did not list it; look for %q there", marker)
	}
	found.Name = name
	if err := c.call(ctx, http.MethodPut, "/api/token/", nil, c.body(found), nil); err != nil {
		return Key{}, "", err
	}
	secret, err := c.reveal(ctx, found.ID)
	if err != nil {
		return Key{}, "", err
	}
	if in.Enabled != nil && !*in.Enabled {
		if _, err := c.change(ctx, found.ID, KeyChange{Enabled: in.Enabled}); err != nil {
			return Key{}, "", err
		}
		found.Status = naDisabled
	}
	return c.keyOf(found), secret, nil
}

func (c *newAPI) change(ctx context.Context, id int64, in KeyChange) (Key, error) {
	c.quotaPerUnit(ctx)
	t, err := c.getToken(ctx, id)
	if err != nil {
		return Key{}, err
	}
	fields := in
	fields.Enabled = nil
	if fields != (KeyChange{}) {
		c.apply(&t, fields)
		if err := c.call(ctx, http.MethodPut, "/api/token/", nil, c.body(t), nil); err != nil {
			return Key{}, err
		}
	}
	if in.Enabled != nil {
		status := naDisabled
		if *in.Enabled {
			status = naEnabled
		}
		q := url.Values{"status_only": {"true"}}
		if err := c.call(ctx, http.MethodPut, "/api/token/", q, map[string]any{"id": id, "status": status}, nil); err != nil {
			return Key{}, err
		}
	}
	return c.key(ctx, id)
}

func (c *newAPI) remove(ctx context.Context, id int64) error {
	return c.call(ctx, http.MethodDelete, "/api/token/"+strconv.FormatInt(id, 10), nil, nil, nil)
}

func (c *newAPI) reveal(ctx context.Context, id int64) (string, error) {
	var out struct {
		Key string `json:"key"`
	}
	if err := c.call(ctx, http.MethodPost, "/api/token/"+strconv.FormatInt(id, 10)+"/key", nil, nil, &out); err != nil {
		return "", err
	}
	if out.Key != "" && !strings.HasPrefix(out.Key, "sk-") {
		out.Key = "sk-" + out.Key
	}
	return out.Key, nil
}

// naLog is a consumption log as New API shows its owner. Its id is only a
// position on the page, so reading resumes by time.
type naLog struct {
	CreatedAt        int64  `json:"created_at"`
	TokenID          int64  `json:"token_id"`
	TokenName        string `json:"token_name"`
	ModelName        string `json:"model_name"`
	Quota            int64  `json:"quota"`
	PromptTokens     int64  `json:"prompt_tokens"`
	CompletionTokens int64  `json:"completion_tokens"`
	UseTime          int    `json:"use_time"`
	RequestID        string `json:"request_id"`
	Other            string `json:"other"`
}

// naSettle is how long a request may take to show in New API's log after
// its time; reading stops that far short of now.
const naSettle = 2 * time.Minute

// usage reads consumption logs from cursor.Time on, in windows of at most a
// day, each read whole. A window with more logs than a sync should read at
// once is halved first.
func (c *newAPI) usage(ctx context.Context, cursor Cursor, pages int) ([]Record, Cursor, error) {
	c.quotaPerUnit(ctx)
	end := time.Now().Add(-naSettle).Unix()
	var out []Record
	start := cursor.Time
	for start <= end && pages > 0 {
		stop := min(start+24*3600-1, end)
		var first struct {
			Items []naLog `json:"items"`
			Total int     `json:"total"`
		}
		for {
			q := url.Values{"type": {"2"}, "p": {"1"}, "page_size": {"100"},
				"start_timestamp": {strconv.FormatInt(start, 10)}, "end_timestamp": {strconv.FormatInt(stop, 10)}}
			first.Items, first.Total = nil, 0
			if err := c.call(ctx, http.MethodGet, "/api/log/self", q, nil, &first); err != nil {
				return out, Cursor{Time: start}, err
			}
			pages--
			if first.Total <= 5000 || stop-start < 600 {
				break
			}
			stop = start + (stop-start)/2
		}
		logs := first.Items
		for page := 2; len(logs) < first.Total && (page-1)*100 < first.Total; page++ {
			var p struct {
				Items []naLog `json:"items"`
			}
			q := url.Values{"type": {"2"}, "p": {strconv.Itoa(page)}, "page_size": {"100"},
				"start_timestamp": {strconv.FormatInt(start, 10)}, "end_timestamp": {strconv.FormatInt(stop, 10)}}
			if err := c.call(ctx, http.MethodGet, "/api/log/self", q, nil, &p); err != nil {
				return out, Cursor{Time: start}, err
			}
			pages--
			logs = append(logs, p.Items...)
			if len(p.Items) < 100 {
				break
			}
		}
		for _, l := range logs {
			out = append(out, c.recordOf(l))
		}
		start = stop + 1
	}
	return out, Cursor{Time: start}, nil
}

func (c *newAPI) recordOf(l naLog) Record {
	var other struct {
		CacheTokens      int64 `json:"cache_tokens"`
		CacheWriteTokens int64 `json:"cache_write_tokens"`
		CacheCreation    int64 `json:"cache_creation_tokens"`
	}
	_ = json.Unmarshal([]byte(l.Other), &other)
	write := max(other.CacheWriteTokens, other.CacheCreation)
	input := l.PromptTokens
	// Prompt tokens count the cached part for most vendors; keep only the
	// rest, as every other source does.
	if input >= other.CacheTokens+write {
		input -= other.CacheTokens + write
	}
	id := l.RequestID
	if id == "" {
		id = strconv.FormatInt(l.CreatedAt, 10) + "-" + strconv.FormatInt(l.TokenID, 10) + "-" + strconv.FormatInt(l.Quota, 10)
	}
	return Record{
		ID: id, Time: l.CreatedAt, Key: l.TokenID, KeyName: l.TokenName, Model: l.ModelName,
		Input: input, Output: l.CompletionTokens, CacheRead: other.CacheTokens, CacheWrite: write,
		CostUSD: c.usd(l.Quota), LatencyMs: l.UseTime * 1000,
	}
}
