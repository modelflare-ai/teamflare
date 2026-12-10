package channel

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelflare-ai/teamflare/internal/secret"
	"github.com/modelflare-ai/teamflare/internal/source"
)

func newTestManager(t *testing.T) *Manager {
	t.Helper()
	dir := t.TempDir()
	keys, err := secret.Load(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	return NewManager(dir, keys)
}

// fakeNewAPI is a New API account with keys and consumption logs.
type fakeNewAPI struct {
	mu     sync.Mutex
	tokens map[int64]map[string]any
	next   int64
	logs   []map[string]any
}

func (f *fakeNewAPI) handler(t *testing.T) http.Handler {
	ok := func(w http.ResponseWriter, data any) {
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "message": "", "data": data})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.URL.Path != "/api/status" && r.Header.Get("Authorization") != "Bearer nap_good" {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "message": "invalid token"})
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/api/")
		switch {
		case path == "status":
			ok(w, map[string]any{"quota_per_unit": 500000})
		case path == "user/self":
			ok(w, map[string]any{"username": "acme", "quota": 25_000_000})
		case path == "user/self/groups":
			ok(w, map[string]any{"default": map[string]any{"ratio": 1, "desc": "Default"}, "auto": map[string]any{"ratio": "auto"}})
		case path == "user/models":
			ok(w, []string{"gpt-5", "claude-fable-5-2", "gpt-5"})
		case path == "token/" && r.Method == http.MethodGet:
			items := []map[string]any{}
			for id := f.next; id >= 1; id-- {
				if tok, found := f.tokens[id]; found {
					items = append(items, tok)
				}
			}
			ok(w, map[string]any{"items": items, "total": len(items)})
		case path == "token/" && r.Method == http.MethodPost:
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.next++
			body["id"], body["key"], body["status"], body["used_quota"] = float64(f.next), "abcd****wxyz", float64(1), float64(0)
			body["created_time"], body["accessed_time"] = float64(1_700_000_000), float64(1_700_000_000)
			f.tokens[f.next] = body
			ok(w, nil)
		case path == "token/" && r.Method == http.MethodPut:
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			id := int64(body["id"].(float64))
			tok := f.tokens[id]
			if tok == nil {
				_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "message": "record not found"})
				return
			}
			if r.URL.Query().Get("status_only") != "" {
				tok["status"] = body["status"]
			} else {
				for k, v := range body {
					tok[k] = v
				}
			}
			ok(w, tok)
		case strings.HasPrefix(path, "token/") && strings.HasSuffix(path, "/key"):
			id, _ := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(path, "token/"), "/key"), 10, 64)
			if f.tokens[id] == nil {
				_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "message": "record not found"})
				return
			}
			ok(w, map[string]any{"key": "sk-full-secret-" + strconv.FormatInt(id, 10)})
		case strings.HasPrefix(path, "token/"):
			id, _ := strconv.ParseInt(strings.TrimPrefix(path, "token/"), 10, 64)
			tok := f.tokens[id]
			if tok == nil {
				_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "message": "record not found"})
				return
			}
			if r.Method == http.MethodDelete {
				delete(f.tokens, id)
				ok(w, nil)
				return
			}
			ok(w, tok)
		case path == "log/self":
			q := r.URL.Query()
			from, _ := strconv.ParseInt(q.Get("start_timestamp"), 10, 64)
			to, _ := strconv.ParseInt(q.Get("end_timestamp"), 10, 64)
			var items []map[string]any
			for _, l := range f.logs {
				at := int64(l["created_at"].(int))
				if at >= from && at <= to {
					items = append(items, l)
				}
			}
			ok(w, map[string]any{"items": items, "total": len(items)})
		default:
			t.Errorf("unexpected New API call %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
}

