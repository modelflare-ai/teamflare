// Package scim serves SCIM 2.0 (RFC 7643, 7644) so Okta, Microsoft Entra
// ID and other directories can push people and groups to the console.
// Users are Modelflare members; groups are departments. Removing or
// deactivating a user disables the member, which stops their keys at once.
package scim

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelflare-ai/teamflare/internal/dirsync"
	"github.com/modelflare-ai/teamflare/internal/modelflare"
)

const (
	userSchema       = "urn:ietf:params:scim:schemas:core:2.0:User"
	groupSchema      = "urn:ietf:params:scim:schemas:core:2.0:Group"
	enterpriseSchema = "urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"
	listSchema       = "urn:ietf:params:scim:api:messages:2.0:ListResponse"
	patchSchema      = "urn:ietf:params:scim:api:messages:2.0:PatchOp"
	errorSchema      = "urn:ietf:params:scim:api:messages:2.0:Error"
)

// API is the part of the Admin API SCIM needs.
type API interface {
	dirsync.API
	Do(ctx context.Context, method, path string, body, out any) error
}

// Server answers one directory's SCIM requests for one enterprise.
type Server struct {
	API API
	// Type namespaces the directory's IDs on members ("okta", "entra",
	// "scim").
	Type string
	// Base is the public URL of the SCIM root, for resource locations.
	Base string

	mu      sync.Mutex
	members []modelflare.Member
	loaded  time.Time
}

type scimError struct {
	status   int
	scimType string
	detail   string
}

func (e *scimError) Error() string { return e.detail }

func fail(status int, scimType, format string, args ...any) error {
	return &scimError{status: status, scimType: scimType, detail: fmt.Sprintf(format, args...)}
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/scim+json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func writeErr(w http.ResponseWriter, err error) {
	var se *scimError
	if !errors.As(err, &se) {
		var apiErr *modelflare.APIError
		switch {
		case errors.As(err, &apiErr) && apiErr.Status == http.StatusConflict:
			se = &scimError{status: http.StatusConflict, scimType: "uniqueness", detail: apiErr.Message}
		case errors.As(err, &apiErr) && apiErr.Status < 500:
			se = &scimError{status: http.StatusBadRequest, scimType: "invalidValue", detail: apiErr.Message}
		default:
			se = &scimError{status: http.StatusBadGateway, detail: "Modelflare did not answer; retry later"}
		}
	}
	body := map[string]any{"schemas": []string{errorSchema}, "status": strconv.Itoa(se.status), "detail": se.detail}
	if se.scimType != "" {
		body["scimType"] = se.scimType
	}
	write(w, se.status, body)
}

// ServeHTTP serves a request whose path is relative to the SCIM root, such
// as "/Users/12". The caller has authenticated it.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.Trim(r.URL.Path, "/")
	parts := strings.Split(path, "/")
	ctx := r.Context()
	var (
		status = http.StatusOK
		out    any
		err    error
	)
	switch {
	case path == "ServiceProviderConfig":
		out = serviceProviderConfig()
	case path == "ResourceTypes":
		out = resourceTypes()
	case path == "Schemas":
		out = map[string]any{"schemas": []string{listSchema}, "totalResults": 0, "Resources": []any{}}
	case parts[0] == "Users" && len(parts) == 1 && r.Method == http.MethodGet:
		out, err = s.listUsers(ctx, r)
	case parts[0] == "Users" && len(parts) == 1 && r.Method == http.MethodPost:
		status = http.StatusCreated
		out, err = s.createUser(ctx, r)
	case parts[0] == "Users" && len(parts) == 2:
		switch r.Method {
		case http.MethodGet:
			out, err = s.getUser(ctx, parts[1])
		case http.MethodPut:
			out, err = s.replaceUser(ctx, parts[1], r)
		case http.MethodPatch:
			out, err = s.patchUser(ctx, parts[1], r)
		case http.MethodDelete:
			status, err = http.StatusNoContent, s.deleteUser(ctx, parts[1])
		default:
			err = fail(http.StatusMethodNotAllowed, "", "method not allowed")
		}
	case parts[0] == "Groups" && len(parts) == 1 && r.Method == http.MethodGet:
		out, err = s.listGroups(ctx, r)
	case parts[0] == "Groups" && len(parts) == 1 && r.Method == http.MethodPost:
		status = http.StatusCreated
		out, err = s.createGroup(ctx, r)
	case parts[0] == "Groups" && len(parts) == 2:
		switch r.Method {
		case http.MethodGet:
			out, err = s.getGroup(ctx, parts[1])
		case http.MethodPut, http.MethodPatch:
			out, err = s.changeGroup(ctx, parts[1], r)
		case http.MethodDelete:
			status, err = http.StatusNoContent, s.deleteGroup(ctx, parts[1])
		default:
			err = fail(http.StatusMethodNotAllowed, "", "method not allowed")
		}
	default:
		err = fail(http.StatusNotFound, "", "no such SCIM resource")
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, status, out)
}

