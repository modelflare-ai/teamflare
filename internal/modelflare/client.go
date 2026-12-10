// Package modelflare talks to Modelflare: the Enterprise Admin API, the
// connect-code flow and "Sign in with Modelflare".
package modelflare

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DefaultURL is the Modelflare deployment Teamflare connects to.
const DefaultURL = "https://modelflare.dev"

// MemberHeader names the signed-in member, by member ID, so the API acts as
// them.
const MemberHeader = "X-Teamflare-Member"

// EnterpriseHeader names the enterprise a call with the hosted key acts for.
const EnterpriseHeader = "X-Teamflare-Enterprise"

// APIError is an error answer from Modelflare.
type APIError struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("modelflare %d %s: %s", e.Status, e.Code, e.Message)
}

// IsCode reports whether err is an APIError with the code.
func IsCode(err error, code string) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Code == code
}

var httpClient = &http.Client{Timeout: 20 * time.Second}

// slowClient is for the few calls that carry a lot of data, such as a
// usage import. It stays under the console's own 60-second write timeout.
var slowClient = &http.Client{Timeout: 50 * time.Second}

type slowKey struct{}

// WithSlowCall lets the calls made with ctx take up to 50 seconds.
func WithSlowCall(ctx context.Context) context.Context {
	return context.WithValue(ctx, slowKey{}, true)
}

// UserAgent is sent with every request.
var UserAgent = "Teamflare"

type memberKey struct{}

// WithMember makes Admin API calls made with ctx act as the member with the
// ID. Ordinary members may only read and manage their own keys.
func WithMember(ctx context.Context, memberID string) context.Context {
	return context.WithValue(ctx, memberKey{}, memberID)
}

// Client calls the Enterprise Admin API with an admin key.
type Client struct {
	base       string
	key        string
	enterprise string
}

// New returns a client for the Modelflare at base.
func New(base, adminKey string) *Client {
	return &Client{base: strings.TrimRight(base, "/"), key: adminKey}
}

// NewHosted returns a client that uses the hosted key, which Modelflare
// gives only its own Teamflare service, acting for one enterprise.
// enterpriseID 0 is for the hosted calls made before the enterprise is known.
func NewHosted(base, hostedKey string, enterpriseID int) *Client {
	c := New(base, hostedKey)
	if enterpriseID > 0 {
		c.enterprise = strconv.Itoa(enterpriseID)
	}
	return c
}

// Base is the Modelflare base URL, which is also where API requests go.
func (c *Client) Base() string { return c.base }

// Get calls GET path with query and decodes the answer into out.
func (c *Client) Get(ctx context.Context, path string, query url.Values, out any) error {
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	return c.Do(ctx, http.MethodGet, path, nil, out)
}

// Do calls the Admin API. path is relative to /api/enterprise/v1.
func (c *Client) Do(ctx context.Context, method, path string, body, out any) error {
	header := http.Header{}
	header.Set("Authorization", "Bearer "+c.key)
	if c.enterprise != "" {
		header.Set(EnterpriseHeader, c.enterprise)
	}
	if member, ok := ctx.Value(memberKey{}).(string); ok && member != "" {
		header.Set(MemberHeader, member)
	}
	return call(ctx, method, c.base+"/api/enterprise/v1"+path, header, body, out)
}

func call(ctx context.Context, method, target string, header http.Header, body, out any) error {
	var reader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return err
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", UserAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := httpClient
	if ctx.Value(slowKey{}) != nil {
		client = slowClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("modelflare unreachable: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		var envelope struct {
			Error APIError `json:"error"`
		}
		if json.Unmarshal(data, &envelope) == nil && envelope.Error.Code != "" {
			envelope.Error.Status = resp.StatusCode
			return &envelope.Error
		}
		return &APIError{Status: resp.StatusCode, Code: "http_error", Message: http.StatusText(resp.StatusCode)}
	}
	if out == nil || resp.StatusCode == http.StatusNoContent || len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, out)
}

