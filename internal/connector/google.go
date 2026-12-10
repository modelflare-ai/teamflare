package connector

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type googleServiceAccount struct {
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
	TokenURI    string `json:"token_uri"`
}

// googleToken signs a service-account assertion acting as the admin, with
// read-only access to the user directory (domain-wide delegation).
func googleToken(ctx context.Context, c Connector) (string, error) {
	var sa googleServiceAccount
	if err := json.Unmarshal([]byte(c.Get("service_account_json")), &sa); err != nil || sa.ClientEmail == "" || sa.PrivateKey == "" {
		return "", errors.New("the service account key is not a Google service account JSON key")
	}
	if sa.TokenURI == "" {
		sa.TokenURI = "https://oauth2.googleapis.com/token"
	}
	if !strings.HasPrefix(sa.TokenURI, "https://") {
		return "", errors.New("the service account's token_uri must be https")
	}
	return tokens.get("google:"+sa.ClientEmail+":"+c.Get("admin_email"), func() (string, time.Duration, error) {
		block, _ := pem.Decode([]byte(sa.PrivateKey))
		if block == nil {
			return "", 0, errors.New("the service account's private key is unreadable")
		}
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return "", 0, errors.New("the service account's private key is unreadable")
		}
		key, ok := parsed.(*rsa.PrivateKey)
		if !ok {
			return "", 0, errors.New("the service account's private key is not RSA")
		}
		now := time.Now()
		header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
		claims, _ := json.Marshal(map[string]any{
			"iss":   sa.ClientEmail,
			"sub":   c.Get("admin_email"),
			"scope": "https://www.googleapis.com/auth/admin.directory.user.readonly",
			"aud":   sa.TokenURI,
			"iat":   now.Unix(),
			"exp":   now.Add(time.Hour).Unix(),
		})
		signing := header + "." + base64.RawURLEncoding.EncodeToString(claims)
		digest := sha256.Sum256([]byte(signing))
		sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
		if err != nil {
			return "", 0, err
		}
		var out struct {
			AccessToken string `json:"access_token"`
			ExpiresIn   int    `json:"expires_in"`
		}
		form := url.Values{
			"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
			"assertion":  {signing + "." + base64.RawURLEncoding.EncodeToString(sig)},
		}
		if err := do(ctx, request{url: sa.TokenURI, form: form}, &out); err != nil {
			return "", 0, err
		}
		return out.AccessToken, time.Duration(out.ExpiresIn) * time.Second, nil
	})
}

func googleDirectory(ctx context.Context, c Connector) ([]Person, error) {
	token, err := googleToken(ctx, c)
	if err != nil {
		return nil, err
	}
	header := http.Header{"Authorization": {"Bearer " + token}}
	var people []Person
	pageToken := ""
	for range 2000 {
		q := url.Values{"customer": {"my_customer"}, "maxResults": {"500"}, "projection": {"full"}}
		if pageToken != "" {
			q.Set("pageToken", pageToken)
		}
		var out struct {
			Users []struct {
				ID           string `json:"id"`
				PrimaryEmail string `json:"primaryEmail"`
				Name         struct {
					FullName string `json:"fullName"`
				} `json:"name"`
				Suspended     bool   `json:"suspended"`
				Archived      bool   `json:"archived"`
				OrgUnitPath   string `json:"orgUnitPath"`
				Organizations []struct {
					Department string `json:"department"`
					Primary    bool   `json:"primary"`
				} `json:"organizations"`
			} `json:"users"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := do(ctx, request{url: "https://admin.googleapis.com/admin/directory/v1/users?" + q.Encode(), header: header}, &out); err != nil {
			return nil, err
		}
		for _, u := range out.Users {
			p := Person{ID: u.ID, Email: u.PrimaryEmail, Name: u.Name.FullName, Active: !u.Suspended && !u.Archived}
			for _, o := range u.Organizations {
				if o.Department != "" && (o.Primary || p.Department == "") {
					p.Department = o.Department
				}
			}
			if p.Department == "" && u.OrgUnitPath != "" && u.OrgUnitPath != "/" {
				p.Department = u.OrgUnitPath[strings.LastIndex(u.OrgUnitPath, "/")+1:]
			}
			people = append(people, p)
		}
		if out.NextPageToken == "" {
			return people, nil
		}
		pageToken = out.NextPageToken
	}
	return nil, errors.New("the directory has too many pages")
}