func serviceProviderConfig() map[string]any {
	return map[string]any{
		"schemas":        []string{"urn:ietf:params:scim:schemas:core:2.0:ServiceProviderConfig"},
		"patch":          map[string]bool{"supported": true},
		"bulk":           map[string]any{"supported": false, "maxOperations": 0, "maxPayloadSize": 0},
		"filter":         map[string]any{"supported": true, "maxResults": 200},
		"changePassword": map[string]bool{"supported": false},
		"sort":           map[string]bool{"supported": false},
		"etag":           map[string]bool{"supported": false},
		"authenticationSchemes": []map[string]any{{
			"type": "oauthbearertoken", "name": "Bearer token", "description": "The token the Teamflare console showed when the directory was connected.",
		}},
	}
}

func resourceTypes() map[string]any {
	types := []map[string]any{
		{"schemas": []string{"urn:ietf:params:scim:schemas:core:2.0:ResourceType"}, "id": "User", "name": "User", "endpoint": "/Users", "schema": userSchema,
			"schemaExtensions": []map[string]any{{"schema": enterpriseSchema, "required": false}}},
		{"schemas": []string{"urn:ietf:params:scim:schemas:core:2.0:ResourceType"}, "id": "Group", "name": "Group", "endpoint": "/Groups", "schema": groupSchema},
	}
	return map[string]any{"schemas": []string{listSchema}, "totalResults": len(types), "Resources": types}
}

