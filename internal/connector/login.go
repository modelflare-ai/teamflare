package connector

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// Identity is who a sign-in provider says signed in. ExternalID is
// "<type>:<id>", the same form directory sync stores.
type Identity struct {
	ExternalID    string
	Email         string
	EmailVerified bool
	Name          string
}

// LoginState is kept, signed, in a cookie between sending the browser to
// the provider and its return.
type LoginState struct {
	State    string `json:"state"`
	Nonce    string `json:"nonce"`
	Verifier string `json:"verifier"`
}

// Endpoints are this console's addresses providers send people back to.
type Endpoints struct {
	// Redirect is the OAuth and OIDC callback.
	Redirect string
	// SAMLACS and SAMLEntityID identify the console as a SAML service
	// provider.
	SAMLACS      string
	SAMLEntityID string
}

// ErrDenied means the provider did not let the person sign in, or they are
// not part of the company.
var ErrDenied = errors.New("sign-in was denied")

// BeginLogin returns the provider URL that starts signing in.
func BeginLogin(ctx context.Context, c Connector, ep Endpoints, st LoginState) (string, error) {
	switch c.Type {
	case "okta", "entra", "google", "oidc":
		return oidcBegin(ctx, c, ep, st)
	case "saml":
		return samlBegin(ctx, c, ep, st)
	case "feishu", "lark":
		return feishuBegin(c, ep, st), nil
	case "wecom":
		return wecomBegin(c, ep, st), nil
	case "dingtalk":
		return dingtalkBegin(c, ep, st), nil
	}
	return "", fmt.Errorf("%s cannot sign people in", c.Type)
}

// FinishLogin reads the provider's answer from the callback request. The
// caller has already checked the state.
func FinishLogin(ctx context.Context, c Connector, ep Endpoints, r *http.Request, st LoginState) (Identity, error) {
	if r.Method == http.MethodGet && r.URL.Query().Get("error") != "" {
		return Identity{}, ErrDenied
	}
	var (
		id  Identity
		err error
	)
	switch c.Type {
	case "okta", "entra", "google", "oidc":
		id, err = oidcFinish(ctx, c, ep, r.URL.Query().Get("code"), st)
	case "saml":
		id, err = samlFinish(ctx, c, ep, r, st)
	case "feishu", "lark":
		id, err = feishuFinish(ctx, c, ep, r.URL.Query().Get("code"))
	case "wecom":
		id, err = wecomFinish(ctx, c, r.URL.Query().Get("code"))
	case "dingtalk":
		id, err = dingtalkFinish(ctx, c, firstNonEmpty(r.URL.Query().Get("authCode"), r.URL.Query().Get("code")))
	default:
		return Identity{}, fmt.Errorf("%s cannot sign people in", c.Type)
	}
	if err != nil {
		return Identity{}, err
	}
	id.Email = strings.ToLower(strings.TrimSpace(id.Email))
	id.Name = strings.TrimSpace(id.Name)
	if id.ExternalID == "" || id.ExternalID == c.Type+":" {
		return Identity{}, fmt.Errorf("%s did not say who signed in", c.Type)
	}
	return id, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
