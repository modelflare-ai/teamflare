package connector

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// Feishu and Lark are the same platform on two domains.
func feishuHosts(c Connector) (accounts, open string) {
	if c.Type == "lark" {
		return "https://accounts.larksuite.com", "https://open.larksuite.com"
	}
	return "https://accounts.feishu.cn", "https://open.feishu.cn"
}

type feishuEnvelope struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

func (e feishuEnvelope) err(what string) error {
	if e.Code != 0 {
		return fmt.Errorf("%s: feishu error %d: %s", what, e.Code, e.Msg)
	}
	return nil
}

func feishuBegin(c Connector, ep Endpoints, st LoginState) string {
	accounts, _ := feishuHosts(c)
	q := url.Values{"client_id": {c.Get("app_id")}, "redirect_uri": {ep.Redirect}, "state": {st.State}}
	return accounts + "/open-apis/authen/v1/authorize?" + q.Encode()
}

func feishuFinish(ctx context.Context, c Connector, ep Endpoints, code string) (Identity, error) {
	if code == "" {
		return Identity{}, ErrDenied
	}
	_, open := feishuHosts(c)
	var token struct {
		Code        int    `json:"code"`
		AccessToken string `json:"access_token"`
		Error       string `json:"error_description"`
	}
	err := do(ctx, request{url: open + "/open-apis/authen/v2/oauth/token", json: map[string]string{
		"grant_type": "authorization_code", "client_id": c.Get("app_id"), "client_secret": c.Get("app_secret"),
		"code": code, "redirect_uri": ep.Redirect,
	}}, &token)
	if err != nil {
		return Identity{}, fmt.Errorf("exchanging the sign-in code: %w", err)
	}
	if token.Code != 0 || token.AccessToken == "" {
		return Identity{}, fmt.Errorf("exchanging the sign-in code: feishu error %d: %s", token.Code, token.Error)
	}
	var info struct {
		feishuEnvelope
		Data struct {
			Name            string `json:"name"`
			OpenID          string `json:"open_id"`
			Email           string `json:"email"`
			EnterpriseEmail string `json:"enterprise_email"`
		} `json:"data"`
	}
	header := http.Header{"Authorization": {"Bearer " + token.AccessToken}}
	if err := do(ctx, request{url: open + "/open-apis/authen/v1/user_info", header: header}, &info); err != nil {
		return Identity{}, err
	}
	if err := info.err("reading who signed in"); err != nil {
		return Identity{}, err
	}
	email := firstNonEmpty(info.Data.EnterpriseEmail, info.Data.Email)
	return Identity{
		ExternalID:    c.Type + ":" + info.Data.OpenID,
		Email:         email,
		EmailVerified: email != "",
		Name:          info.Data.Name,
	}, nil
}

func feishuTenantToken(ctx context.Context, c Connector) (string, error) {
	_, open := feishuHosts(c)
	return tokens.get(c.Type+":"+c.Get("app_id"), func() (string, time.Duration, error) {
		var out struct {
			feishuEnvelope
			Token  string `json:"tenant_access_token"`
			Expire int    `json:"expire"`
		}
		err := do(ctx, request{url: open + "/open-apis/auth/v3/tenant_access_token/internal", json: map[string]string{
			"app_id": c.Get("app_id"), "app_secret": c.Get("app_secret"),
		}}, &out)
		if err == nil {
			err = out.err("getting an app token")
		}
		return out.Token, time.Duration(out.Expire) * time.Second, err
	})
}

// feishuGet pages through a contact API list.
func feishuGet[T any](ctx context.Context, c Connector, token, path string, query url.Values, each func(T)) error {
	_, open := feishuHosts(c)
	header := http.Header{"Authorization": {"Bearer " + token}}
	pageToken := ""
	for range 2000 {
		q := url.Values{}
		for k, v := range query {
			q[k] = v
		}
		q.Set("page_size", "50")
		if pageToken != "" {
			q.Set("page_token", pageToken)
		}
		var out struct {
			feishuEnvelope
			Data struct {
				HasMore   bool   `json:"has_more"`
				PageToken string `json:"page_token"`
				Items     []T    `json:"items"`
			} `json:"data"`
		}
		if err := do(ctx, request{url: open + path + "?" + q.Encode(), header: header}, &out); err != nil {
			return err
		}
		if err := out.err("reading the directory"); err != nil {
			return err
		}
		for _, item := range out.Data.Items {
			each(item)
		}
		if !out.Data.HasMore || out.Data.PageToken == "" {
			return nil
		}
		pageToken = out.Data.PageToken
	}
	return fmt.Errorf("the directory has too many pages")
}

func feishuDirectory(ctx context.Context, c Connector) ([]Person, error) {
	token, err := feishuTenantToken(ctx, c)
	if err != nil {
		return nil, err
	}
	type department struct {
		Name string `json:"name"`
		ID   string `json:"open_department_id"`
	}
	names := map[string]string{}
	ids := []string{"0"}
	err = feishuGet(ctx, c, token, "/open-apis/contact/v3/departments/0/children",
		url.Values{"department_id_type": {"open_department_id"}, "fetch_child": {"true"}},
		func(d department) {
			names[d.ID] = d.Name
			ids = append(ids, d.ID)
		})
	if err != nil {
		tokens.forget(c.Type + ":" + c.Get("app_id"))
		return nil, err
	}
	type user struct {
		OpenID          string   `json:"open_id"`
		Name            string   `json:"name"`
		Email           string   `json:"email"`
		EnterpriseEmail string   `json:"enterprise_email"`
		DepartmentIDs   []string `json:"department_ids"`
		Status          struct {
			Frozen   bool `json:"is_frozen"`
			Resigned bool `json:"is_resigned"`
		} `json:"status"`
	}
	var people []Person
	for _, dept := range ids {
		err := feishuGet(ctx, c, token, "/open-apis/contact/v3/users/find_by_department",
			url.Values{"department_id": {dept}, "department_id_type": {"open_department_id"}, "user_id_type": {"open_id"}},
			func(u user) {
				p := Person{
					ID:     u.OpenID,
					Email:  firstNonEmpty(u.EnterpriseEmail, u.Email),
					Name:   u.Name,
					Active: !u.Status.Frozen && !u.Status.Resigned,
				}
				if len(u.DepartmentIDs) > 0 {
					p.Department = names[u.DepartmentIDs[0]]
				}
				people = append(people, p)
			})
		if err != nil {
			return nil, err
		}
	}
	return people, nil
}