// allMembers lists members, reusing a listing from the last few seconds:
// a directory's first push sends hundreds of requests in a row.
func (s *Server) allMembers(ctx context.Context) ([]modelflare.Member, error) {
	s.mu.Lock()
	if s.members != nil && time.Since(s.loaded) < 10*time.Second {
		out := s.members
		s.mu.Unlock()
		return out, nil
	}
	s.mu.Unlock()
	members, err := s.API.AllMembers(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.members, s.loaded = members, time.Now()
	s.mu.Unlock()
	return members, nil
}

func (s *Server) changed() {
	s.mu.Lock()
	s.members = nil
	s.mu.Unlock()
}

func (s *Server) prefix() string { return s.Type + ":" }

func (s *Server) owns(m modelflare.Member) bool { return strings.HasPrefix(m.ExternalID, s.prefix()) }

func (s *Server) departmentNames(ctx context.Context) (map[int]string, error) {
	list, err := s.API.Departments(ctx)
	if err != nil {
		return nil, err
	}
	names := map[int]string{}
	for _, d := range list {
		names[d.ID] = d.Name
	}
	return names, nil
}

func (s *Server) userResource(m modelflare.Member, departments map[int]string) map[string]any {
	email := firstNonEmpty(m.ContactEmail, m.Email)
	externalID := strings.TrimPrefix(m.ExternalID, s.prefix())
	res := map[string]any{
		"schemas":     []string{userSchema, enterpriseSchema},
		"id":          strconv.Itoa(m.ID),
		"userName":    firstNonEmpty(email, externalID, strconv.Itoa(m.ID)),
		"displayName": m.Name,
		"name":        map[string]string{"formatted": m.Name},
		"active":      m.Status == "active",
		"meta": map[string]string{
			"resourceType": "User",
			"location":     s.Base + "/Users/" + strconv.Itoa(m.ID),
		},
	}
	if externalID != "" && s.owns(m) {
		res["externalId"] = externalID
	}
	if email != "" {
		res["emails"] = []map[string]any{{"value": email, "primary": true, "type": "work"}}
	}
	if name := departments[m.DepartmentID]; name != "" {
		res[enterpriseSchema] = map[string]string{"department": name}
	}
	return res
}

var filterPattern = regexp.MustCompile(`^\s*([A-Za-z.:\[\]"= 0-9]+?)\s+eq\s+"((?:[^"\\]|\\.)*)"\s*$`)

func listParams(r *http.Request) (start, count int) {
	start, _ = strconv.Atoi(r.URL.Query().Get("startIndex"))
	count, err := strconv.Atoi(r.URL.Query().Get("count"))
	if start < 1 {
		start = 1
	}
	if err != nil || count < 0 || count > 200 {
		count = 200
	}
	return start, count
}

func listBody(resources []map[string]any, start, count int) map[string]any {
	total := len(resources)
	from := min(start-1, total)
	to := min(from+count, total)
	page := resources[from:to]
	if page == nil {
		page = []map[string]any{}
	}
	return map[string]any{
		"schemas": []string{listSchema}, "totalResults": total, "startIndex": start,
		"itemsPerPage": len(page), "Resources": page,
	}
}

func (s *Server) listUsers(ctx context.Context, r *http.Request) (any, error) {
	members, err := s.allMembers(ctx)
	if err != nil {
		return nil, err
	}
	departments, err := s.departmentNames(ctx)
	if err != nil {
		return nil, err
	}
	match := func(m modelflare.Member) bool { return s.owns(m) }
	if filter := r.URL.Query().Get("filter"); filter != "" {
		found := filterPattern.FindStringSubmatch(filter)
		if found == nil {
			return nil, fail(http.StatusBadRequest, "invalidFilter", "only 'attribute eq \"value\"' filters are supported")
		}
		attr := strings.ToLower(strings.TrimSpace(found[1]))
		value := strings.ReplaceAll(found[2], `\"`, `"`)
		switch {
		case attr == "username" || strings.HasPrefix(attr, "emails"):
			// A directory looking for someone before creating them may
			// find a member who joined by invitation and link them.
			match = func(m modelflare.Member) bool {
				if m.ExternalID != "" && !s.owns(m) {
					return false
				}
				return strings.EqualFold(m.Email, value) || strings.EqualFold(m.ContactEmail, value) ||
					m.ExternalID == s.prefix()+value
			}
		case attr == "externalid":
			match = func(m modelflare.Member) bool { return m.ExternalID == s.prefix()+value }
		case attr == "id":
			match = func(m modelflare.Member) bool { return strconv.Itoa(m.ID) == value }
		default:
			return nil, fail(http.StatusBadRequest, "invalidFilter", "filtering on %s is not supported", found[1])
		}
	}
	var out []map[string]any
	for _, m := range members {
		if m.Role != "owner" && match(m) {
			out = append(out, s.userResource(m, departments))
		}
	}
	start, count := listParams(r)
	return listBody(out, start, count), nil
}

// findUser returns a member the directory may manage: one it created or
// linked, or one it is linking now through the user's email.
func (s *Server) findUser(ctx context.Context, id string) (modelflare.Member, error) {
	members, err := s.allMembers(ctx)
	if err != nil {
		return modelflare.Member{}, err
	}
	for _, m := range members {
		if strconv.Itoa(m.ID) == id && m.Role != "owner" && (s.owns(m) || m.ExternalID == "") {
			return m, nil
		}
	}
	return modelflare.Member{}, fail(http.StatusNotFound, "", "user %s not found", id)
}

func (s *Server) getUser(ctx context.Context, id string) (any, error) {
	m, err := s.findUser(ctx, id)
	if err != nil {
		return nil, err
	}
	departments, err := s.departmentNames(ctx)
	if err != nil {
		return nil, err
	}
	return s.userResource(m, departments), nil
}

// userInput is what a directory sends about a user.
type userInput struct {
	UserName    string `json:"userName"`
	ExternalID  string `json:"externalId"`
	DisplayName string `json:"displayName"`
	Name        struct {
		Formatted  string `json:"formatted"`
		GivenName  string `json:"givenName"`
		FamilyName string `json:"familyName"`
	} `json:"name"`
	Emails []struct {
		Value   string `json:"value"`
		Primary bool   `json:"primary"`
	} `json:"emails"`
	Active     *flexBool `json:"active"`
	Enterprise struct {
		Department string `json:"department"`
	} `json:"urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"`
}

// flexBool reads true, "true" and "True": Entra sends booleans as strings.
type flexBool bool

func (b *flexBool) UnmarshalJSON(data []byte) error {
	switch strings.ToLower(strings.Trim(string(data), `"`)) {
	case "true":
		*b = true
	case "false":
		*b = false
	default:
		return fmt.Errorf("not a boolean: %s", data)
	}
	return nil
}

func (u userInput) name() string {
	if n := strings.TrimSpace(u.DisplayName); n != "" {
		return n
	}
	if n := strings.TrimSpace(u.Name.Formatted); n != "" {
		return n
	}
	return strings.TrimSpace(strings.TrimSpace(u.Name.GivenName) + " " + strings.TrimSpace(u.Name.FamilyName))
}

func (u userInput) email() string {
	for _, e := range u.Emails {
		if e.Primary && strings.Contains(e.Value, "@") {
			return strings.ToLower(strings.TrimSpace(e.Value))
		}
	}
	for _, e := range u.Emails {
		if strings.Contains(e.Value, "@") {
			return strings.ToLower(strings.TrimSpace(e.Value))
		}
	}
	if strings.Contains(u.UserName, "@") {
		return strings.ToLower(strings.TrimSpace(u.UserName))
	}
	return ""
}

func (u userInput) externalID() string {
	return firstNonEmpty(u.ExternalID, u.UserName)
}

func decode(r *http.Request, v any) error {
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v); err != nil {
		return fail(http.StatusBadRequest, "invalidSyntax", "the request body is not valid JSON")
	}
	return nil
}

