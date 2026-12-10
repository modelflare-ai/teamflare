package connector

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strconv"
	"time"
)

const wecomAPI = "https://qyapi.weixin.qq.com/cgi-bin"

type wecomEnvelope struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
}

func (e wecomEnvelope) err(what string) error {
	if e.ErrCode != 0 {
		return fmt.Errorf("%s: wecom error %d: %s", what, e.ErrCode, e.ErrMsg)
	}
	return nil
}

// wecomToken gets an access token for the corp ID and secret. Sign-in uses
// the app's secret; sync works best with the contacts-sync secret.
func wecomToken(ctx context.Context, c Connector) (string, string, error) {
	sum := sha256.Sum256([]byte(c.Get("secret")))
	key := "wecom:" + c.Get("corp_id") + ":" + hex.EncodeToString(sum[:4])
	token, err := tokens.get(key, func() (string, time.Duration, error) {
		var out struct {
			wecomEnvelope
			Token   string `json:"access_token"`
			Expires int    `json:"expires_in"`
		}
		q := url.Values{"corpid": {c.Get("corp_id")}, "corpsecret": {c.Get("secret")}}
		err := do(ctx, request{url: wecomAPI + "/gettoken?" + q.Encode()}, &out)
		if err == nil {
			err = out.err("getting an app token")
		}
		return out.Token, time.Duration(out.Expires) * time.Second, err
	})
	return token, key, err
}

func wecomBegin(c Connector, ep Endpoints, st LoginState) string {
	q := url.Values{
		"login_type":   {"CorpApp"},
		"appid":        {c.Get("corp_id")},
		"agentid":      {c.Get("agent_id")},
		"redirect_uri": {ep.Redirect},
		"state":        {st.State},
	}
	return "https://login.work.weixin.qq.com/wwlogin/sso/login?" + q.Encode()
}

func wecomFinish(ctx context.Context, c Connector, code string) (Identity, error) {
	if code == "" {
		return Identity{}, ErrDenied
	}
	token, key, err := wecomToken(ctx, c)
	if err != nil {
		return Identity{}, err
	}
	var who struct {
		wecomEnvelope
		UserID string `json:"userid"`
	}
	q := url.Values{"access_token": {token}, "code": {code}}
	if err := do(ctx, request{url: wecomAPI + "/auth/getuserinfo?" + q.Encode()}, &who); err != nil {
		return Identity{}, err
	}
	if who.ErrCode == 40014 || who.ErrCode == 42001 {
		tokens.forget(key)
	}
	if err := who.err("reading who signed in"); err != nil {
		return Identity{}, err
	}
	if who.UserID == "" {
		// Someone outside the company scanned the code.
		return Identity{}, ErrDenied
	}
	id := Identity{ExternalID: "wecom:" + who.UserID, Name: who.UserID}
	var user struct {
		wecomEnvelope
		Name    string `json:"name"`
		Email   string `json:"email"`
		BizMail string `json:"biz_mail"`
	}
	q = url.Values{"access_token": {token}, "userid": {who.UserID}}
	// Newer apps may not read names or emails; the user ID is enough to
	// match a synced member.
	if err := do(ctx, request{url: wecomAPI + "/user/get?" + q.Encode()}, &user); err == nil && user.ErrCode == 0 {
		id.Name = firstNonEmpty(user.Name, who.UserID)
		id.Email = firstNonEmpty(user.BizMail, user.Email)
		id.EmailVerified = id.Email != ""
	}
	return id, nil
}

func wecomDirectory(ctx context.Context, c Connector) ([]Person, error) {
	token, key, err := wecomToken(ctx, c)
	if err != nil {
		return nil, err
	}
	var depts struct {
		wecomEnvelope
		Department []struct {
			ID       int    `json:"id"`
			Name     string `json:"name"`
			ParentID int    `json:"parentid"`
		} `json:"department"`
	}
	if err := do(ctx, request{url: wecomAPI + "/department/list?" + url.Values{"access_token": {token}}.Encode()}, &depts); err != nil {
		return nil, err
	}
	if depts.ErrCode != 0 {
		tokens.forget(key)
		return nil, depts.err("reading departments")
	}
	names := map[int]string{}
	for _, d := range depts.Department {
		if d.ParentID != 0 {
			names[d.ID] = d.Name
		}
	}
	var people []Person
	for _, d := range depts.Department {
		var list struct {
			wecomEnvelope
			Users []struct {
				UserID         string `json:"userid"`
				Name           string `json:"name"`
				Email          string `json:"email"`
				BizMail        string `json:"biz_mail"`
				Status         int    `json:"status"`
				MainDepartment int    `json:"main_department"`
			} `json:"userlist"`
		}
		q := url.Values{"access_token": {token}, "department_id": {strconv.Itoa(d.ID)}}
		if err := do(ctx, request{url: wecomAPI + "/user/list?" + q.Encode()}, &list); err != nil {
			return nil, err
		}
		if err := list.err("reading people"); err != nil {
			return nil, err
		}
		for _, u := range list.Users {
			people = append(people, Person{
				ID:         u.UserID,
				Email:      firstNonEmpty(u.BizMail, u.Email),
				Name:       u.Name,
				Department: names[u.MainDepartment],
				// 2 is disabled, 5 has left.
				Active: u.Status != 2 && u.Status != 5,
			})
		}
	}
	return people, nil
}