func TestNewAPIChannelManagesKeysAndReadsUsage(t *testing.T) {
	fake := &fakeNewAPI{tokens: map[int64]map[string]any{}}
	srv := httptest.NewServer(fake.handler(t))
	defer srv.Close()
	m := newTestManager(t)
	ctx := context.Background()

	if _, err := m.AddNewAPI(ctx, "Ours", srv.URL+"/v1/", "legacy-token", "Ada"); err == nil {
		t.Fatal("a token that is not an access token was accepted")
	}
	if _, err := m.AddNewAPI(ctx, "Ours", srv.URL, "nap_bad", "Ada"); err == nil {
		t.Fatal("a rejected token was accepted")
	}
	c, err := m.AddNewAPI(ctx, "Ours", srv.URL+"/v1/", "nap_good", "Ada")
	if err != nil {
		t.Fatal(err)
	}
	if c.BaseURL != srv.URL || c.Health.BalanceUSD == nil || *c.Health.BalanceUSD != 50 || c.Health.Account != "acme" {
		t.Fatalf("channel = %+v", c)
	}

	name := "Ada laptop"
	limit := 20.0
	models := []string{"gpt-5"}
	k, secret, err := m.CreateKey(ctx, c.ID, "7", KeyChange{Name: &name, LimitUSD: &limit, Models: &models})
	if err != nil {
		t.Fatal(err)
	}
	if secret != "sk-full-secret-1" || k.Name != name || k.LimitUSD == nil || *k.LimitUSD != 20 || len(k.Models) != 1 {
		t.Fatalf("created %+v, secret %q", k, secret)
	}
	if got := fake.tokens[1]["name"]; got != name {
		t.Fatalf("the key kept its temporary name %v", got)
	}

	off := false
	if k, err = m.ChangeKey(ctx, k.ID, KeyChange{Enabled: &off}); err != nil || k.Status != "disabled" {
		t.Fatalf("disable: %+v %v", k, err)
	}

	now := time.Now().Unix()
	fake.logs = []map[string]any{
		{"created_at": int(now - 3600), "token_id": 1, "token_name": name, "model_name": "gpt-5", "quota": 250000,
			"prompt_tokens": 1200, "completion_tokens": 300, "use_time": 2, "request_id": "r1", "other": `{"cache_tokens":200}`},
		// A key the console did not make is the account owner's business.
		{"created_at": int(now - 3500), "token_id": 99, "token_name": "personal", "model_name": "gpt-5", "quota": 5000000,
			"prompt_tokens": 10, "completion_tokens": 10, "use_time": 1, "request_id": "r2", "other": ""},
	}
	if err := m.Sync(ctx, c.ID, "UTC"); err != nil {
		t.Fatal(err)
	}
	rows := m.Rows(nil)
	if len(rows) != 1 || rows[0].Member != "7" || rows[0].CostUSD != 0.5 || rows[0].Input != 1000 || rows[0].CacheRead != 200 {
		t.Fatalf("rows = %+v", rows)
	}
	// A second sync reads nothing twice.
	if err := m.Sync(ctx, c.ID, "UTC"); err != nil {
		t.Fatal(err)
	}
	if rows := m.Rows(nil); rows[0].Requests != 1 || len(m.Recent(c.ID)) != 1 {
		t.Fatalf("usage counted twice: %+v", rows)
	}

	if err := m.RevokeKey(ctx, k.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := fake.tokens[1]; ok {
		t.Fatal("revoking left the key on New API")
	}
	if keys, _ := m.Keys(); len(keys) != 0 {
		t.Fatalf("keys after revoking: %+v", keys)
	}
}

// stubSource is a Modelflare source with three keys and two members.
type stubSource struct{ source.Source }

func (stubSource) Keys(_ context.Context, q source.KeyQuery) (source.Page[source.APIKey], error) {
	all := []source.APIKey{{ID: "1"}, {ID: "2"}, {ID: "3"}}
	return source.Paginate(all, q.PageQuery), nil
}

func (stubSource) AllMembers(context.Context) ([]source.Member, error) {
	return []source.Member{{ID: "1", Name: "Owner", Role: "owner", Status: "active"}, {ID: "7", Name: "Ada", Status: "active"}}, nil
}

func TestMergedKeysListModelflareFirst(t *testing.T) {
	m := newTestManager(t)
	_, err := m.update(func(d *Data) error {
		d.Channels = []Channel{{ID: "chaa", Kind: KindNewAPI, Name: "Ours"}}
		for i := int64(1); i <= 2; i++ {
			d.Keys = append(d.Keys, Key{ID: KeyID("chaa", i), Channel: "chaa", Remote: i, MemberID: "7",
				RemoteKey: RemoteKey{Name: "k" + strconv.FormatInt(i, 10), CreatedAt: time.Unix(i, 0)}})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	x := m.Wrap(stubSource{}, nil)
	ctx := context.Background()
	var ids []string
	for page := 1; page <= 3; page++ {
		p, err := x.Keys(ctx, source.KeyQuery{PageQuery: source.PageQuery{Page: page, PageSize: 2}})
		if err != nil {
			t.Fatal(err)
		}
		if p.Total != 5 {
			t.Fatalf("total = %d", p.Total)
		}
		for _, k := range p.Items {
			ids = append(ids, k.ID)
		}
	}
	if strings.Join(ids, ",") != "1,2,3,chaa-2,chaa-1" {
		t.Fatalf("keys in order %v", ids)
	}
	p, _ := x.Keys(ctx, source.KeyQuery{Channel: "chaa"})
	if p.Total != 2 || p.Items[0].MemberName != "Ada" || p.Items[0].ChannelName != "Ours" {
		t.Fatalf("channel keys %+v", p)
	}
	p, _ = x.Keys(ctx, source.KeyQuery{Channel: "modelflare"})
	if p.Total != 3 {
		t.Fatalf("Modelflare keys %+v", p)
	}
}

// fakeSub2API is a sub2api with its OAuth server and management MCP.
type fakeSub2API struct {
	mu       sync.Mutex
	url      string
	refresh  string
	access   string
	keys     map[int64]map[string]any
	next     int64
	usage    []map[string]any
	refreshN int
}

func (f *fakeSub2API) handler(t *testing.T) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"authorization_endpoint": f.url + "/oauth/mcp/authorize", "token_endpoint": f.url + "/api/v1/mcp/oauth/token",
			"registration_endpoint": f.url + "/api/v1/mcp/oauth/register", "revocation_endpoint": f.url + "/api/v1/mcp/oauth/revoke",
		})
	})
	mux.HandleFunc("GET /.well-known/oauth-protected-resource", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"resource": f.url + "/api/v1/mcp"})
	})
	mux.HandleFunc("POST /api/v1/mcp/oauth/register", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in["token_endpoint_auth_method"] != "none" || len(in["grant_types"].([]any)) != 2 {
			t.Errorf("registration %v", in)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"client_id": "mcp_client_1"})
	})
	mux.HandleFunc("POST /api/v1/mcp/oauth/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.Form.Get("grant_type") {
		case "authorization_code":
			if r.Form.Get("code") != "the-code" || r.Form.Get("code_verifier") == "" {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "invalid_grant"})
				return
			}
		case "refresh_token":
			if r.Form.Get("refresh_token") != f.refresh {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "invalid_grant"})
				return
			}
			f.refreshN++
		}
		f.refresh = "mcp_rt_" + strconv.Itoa(f.refreshN)
		f.access = "mcp_at_" + strconv.Itoa(f.refreshN)
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": f.access, "refresh_token": f.refresh, "expires_in": 600, "token_type": "Bearer"})
	})
	mux.HandleFunc("POST /api/v1/mcp", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+f.access {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
			t.Error("MCP call without the stream Accept type")
		}
		var rpc struct {
			Params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			} `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&rpc)
		args := rpc.Params.Arguments
		var data any
		switch rpc.Params.Name {
		case "user_get_profile":
			data = map[string]any{"username": "acme", "balance": 12.5}
		case "user_create_api_key":
			if args["idempotency_key"] == nil {
				t.Error("create without an idempotency key")
			}
			body := args["body"].(map[string]any)
			f.next++
			k := map[string]any{"id": f.next, "name": body["name"], "status": "active", "quota": body["quota"], "quota_used": 0,
				"created_at": time.Now().UTC().Format(time.RFC3339)}
			f.keys[f.next] = k
			created := map[string]any{"key": "sk-s2-secret-" + strconv.FormatInt(f.next, 10)}
			for kk, v := range k {
				created[kk] = v
			}
			data = created
		case "user_list_api_keys":
			items := []any{}
			for _, k := range f.keys {
				items = append(items, k)
			}
			data = map[string]any{"items": items, "total": len(items)}
		case "user_update_api_key":
			id := int64(args["id"].(float64))
			for kk, v := range args["body"].(map[string]any) {
				f.keys[id][kk] = v
			}
			data = f.keys[id]
		case "user_delete_api_key":
			delete(f.keys, int64(args["id"].(float64)))
			data = map[string]any{"deleted": true}
		case "user_list_usage":
			data = map[string]any{"items": f.usage, "total": len(f.usage)}
		default:
			t.Errorf("unexpected tool %s", rpc.Params.Name)
		}
		text, _ := json.Marshal(map[string]any{"http_status": 200, "result": map[string]any{"code": 0, "message": "success", "data": data}})
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": map[string]any{
			"content": []any{map[string]any{"type": "text", "text": string(text)}}, "isError": false}})
	})
	return mux
}

func TestSub2APIChannelIsAuthorizedAndRefreshesItsToken(t *testing.T) {
	fake := &fakeSub2API{keys: map[int64]map[string]any{}}
	srv := httptest.NewServer(fake.handler(t))
	defer srv.Close()
	fake.url = srv.URL
	m := newTestManager(t)
	ctx := context.Background()

	if _, err := m.StartSub2API(ctx, "Relay", srv.URL, "http://console.internal/api/v1/channels/callback", "Ada", ""); err == nil {
		t.Fatal("a plain http callback was accepted; sub2api refuses it")
	}
	authURL, err := m.StartSub2API(ctx, "Relay", srv.URL, "https://console.example/api/v1/channels/callback", "Ada", "")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(authURL)
	q := u.Query()
	if u.Path != "/oauth/mcp/authorize" || q.Get("code_challenge_method") != "S256" || q.Get("resource") != srv.URL+"/api/v1/mcp" {
		t.Fatalf("authorization URL %s", authURL)
	}
	if _, err := m.FinishSub2API(ctx, "wrong-state", "the-code"); err == nil {
		t.Fatal("an unknown state was accepted")
	}
	c, err := m.FinishSub2API(ctx, q.Get("state"), "the-code")
	if err != nil {
		t.Fatal(err)
	}
	if c.Health.Account != "acme" || c.OAuth == nil || c.OAuth.GrantExpiry == 0 {
		t.Fatalf("channel %+v", c)
	}
	if _, err := m.FinishSub2API(ctx, q.Get("state"), "the-code"); err == nil {
		t.Fatal("an approval was used twice")
	}

	name := "CI"
	k, secret, err := m.CreateKey(ctx, c.ID, "7", KeyChange{Name: &name})
	if err != nil {
		t.Fatal(err)
	}
	if secret != "sk-s2-secret-1" || k.Masked == "" {
		t.Fatalf("created %+v %q", k, secret)
	}
	if got, err := m.RevealKey(ctx, k.ID); err != nil || got != secret {
		t.Fatalf("reveal %q %v", got, err)
	}
	models := []string{"gpt-5"}
	if _, err := m.ChangeKey(ctx, k.ID, KeyChange{Models: &models}); err == nil {
		t.Fatal("sub2api took a model list")
	}

	// Ten minutes on, the access token is refreshed and the new refresh
	// token kept.
	m.now = func() time.Time { return time.Now().Add(11 * time.Minute) }
	fake.usage = []map[string]any{
		{"id": 5, "api_key_id": 1, "model": "claude-fable-5-2", "input_tokens": 100, "output_tokens": 50,
			"cache_read_tokens": 1000, "actual_cost": 0.25, "created_at": time.Now().UTC().Format(time.RFC3339)},
	}
	if err := m.Sync(ctx, c.ID, "UTC"); err != nil {
		t.Fatal(err)
	}
	saved, _ := m.Channel(c.ID)
	if fake.refreshN != 1 || saved.OAuth.RefreshToken != "mcp_rt_1" {
		t.Fatalf("refresh %d, saved %q", fake.refreshN, saved.OAuth.RefreshToken)
	}
	if rows := m.Rows(nil); len(rows) != 1 || rows[0].CostUSD != 0.25 || rows[0].Member != "7" {
		t.Fatalf("rows %+v", rows)
	}
	if err := m.Sync(ctx, c.ID, "UTC"); err != nil {
		t.Fatal(err)
	}
	if rows := m.Rows(nil); rows[0].Requests != 1 {
		t.Fatalf("usage counted twice: %+v", rows)
	}

	// A deleted key on sub2api is forgotten at the next sync.
	delete(fake.keys, 1)
	if err := m.Sync(ctx, c.ID, "UTC"); err != nil {
		t.Fatal(err)
	}
	if keys, _ := m.Keys(); len(keys) != 0 {
		t.Fatalf("keys %+v", keys)
	}
}
