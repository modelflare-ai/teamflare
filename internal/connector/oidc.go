package connector

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type oidcDiscovery struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
	fetched               time.Time
}

var (
	discoveryMu    sync.Mutex
	discoveryCache = map[string]*oidcDiscovery{}
)

// oidcIssuer is the issuer an OIDC connector signs in with.
func oidcIssuer(c Connector) (string, error) {
	switch c.Type {
	case "okta":
		domain := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(c.Get("domain"), "https://"), "http://"), "/")
		if domain == "" {
			return "", errors.New("okta domain is missing")
		}
		return "https://" + domain, nil
	case "entra":
		tenant := c.Get("tenant_id")
		if tenant == "" || strings.ContainsAny(tenant, "/?#") {
			return "", errors.New("entra tenant id is invalid")
		}
		return "https://login.microsoftonline.com/" + url.PathEscape(tenant) + "/v2.0", nil
	case "google":
		return "https://accounts.google.com", nil
	}
	issuer := strings.TrimRight(c.Get("issuer"), "/")
	if issuer == "" {
		return "", errors.New("issuer is missing")
	}
	return issuer, nil
}

func discover(ctx context.Context, issuer string) (*oidcDiscovery, error) {
	discoveryMu.Lock()
	d := discoveryCache[issuer]
	discoveryMu.Unlock()
	if d != nil && time.Since(d.fetched) < time.Hour {
		return d, nil
	}
	var fresh oidcDiscovery
	if err := do(ctx, request{url: issuer + "/.well-known/openid-configuration"}, &fresh); err != nil {
		return nil, fmt.Errorf("reading the provider's configuration: %w", err)
	}
	if strings.TrimRight(fresh.Issuer, "/") != issuer {
		return nil, fmt.Errorf("the provider calls itself %q, not %q", fresh.Issuer, issuer)
	}
	if fresh.AuthorizationEndpoint == "" || fresh.TokenEndpoint == "" {
		return nil, errors.New("the provider's configuration has no authorization or token endpoint")
	}
	fresh.fetched = time.Now()
	discoveryMu.Lock()
	discoveryCache[issuer] = &fresh
	discoveryMu.Unlock()
	return &fresh, nil
}

func oidcBegin(ctx context.Context, c Connector, ep Endpoints, st LoginState) (string, error) {
	issuer, err := oidcIssuer(c)
	if err != nil {
		return "", err
	}
	d, err := discover(ctx, issuer)
	if err != nil {
		return "", err
	}
	challenge := sha256.Sum256([]byte(st.Verifier))
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {c.Get("client_id")},
		"redirect_uri":          {ep.Redirect},
		"scope":                 {"openid email profile"},
		"state":                 {st.State},
		"nonce":                 {st.Nonce},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
	}
	if c.Type == "google" && c.Get("domain") != "" {
		q.Set("hd", c.Get("domain"))
	}
	sep := "?"
	if strings.Contains(d.AuthorizationEndpoint, "?") {
		sep = "&"
	}
	return d.AuthorizationEndpoint + sep + q.Encode(), nil
}

type idClaims struct {
	Issuer            string          `json:"iss"`
	Subject           string          `json:"sub"`
	Audience          json.RawMessage `json:"aud"`
	Expires           int64           `json:"exp"`
	Nonce             string          `json:"nonce"`
	Email             string          `json:"email"`
	EmailVerified     json.RawMessage `json:"email_verified"`
	Name              string          `json:"name"`
	PreferredUsername string          `json:"preferred_username"`
	HostedDomain      string          `json:"hd"`
	ObjectID          string          `json:"oid"`
}

// verified reads email_verified, which providers send as a bool or a
// string. A provider that leaves it out vouches for the address.
func (c idClaims) verified() bool {
	raw := strings.Trim(strings.TrimSpace(string(c.EmailVerified)), `"`)
	return raw != "false"
}

func (c idClaims) hasAudience(clientID string) bool {
	var one string
	if json.Unmarshal(c.Audience, &one) == nil {
		return one == clientID
	}
	var many []string
	if json.Unmarshal(c.Audience, &many) == nil {
		for _, a := range many {
			if a == clientID {
				return true
			}
		}
	}
	return false
}

// oidcFinish exchanges the code at the token endpoint. The ID token comes
// straight from the provider over TLS, so its signature is not checked
// (OpenID Connect Core 3.1.3.7); its issuer, audience, expiry and nonce are.
func oidcFinish(ctx context.Context, c Connector, ep Endpoints, code string, st LoginState) (Identity, error) {
	if code == "" {
		return Identity{}, ErrDenied
	}
	issuer, err := oidcIssuer(c)
	if err != nil {
		return Identity{}, err
	}
	d, err := discover(ctx, issuer)
	if err != nil {
		return Identity{}, err
	}
	var token struct {
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
	}
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {ep.Redirect},
		"code_verifier": {st.Verifier},
		"client_id":     {c.Get("client_id")},
		"client_secret": {c.Get("client_secret")},
	}
	if err := do(ctx, request{url: d.TokenEndpoint, form: form}, &token); err != nil {
		return Identity{}, fmt.Errorf("exchanging the sign-in code: %w", err)
	}
	parts := strings.Split(token.IDToken, ".")
	if len(parts) != 3 {
		return Identity{}, errors.New("the provider returned no ID token")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Identity{}, errors.New("the ID token is unreadable")
	}
	var claims idClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return Identity{}, errors.New("the ID token is unreadable")
	}
	switch {
	case strings.TrimRight(claims.Issuer, "/") != strings.TrimRight(d.Issuer, "/"):
		return Identity{}, errors.New("the ID token is from another issuer")
	case !claims.hasAudience(c.Get("client_id")):
		return Identity{}, errors.New("the ID token is for another application")
	case claims.Expires < time.Now().Add(-2*time.Minute).Unix():
		return Identity{}, errors.New("the ID token has expired")
	case claims.Nonce != st.Nonce:
		return Identity{}, errors.New("the ID token does not belong to this sign-in")
	case claims.Subject == "":
		return Identity{}, errors.New("the ID token names nobody")
	}
	if c.Type == "google" && c.Get("domain") != "" && !strings.EqualFold(claims.HostedDomain, c.Get("domain")) {
		return Identity{}, ErrDenied
	}
	if claims.Email == "" && d.UserinfoEndpoint != "" && token.AccessToken != "" {
		var info idClaims
		header := http.Header{"Authorization": {"Bearer " + token.AccessToken}}
		if err := do(ctx, request{url: d.UserinfoEndpoint, header: header}, &info); err == nil && info.Subject == claims.Subject {
			claims.Email, claims.EmailVerified = info.Email, info.EmailVerified
			if claims.Name == "" {
				claims.Name = info.Name
			}
		}
	}
	id := Identity{
		ExternalID:    c.Type + ":" + claims.Subject,
		Email:         claims.Email,
		EmailVerified: claims.Email != "" && claims.verified(),
		Name:          firstNonEmpty(claims.Name, claims.PreferredUsername),
	}
	// Entra's sub differs per application; its object ID is what its
	// directory and SCIM know.
	if c.Type == "entra" {
		if claims.ObjectID != "" {
			id.ExternalID = "entra:" + claims.ObjectID
		}
		if id.Email == "" && strings.Contains(claims.PreferredUsername, "@") {
			id.Email, id.EmailVerified = claims.PreferredUsername, true
		}
	}
	return id, nil
}