// Download calls GET path on the Admin API and returns the body as it
// is, such as a PDF, up to 20 MB.
func (c *Client) Download(ctx context.Context, path string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/api/enterprise/v1"+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	if c.enterprise != "" {
		req.Header.Set(EnterpriseHeader, c.enterprise)
	}
	if member, ok := ctx.Value(memberKey{}).(string); ok && member != "" {
		req.Header.Set(MemberHeader, member)
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := slowClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("modelflare unreachable: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		var envelope struct {
			Error APIError `json:"error"`
		}
		if json.Unmarshal(data, &envelope) == nil && envelope.Error.Code != "" {
			envelope.Error.Status = resp.StatusCode
			return nil, &envelope.Error
		}
		return nil, &APIError{Status: resp.StatusCode, Code: "http_error", Message: http.StatusText(resp.StatusCode)}
	}
	return data, nil
}

// ---- Connect ----

// ConnectStart is the code an administrator approves on Modelflare.
type ConnectStart struct {
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	PollToken               string `json:"poll_token"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

// StartConnect asks Modelflare for a connect code for the console at
// instanceURL.
func StartConnect(ctx context.Context, base, instanceName, instanceURL string) (*ConnectStart, error) {
	var out ConnectStart
	err := call(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/api/enterprise/v1/connect/start", nil,
		map[string]string{"instance_name": instanceName, "instance_url": instanceURL}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ConnectResult is what an approved connect code returns, once.
type ConnectResult struct {
	Enterprise Enterprise `json:"enterprise"`
	AdminKey   string     `json:"admin_key"`
	OIDC       struct {
		Issuer       string `json:"issuer"`
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
		Scope        string `json:"scope"`
	} `json:"oidc"`
}

// PollConnect returns the result once the code is approved. Until then it
// returns an APIError with code authorization_pending or slow_down.
func PollConnect(ctx context.Context, base, pollToken string) (*ConnectResult, error) {
	var out ConnectResult
	err := call(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/api/enterprise/v1/connect/poll", nil,
		map[string]string{"poll_token": pollToken}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ---- Sign in with Modelflare ----

// Discovery is the part of the OpenID configuration Teamflare uses.
type Discovery struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
}

// Discover reads the issuer's OpenID configuration.
func Discover(ctx context.Context, issuer string) (*Discovery, error) {
	var out Discovery
	if err := call(ctx, http.MethodGet, strings.TrimRight(issuer, "/")+"/.well-known/openid-configuration", nil, nil, &out); err != nil {
		return nil, err
	}
	if out.AuthorizationEndpoint == "" || out.TokenEndpoint == "" || out.UserinfoEndpoint == "" {
		return nil, errors.New("issuer configuration is incomplete")
	}
	return &out, nil
}

// ExchangeCode trades an authorization code for an access token.
func ExchangeCode(ctx context.Context, d *Discovery, clientID, clientSecret, code, redirectURI, verifier string) (string, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"code_verifier": {verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(url.QueryEscape(clientID), url.QueryEscape(clientSecret))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", UserAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("modelflare unreachable: %w", err)
	}
	defer resp.Body.Close()
	var body struct {
		AccessToken      string `json:"access_token"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK || body.AccessToken == "" {
		return "", &APIError{Status: resp.StatusCode, Code: body.Error, Message: body.ErrorDescription}
	}
	return body.AccessToken, nil
}

// UserInfo is the signed-in Modelflare user.
type UserInfo struct {
	Subject string `json:"sub"`
	Name    string `json:"name"`
}

// FetchUserInfo reads the user behind an access token.
func FetchUserInfo(ctx context.Context, d *Discovery, accessToken string) (*UserInfo, error) {
	header := http.Header{}
	header.Set("Authorization", "Bearer "+accessToken)
	var out UserInfo
	if err := call(ctx, http.MethodGet, d.UserinfoEndpoint, header, nil, &out); err != nil {
		return nil, err
	}
	if out.Subject == "" {
		return nil, errors.New("userinfo has no subject")
	}
	return &out, nil
}
