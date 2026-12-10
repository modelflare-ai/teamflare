package scim

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/modelflare-ai/teamflare/internal/modelflare"
)

// Groups are departments. A member belongs to at most one department, so
// adding someone to a group moves them out of their previous one.

func (s *Server) groupResource(d modelflare.Department, members []modelflare.Member) map[string]any {
	list := []map[string]string{}
	for _, m := range members {
		if m.DepartmentID == d.ID && m.Role != "owner" {
			list = append(list, map[string]string{"value": strconv.Itoa(m.ID), "display": m.Name})
		}
	}
	return map[string]any{
		"schemas":     []string{groupSchema},
		"id":          strconv.Itoa(d.ID),
		"displayName": d.Name,
		"members":     list,
		"meta":        map[string]string{"resourceType": "Group", "location": s.Base + "/Groups/" + strconv.Itoa(d.ID)},
	}
}

func (s *Server) findGroup(ctx context.Context, id string) (modelflare.Department, error) {
	list, err := s.API.Departments(ctx)
	if err != nil {
		return modelflare.Department{}, err
	}
	for _, d := range list {
		if strconv.Itoa(d.ID) == id {
			return d, nil
		}
	}
	return modelflare.Department{}, fail(http.StatusNotFound, "", "group %s not found", id)
}

func (s *Server) listGroups(ctx context.Context, r *http.Request) (any, error) {
	list, err := s.API.Departments(ctx)
	if err != nil {
		return nil, err
	}
	members, err := s.allMembers(ctx)
	if err != nil {
		return nil, err
	}
	match := func(modelflare.Department) bool { return true }
	if filter := r.URL.Query().Get("filter"); filter != "" {
		found := filterPattern.FindStringSubmatch(filter)
		if found == nil || !strings.EqualFold(strings.TrimSpace(found[1]), "displayName") {
			return nil, fail(http.StatusBadRequest, "invalidFilter", "only displayName eq filters are supported for groups")
		}
		value := strings.ReplaceAll(found[2], `\"`, `"`)
		match = func(d modelflare.Department) bool { return strings.EqualFold(d.Name, value) }
	}
	var out []map[string]any
	for _, d := range list {
		if match(d) {
			out = append(out, s.groupResource(d, members))
		}
	}
	start, count := listParams(r)
	return listBody(out, start, count), nil
}

func (s *Server) getGroup(ctx context.Context, id string) (any, error) {
	d, err := s.findGroup(ctx, id)
	if err != nil {
		return nil, err
	}
	members, err := s.allMembers(ctx)
	if err != nil {
		return nil, err
	}
	return s.groupResource(d, members), nil
}

type groupInput struct {
	DisplayName string `json:"displayName"`
	Members     []struct {
		Value string `json:"value"`
	} `json:"members"`
}

func (s *Server) createGroup(ctx context.Context, r *http.Request) (any, error) {
	var in groupInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.DisplayName)
	if name == "" {
		return nil, fail(http.StatusBadRequest, "invalidValue", "displayName is required")
	}
	list, err := s.API.Departments(ctx)
	if err != nil {
		return nil, err
	}
	for _, d := range list {
		if strings.EqualFold(d.Name, name) {
			return nil, fail(http.StatusConflict, "uniqueness", "group %s already exists", name)
		}
	}
	d, err := s.API.CreateDepartment(ctx, name)
	if err != nil {
		return nil, err
	}
	for _, m := range in.Members {
		if err := s.moveMember(ctx, m.Value, d.ID); err != nil {
			return nil, err
		}
	}
	return s.getGroup(ctx, strconv.Itoa(d.ID))
}

// moveMember puts a member the directory manages into a department, or out
// of every department when departmentID is 0.
func (s *Server) moveMember(ctx context.Context, memberID string, departmentID int) error {
	m, err := s.findUser(ctx, memberID)
	if err != nil {
		return err
	}
	defer s.changed()
	_, err = s.API.PatchMember(ctx, m.ID, modelflare.MemberPatch{DepartmentID: &departmentID})
	return err
}

var memberValuePath = regexp.MustCompile(`(?i)^members\[value eq "([^"]+)"\]$`)

// changeGroup handles PUT (full replace) and PATCH (operations).
func (s *Server) changeGroup(ctx context.Context, id string, r *http.Request) (any, error) {
	d, err := s.findGroup(ctx, id)
	if err != nil {
		return nil, err
	}
	rename := func(name string) error {
		name = strings.TrimSpace(name)
		if name == "" || name == d.Name {
			return nil
		}
		return s.API.Do(ctx, http.MethodPatch, "/departments/"+id, map[string]string{"name": name}, nil)
	}
	if r.Method == http.MethodPut {
		var in groupInput
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		if err := rename(in.DisplayName); err != nil {
			return nil, err
		}
		want := map[string]bool{}
		for _, m := range in.Members {
			want[m.Value] = true
			if err := s.moveMember(ctx, m.Value, d.ID); err != nil {
				return nil, err
			}
		}
		members, err := s.allMembers(ctx)
		if err != nil {
			return nil, err
		}
		for _, m := range members {
			if m.DepartmentID == d.ID && !want[strconv.Itoa(m.ID)] && s.owns(m) {
				if err := s.moveMember(ctx, strconv.Itoa(m.ID), 0); err != nil {
					return nil, err
				}
			}
		}
		return s.getGroup(ctx, id)
	}
	var req patchRequest
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	for _, op := range req.Operations {
		kind := strings.ToLower(op.Op)
		path := strings.TrimSpace(op.Path)
		var values []struct {
			Value string `json:"value"`
		}
		_ = json.Unmarshal(op.Value, &values)
		switch {
		case strings.EqualFold(path, "displayName"):
			var name string
			_ = json.Unmarshal(op.Value, &name)
			if err := rename(name); err != nil {
				return nil, err
			}
		case path == "" && kind != "remove":
			var in groupInput
			_ = json.Unmarshal(op.Value, &in)
			if err := rename(in.DisplayName); err != nil {
				return nil, err
			}
		case strings.EqualFold(path, "members") && kind == "remove":
			for _, v := range values {
				if err := s.moveMember(ctx, v.Value, 0); err != nil {
					return nil, err
				}
			}
		case strings.EqualFold(path, "members"):
			for _, v := range values {
				if err := s.moveMember(ctx, v.Value, d.ID); err != nil {
					return nil, err
				}
			}
		case memberValuePath.MatchString(path) && kind == "remove":
			if err := s.moveMember(ctx, memberValuePath.FindStringSubmatch(path)[1], 0); err != nil {
				return nil, err
			}
		}
	}
	return s.getGroup(ctx, id)
}

func (s *Server) deleteGroup(ctx context.Context, id string) error {
	if _, err := s.findGroup(ctx, id); err != nil {
		return err
	}
	defer s.changed()
	return s.API.Do(ctx, http.MethodDelete, "/departments/"+id, nil, nil)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
