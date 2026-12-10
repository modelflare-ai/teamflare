package channel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/modelflare-ai/teamflare/internal/connector"
)

// client is what the console needs from a deployment. Key IDs are the
// deployment's own.
type client interface {
	account(ctx context.Context) (Account, error)
	groups(ctx context.Context) ([]Group, error)
	// models lists what keys may be limited to; nil when the deployment
	// does not limit keys by model.
	models(ctx context.Context) ([]string, error)
	keys(ctx context.Context) ([]Key, error)
	key(ctx context.Context, id int64) (Key, error)
	create(ctx context.Context, in KeyChange) (Key, string, error)
	change(ctx context.Context, id int64, in KeyChange) (Key, error)
	remove(ctx context.Context, id int64) error
	// reveal returns a key's secret; errNoReveal where the deployment
	// shows it only once.
	reveal(ctx context.Context, id int64) (string, error)
	// usage reads requests after cursor, oldest work first, within about
	// pages requests to the deployment.
	usage(ctx context.Context, cursor Cursor, pages int) ([]Record, Cursor, error)
}

var errNoReveal = refuse("secret_unavailable", "this channel shows a key only when it is made; rotate the key for a new one")

// Account is who the console acts as on a deployment.
type Account struct {
	Name         string
	BalanceUSD   float64
	QuotaPerUnit float64
}

// Group is a pricing group a deployment's keys may use.
type Group struct {
	ID          string  `json:"id"`
	Label       string  `json:"label"`
	Description string  `json:"description,omitempty"`
	Ratio       float64 `json:"ratio"`
}

// RemoteKey is what a deployment says about a key. LimitUSD is what it may
// spend in all, spend included; nil without a limit.
type RemoteKey struct {
	Name       string     `json:"name"`
	Masked     string     `json:"masked"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	SpendUSD   float64    `json:"spend_usd"`
	LimitUSD   *float64   `json:"limit_usd,omitempty"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	Models     []string   `json:"models,omitempty"`
	AllowedIPs []string   `json:"allowed_ips,omitempty"`
	Group      string     `json:"group,omitempty"`
	GroupLabel string     `json:"group_label,omitempty"`
}

// KeyChange creates a key or changes the fields that are set. LimitUSD 0
// removes the limit and ExpiresAt 0 the date; an empty Models or
// AllowedIPs allows every model or address.
type KeyChange struct {
	Name       *string
	Enabled    *bool
	LimitUSD   *float64
	ExpiresAt  *int64
	Models     *[]string
	AllowedIPs *[]string
	Group      *string
}

// Cursor is where reading a deployment's usage resumes: a time for New
// API, a record ID for sub2api.
type Cursor struct {
	Time int64 `json:"time,omitempty"`
	ID   int64 `json:"id,omitempty"`
}

// Record is one request on a key, metadata only.
type Record struct {
	ID         string  `json:"id"`
	Time       int64   `json:"t"`
	Channel    string  `json:"c"`
	Key        int64   `json:"k"`
	KeyName    string  `json:"kn,omitempty"`
	MemberID   string  `json:"m,omitempty"`
	Model      string  `json:"mo"`
	Input      int64   `json:"in"`
	Output     int64   `json:"out"`
	CacheRead  int64   `json:"cr,omitempty"`
	CacheWrite int64   `json:"cw,omitempty"`
	CostUSD    float64 `json:"usd"`
	LatencyMs  int     `json:"ms,omitempty"`
}

// remoteError is a deployment refusing a call.
type remoteError struct {
	Status  int
	Message string
}

func (e *remoteError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("the channel answered HTTP %d", e.Status)
	}
	return e.Message
}

// send makes one HTTP call and returns the body of a 2xx answer.
func send(ctx context.Context, method, target string, header http.Header, body any) ([]byte, error) {
	var reader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return nil, err
	}
	for k, v := range header {
		req.Header[k] = v
	}
	if body != nil && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "application/json")
	}
	req.Header.Set("User-Agent", connector.UserAgent)
	resp, err := connector.HTTPClient().Do(req)
	if err != nil {
		return nil, refuse("channel_unreachable", "cannot reach the channel: %v", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		var e struct {
			Message string `json:"message"`
			Error   any    `json:"error"`
		}
		_ = json.Unmarshal(data, &e)
		msg := e.Message
		if msg == "" {
			if s, ok := e.Error.(string); ok {
				msg = s
			}
		}
		if msg == "" {
			msg = strings.TrimSpace(string(data))
			if len(msg) > 200 || strings.HasPrefix(msg, "<") {
				msg = ""
			}
		}
		return nil, &remoteError{Status: resp.StatusCode, Message: msg}
	}
	return data, nil
}

func unix(sec int64) time.Time { return time.Unix(sec, 0).UTC() }

func unixPtr(sec int64) *time.Time {
	if sec <= 0 {
		return nil
	}
	t := unix(sec)
	return &t
}

func floatPtr(v float64) *float64 { return &v }
