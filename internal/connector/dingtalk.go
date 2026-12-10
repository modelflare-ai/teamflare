package connector

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

const (
	dingtalkAPI  = "https://api.dingtalk.com"
	dingtalkOAPI = "https://oapi.dingtalk.com"
)

type dingtalkEnvelope struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
}

func (e dingtalkEnvelope) err(what string) error {
	if e.ErrCode != 0 {
		return fmt.Errorf("%s: dingtalk error %d: %s", what, e.ErrCode, e.ErrMsg)
	}
	return nil
}

func dingtalkBegin(c Connector, ep Endpoints, st LoginState) string {
	q := url.Values{
		"redirect_uri":  {ep.Redirect},
		"response_type": {"code"},
		"client_id":     {c.Get("client_id")},
		"scope":         {"openid"},
		"state":         {st.State},
		"prompt":        {"consent"},
	}
	return "https://login.dingtalk.com/oauth2/auth?" + q.Encode()
}

func dingtalkCorpToken(ctx context.Context, c Connector) (string, error) {
	return tokens.get("dingtalk:"+c.Get("client_id"), func() (string, time.Duration, error) {
		var out struct {
			AccessToken string `json:"accessToken"`
			ExpireIn    int    `json:"expireIn"`
		}
		err := do(ctx, request{url: dingtalkAPI + "/v1.0/oauth2/accessToken", json: map[string]string{
			"appKey": c.Get("client_id"), "appSecret": c.Get("client_secret"),
		}}, &out)
		if err == nil && out.AccessToken == "" {
			err = errors.New("dingtalk returned no app token")
		}
		return out.AccessToken, time.Duration(out.ExpireIn) * time.Second, err
	})
}

func dingtalkOAPICall(ctx context.Context, c Connector, path string, body any, out any) error {
	token, err := dingtalkCorpToken(ctx, c)
	if err != nil {
		return err
	}
	return do(ctx, request{url: dingtalkOAPI + path + "?" + url.Values{"access_token": {token}}.Encode(), json: body}, out)
}

func dingtalkFinish(ctx context.Context, c Connector, code string) (Identity, error) {
	if code == "" {
		return Identity{}, ErrDenied
	}
	var token struct {
		AccessToken string `json:"accessToken"`
	}
	err := do(ctx, request{url: dingtalkAPI + "/v1.0/oauth2/userAccessToken", json: map[string]string{
		"clientId": c.Get("client_id"), "clientSecret": c.Get("client_secret"), "code": code, "grantType": "authorization_code",
	}}, &token)
	if err != nil {
		return Identity{}, fmt.Errorf("exchanging the sign-in code: %w", err)
	}
	var me struct {
		Nick    string `json:"nick"`
		UnionID string `json:"unionId"`
		Email   string `json:"email"`
	}
	header := http.Header{"x-acs-dingtalk-access-token": {token.AccessToken}}
	if err := do(ctx, request{url: dingtalkAPI + "/v1.0/contact/users/me", header: header}, &me); err != nil {
		return Identity{}, err
	}
	// The company's user ID is what its directory knows; someone outside
	// the company has none.
	var who struct {
		dingtalkEnvelope
		Result struct {
			UserID string `json:"userid"`
		} `json:"result"`
	}
	if err := dingtalkOAPICall(ctx, c, "/topapi/user/getbyunionid", map[string]string{"unionid": me.UnionID}, &who); err != nil {
		return Identity{}, err
	}
	if who.ErrCode != 0 || who.Result.UserID == "" {
		return Identity{}, ErrDenied
	}
	id := Identity{ExternalID: "dingtalk:" + who.Result.UserID, Name: me.Nick, Email: me.Email, EmailVerified: me.Email != ""}
	var user struct {
		dingtalkEnvelope
		Result struct {
			Name     string `json:"name"`
			OrgEmail string `json:"org_email"`
		} `json:"result"`
	}
	if dingtalkOAPICall(ctx, c, "/topapi/v2/user/get", map[string]string{"userid": who.Result.UserID}, &user) == nil && user.ErrCode == 0 {
		id.Name = firstNonEmpty(user.Result.Name, id.Name)
		if user.Result.OrgEmail != "" {
			id.Email, id.EmailVerified = user.Result.OrgEmail, true
		}
	}
	return id, nil
}

func dingtalkDirectory(ctx context.Context, c Connector) ([]Person, error) {
	names := map[int64]string{}
	queue := []int64{1}
	ids := []int64{1}
	for len(queue) > 0 && len(ids) < 5000 {
		parent := queue[0]
		queue = queue[1:]
		var out struct {
			dingtalkEnvelope
			Result []struct {
				ID   int64  `json:"dept_id"`
				Name string `json:"name"`
			} `json:"result"`
		}
		if err := dingtalkOAPICall(ctx, c, "/topapi/v2/department/listsub", map[string]int64{"dept_id": parent}, &out); err != nil {
			return nil, err
		}
		if err := out.err("reading departments"); err != nil {
			tokens.forget("dingtalk:" + c.Get("client_id"))
			return nil, err
		}
		for _, d := range out.Result {
			names[d.ID] = d.Name
			queue = append(queue, d.ID)
			ids = append(ids, d.ID)
		}
	}
	var people []Person
	for _, dept := range ids {
		cursor := int64(0)
		for range 1000 {
			var out struct {
				dingtalkEnvelope
				Result struct {
					HasMore    bool  `json:"has_more"`
					NextCursor int64 `json:"next_cursor"`
					List       []struct {
						UserID   string  `json:"userid"`
						Name     string  `json:"name"`
						Email    string  `json:"email"`
						OrgEmail string  `json:"org_email"`
						Active   bool    `json:"active"`
						Depts    []int64 `json:"dept_id_list"`
					} `json:"list"`
				} `json:"result"`
			}
			body := map[string]int64{"dept_id": dept, "cursor": cursor, "size": 100}
			if err := dingtalkOAPICall(ctx, c, "/topapi/v2/user/list", body, &out); err != nil {
				return nil, err
			}
			if err := out.err("reading people"); err != nil {
				return nil, err
			}
			for _, u := range out.Result.List {
				p := Person{ID: u.UserID, Email: firstNonEmpty(u.OrgEmail, u.Email), Name: u.Name, Active: u.Active}
				if len(u.Depts) > 0 {
					p.Department = names[u.Depts[0]]
				}
				people = append(people, p)
			}
			if !out.Result.HasMore {
				break
			}
			cursor = out.Result.NextCursor
		}
	}
	return people, nil
}