func (s *Server) createUser(ctx context.Context, r *http.Request) (any, error) {
	var in userInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	ext := in.externalID()
	if ext == "" {
		return nil, fail(http.StatusBadRequest, "invalidValue", "userName is required")
	}
	members, err := s.allMembers(ctx)
	if err != nil {
		return nil, err
	}
	email := in.email()
	for _, m := range members {
		if m.ExternalID == s.prefix()+ext {
			return nil, fail(http.StatusConflict, "uniqueness", "user %s already exists", ext)
		}
	}
	// Someone who already joined by invitation is linked rather than added
	// a second time.
	for _, m := range members {
		if email != "" && m.ExternalID == "" && m.Role != "owner" && (strings.EqualFold(m.Email, email) || strings.EqualFold(m.ContactEmail, email)) {
			return s.apply(ctx, m, in, true)
		}
	}
	depts, err := dirsync.NewDepartments(ctx, s.API)
	if err != nil {
		return nil, err
	}
	deptID, _ := depts.Ensure(ctx, in.Enterprise.Department)
	m, err := s.API.CreateMember(ctx, modelflare.MemberCreate{
		ExternalID: s.prefix() + ext, Name: firstNonEmpty(in.name(), email, ext), Email: email, DepartmentID: deptID,
	})
	s.changed()
	if err != nil {
		return nil, err
	}
	if in.Active != nil && !bool(*in.Active) {
		if m, err = s.API.SetMemberEnabled(ctx, m.ID, false); err != nil {
			return nil, err
		}
	}
	departments, err := s.departmentNames(ctx)
	if err != nil {
		return nil, err
	}
	return s.userResource(m, departments), nil
}

