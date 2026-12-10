package modelflare

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

// AllMembers lists every member of the enterprise.
func (c *Client) AllMembers(ctx context.Context) ([]Member, error) {
	var out []Member
	for page := 1; page <= 200; page++ {
		var p Page[Member]
		q := url.Values{"page": {strconv.Itoa(page)}, "page_size": {"100"}}
		if err := c.Get(ctx, "/members", q, &p); err != nil {
			return nil, err
		}
		out = append(out, p.Items...)
		if len(p.Items) < 100 || len(out) >= p.Total {
			break
		}
	}
	return out, nil
}

// Departments lists the enterprise's departments.
func (c *Client) Departments(ctx context.Context) ([]Department, error) {
	var list List[Department]
	if err := c.Get(ctx, "/departments", nil, &list); err != nil {
		return nil, err
	}
	return list.Items, nil
}

// MemberCreate adds a person from the company directory.
type MemberCreate struct {
	ExternalID   string `json:"external_id"`
	Name         string `json:"name"`
	Email        string `json:"email,omitempty"`
	DepartmentID int    `json:"department_id,omitempty"`
}

// CreateMember adds a directory member. The account can only be reached
// through this console.
func (c *Client) CreateMember(ctx context.Context, in MemberCreate) (Member, error) {
	var m Member
	err := c.Do(ctx, http.MethodPost, "/members", in, &m)
	return m, err
}

// MemberPatch changes the fields that are set.
type MemberPatch struct {
	Name         *string `json:"name,omitempty"`
	Email        *string `json:"email,omitempty"`
	ExternalID   *string `json:"external_id,omitempty"`
	DepartmentID *int    `json:"department_id,omitempty"`
}

// PatchMember updates a member.
func (c *Client) PatchMember(ctx context.Context, id int, in MemberPatch) (Member, error) {
	var m Member
	err := c.Do(ctx, http.MethodPatch, "/members/"+strconv.Itoa(id), in, &m)
	return m, err
}

// SetMemberEnabled disables or re-enables a member. Disabling stops every
// key of theirs at once.
func (c *Client) SetMemberEnabled(ctx context.Context, id int, enabled bool) (Member, error) {
	action := "/disable"
	if enabled {
		action = "/enable"
	}
	var m Member
	err := c.Do(ctx, http.MethodPost, "/members/"+strconv.Itoa(id)+action, nil, &m)
	return m, err
}

// CreateDepartment adds a department with the name.
func (c *Client) CreateDepartment(ctx context.Context, name string) (Department, error) {
	var d Department
	err := c.Do(ctx, http.MethodPost, "/departments", map[string]string{"name": name}, &d)
	return d, err
}
