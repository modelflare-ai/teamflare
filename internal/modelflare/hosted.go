package modelflare

import (
	"context"
	"net/url"
	"strconv"
)

// The calls only Modelflare's own hosted Teamflare service can make, with
// the hosted key: finding which enterprise someone belongs to. Enterprises
// are opened on Modelflare after review, never from the console.

// Membership is a person's enterprise and their place in it.
type Membership struct {
	Enterprise struct {
		ID        int    `json:"id"`
		Name      string `json:"name"`
		KeyPrefix string `json:"key_prefix"`
	} `json:"enterprise"`
	Member Member `json:"member"`
}

// Person names someone by Modelflare user ID (from modelflare.dev) or by
// OIDC subject (signed in with Modelflare).
type Person struct {
	UserID  int
	Subject string
}

// HostedMembership returns the person's enterprise. Modelflare answers
// member_not_found for people without one, and teamflare_preview while
// Teamflare is not yet open to their enterprise.
func (c *Client) HostedMembership(ctx context.Context, p Person) (*Membership, error) {
	q := url.Values{}
	if p.UserID > 0 {
		q.Set("user_id", strconv.Itoa(p.UserID))
	} else {
		q.Set("subject", p.Subject)
	}
	var m Membership
	if err := c.Get(ctx, "/hosted/membership", q, &m); err != nil {
		return nil, err
	}
	return &m, nil
}