// apply writes a user's attributes onto a member. link also stores the
// directory's ID on them.
func (s *Server) apply(ctx context.Context, m modelflare.Member, in userInput, link bool) (any, error) {
	defer s.changed()
	var patch modelflare.MemberPatch
	if link || (in.ExternalID != "" && m.ExternalID != s.prefix()+in.ExternalID) {
		if ext := in.externalID(); ext != "" {
			value := s.prefix() + ext
			patch.ExternalID = &value
		}
	}
	if name := in.name(); name != "" {
		patch.Name = &name
	}
	if email := in.email(); email != "" {
		patch.Email = &email
	}
	if dept := strings.TrimSpace(in.Enterprise.Department); dept != "" {
		depts, err := dirsync.NewDepartments(ctx, s.API)
		if err != nil {
			return nil, err
		}
		if id, err := depts.Ensure(ctx, dept); err == nil && id > 0 {
			patch.DepartmentID = &id
		}
	}
	updated, err := s.API.PatchMember(ctx, m.ID, patch)
	if err != nil {
		return nil, err
	}
	if in.Active != nil {
		active := bool(*in.Active)
		if active != (updated.Status == "active") {
			if updated, err = s.API.SetMemberEnabled(ctx, m.ID, active); err != nil {
				return nil, err
			}
		}
	}
	departments, err := s.departmentNames(ctx)
	if err != nil {
		return nil, err
	}
	return s.userResource(updated, departments), nil
}

func (s *Server) replaceUser(ctx context.Context, id string, r *http.Request) (any, error) {
	m, err := s.findUser(ctx, id)
	if err != nil {
		return nil, err
	}
	var in userInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return s.apply(ctx, m, in, m.ExternalID == "")
}

type patchRequest struct {
	Operations []struct {
		Op    string          `json:"op"`
		Path  string          `json:"path"`
		Value json.RawMessage `json:"value"`
	} `json:"Operations"`
}

// patchUser turns PATCH operations into the same attributes PUT carries.
func (s *Server) patchUser(ctx context.Context, id string, r *http.Request) (any, error) {
	m, err := s.findUser(ctx, id)
	if err != nil {
		return nil, err
	}
	var req patchRequest
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	var in userInput
	for _, op := range req.Operations {
		kind := strings.ToLower(op.Op)
		if kind != "replace" && kind != "add" {
			continue
		}
		path := strings.ToLower(strings.TrimSpace(op.Path))
		if path == "" {
			// A value object holds attributes by name.
			if err := json.Unmarshal(op.Value, &in); err != nil {
				return nil, fail(http.StatusBadRequest, "invalidValue", "cannot read the patch value")
			}
			continue
		}
		var text string
		_ = json.Unmarshal(op.Value, &text)
		switch {
		case path == "active":
			var b flexBool
			if err := b.UnmarshalJSON(op.Value); err != nil {
				return nil, fail(http.StatusBadRequest, "invalidValue", "active must be a boolean")
			}
			in.Active = &b
		case path == "displayname" || path == "name.formatted":
			in.DisplayName = text
		case path == "name.givenname":
			in.Name.GivenName = text
		case path == "name.familyname":
			in.Name.FamilyName = text
		case path == "username":
			in.UserName = text
		case path == "externalid":
			in.ExternalID = text
		case strings.HasPrefix(path, "emails"):
			if text != "" {
				in.Emails = append(in.Emails, struct {
					Value   string `json:"value"`
					Primary bool   `json:"primary"`
				}{Value: text, Primary: true})
			} else {
				var list userInput
				_ = json.Unmarshal([]byte(`{"emails":`+string(op.Value)+`}`), &list)
				in.Emails = append(in.Emails, list.Emails...)
			}
		case strings.HasSuffix(path, ":department") || path == strings.ToLower(enterpriseSchema)+":department":
			in.Enterprise.Department = text
		}
	}
	if in.Name.GivenName != "" || in.Name.FamilyName != "" {
		if in.DisplayName == "" {
			in.DisplayName = strings.TrimSpace(in.Name.GivenName + " " + in.Name.FamilyName)
		}
	}
	return s.apply(ctx, m, in, m.ExternalID == "")
}

func (s *Server) deleteUser(ctx context.Context, id string) error {
	m, err := s.findUser(ctx, id)
	if err != nil {
		return err
	}
	defer s.changed()
	if m.Status != "active" {
		return nil
	}
	_, err = s.API.SetMemberEnabled(ctx, m.ID, false)
	return err
}
