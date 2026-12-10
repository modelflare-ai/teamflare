package mfsource

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/modelflare-ai/teamflare/internal/modelflare"
	"github.com/modelflare-ai/teamflare/internal/source"
)

func (s *Source) UpdateMember(ctx context.Context, id string, in source.MemberUpdate) (source.Member, error) {
	n, err := parseID(id)
	if err != nil {
		return source.Member{}, err
	}
	body := map[string]any{}
	if in.Role != nil {
		body["role"] = *in.Role
	}
	if in.BudgetMode != nil {
		body["budget_mode"] = *in.BudgetMode
	}
	if in.BudgetLimitUSD != nil {
		body["budget_limit_usd"] = *in.BudgetLimitUSD
	}
	if in.DepartmentID != nil {
		department := 0
		if *in.DepartmentID != "" {
			if department, err = parseID(*in.DepartmentID); err != nil {
				return source.Member{}, err
			}
		}
		body["department_id"] = department
	}
	var m modelflare.Member
	if err := s.c.Do(ctx, http.MethodPatch, "/members/"+strconv.Itoa(n), body, &m); err != nil {
		return source.Member{}, mapErr(err)
	}
	return memberOf(m), nil
}

func (s *Source) SetMemberEnabled(ctx context.Context, id string, enabled bool) (source.Member, error) {
	n, err := parseID(id)
	if err != nil {
		return source.Member{}, err
	}
	action := "/disable"
	if enabled {
		action = "/enable"
	}
	var m modelflare.Member
	if err := s.c.Do(ctx, http.MethodPost, "/members/"+strconv.Itoa(n)+action, nil, &m); err != nil {
		return source.Member{}, mapErr(err)
	}
	return memberOf(m), nil
}

func (s *Source) InviteMember(ctx context.Context, in source.Invite) (source.Invitation, error) {
	body := map[string]any{
		"email":       in.Email,
		"role":        in.Role,
		"budget_mode": in.BudgetMode,
		"locale":      inviteLocale(source.Lang(ctx)),
	}
	if in.BudgetLimitUSD != nil {
		body["budget_limit_usd"] = *in.BudgetLimitUSD
	}
	var out struct {
		ID        int    `json:"id"`
		Email     string `json:"email"`
		Role      string `json:"role"`
		ExpiresAt int64  `json:"expires_at"`
	}
	if err := s.c.Do(ctx, http.MethodPost, "/invitations", body, &out); err != nil {
		return source.Invitation{}, err
	}
	return source.Invitation{ID: idString(out.ID), Email: out.Email, Role: out.Role, ExpiresAt: out.ExpiresAt}, nil
}

// inviteLocale picks the invitation email's language.
func inviteLocale(lang string) string {
	if lang == "zh-CN" {
		return "zh"
	}
	return "en"
}

func (s *Source) CreateKey(ctx context.Context, in source.KeyCreate) (source.CreatedKey, error) {
	// "" is an enterprise-wide key: Modelflare takes member 0.
	member := 0
	if in.MemberID != "" {
		var err error
		if member, err = parseID(in.MemberID); err != nil {
			return source.CreatedKey{}, err
		}
	}
	var out modelflare.CreatedKey
	body := keyLimitsBody(in.KeyLimits)
	keyRouteBody(body, in.KeyRoute)
	body["member_user_id"] = member
	body["name"] = in.Name
	if err := s.c.Do(ctx, http.MethodPost, "/keys", body, &out); err != nil {
		return source.CreatedKey{}, mapErr(err)
	}
	members, err := s.memberNames(ctx)
	if err != nil {
		return source.CreatedKey{}, err
	}
	return source.CreatedKey{Key: keyOf(out.Key, members), Secret: out.Secret}, nil
}

func (s *Source) UpdateKey(ctx context.Context, id string, in source.KeyUpdate) (source.APIKey, error) {
	n, err := parseID(id)
	if err != nil {
		return source.APIKey{}, err
	}
	body := keyLimitsBody(in.KeyLimits)
	keyRouteBody(body, in.KeyRoute)
	if in.Name != nil {
		body["name"] = *in.Name
	}
	if in.Enabled != nil {
		body["enabled"] = *in.Enabled
	}
	var out modelflare.Key
	if err := s.c.Do(ctx, http.MethodPatch, "/keys/"+strconv.Itoa(n), body, &out); err != nil {
		return source.APIKey{}, mapErr(err)
	}
	members, err := s.memberNames(ctx)
	if err != nil {
		return source.APIKey{}, err
	}
	return keyOf(out, members), nil
}

// keyRouteBody adds the fields of the route that are set.
func keyRouteBody(body map[string]any, in source.KeyRoute) {
	if in.Group != nil {
		body["group"] = *in.Group
	}
	if in.FallbackGroups != nil {
		body["fallback_groups"] = nonNil(*in.FallbackGroups)
	}
	if in.RoutingStrategy != nil {
		body["routing_strategy"] = *in.RoutingStrategy
	}
}

// keyLimitsBody is the part of a key request that sets its limits; fields
// left out are not sent.
func keyLimitsBody(in source.KeyLimits) map[string]any {
	body := map[string]any{}
	if in.LimitUSD != nil {
		body["limit_usd"] = *in.LimitUSD
	}
	if in.ExpiresAt != nil {
		body["expires_at"] = *in.ExpiresAt
	}
	if in.Models != nil {
		body["models"] = *in.Models
	}
	if in.AllowedIPs != nil {
		body["allowed_ips"] = *in.AllowedIPs
	}
	return body
}

func (s *Source) RevokeKey(ctx context.Context, id string) error {
	n, err := parseID(id)
	if err != nil {
		return err
	}
	return mapErr(s.c.Do(ctx, http.MethodDelete, "/keys/"+strconv.Itoa(n), nil, nil))
}

func departmentBody(in source.DepartmentInput) (map[string]any, error) {
	body := map[string]any{}
	if in.Name != nil {
		body["name"] = *in.Name
	}
	if in.ManagerID != nil {
		manager := 0
		if *in.ManagerID != "" {
			var err error
			if manager, err = parseID(*in.ManagerID); err != nil {
				return nil, err
			}
		}
		body["manager_user_id"] = manager
	}
	if in.BudgetMode != nil {
		body["budget_mode"] = *in.BudgetMode
	}
	if in.BudgetLimitUSD != nil {
		body["budget_limit_usd"] = *in.BudgetLimitUSD
	}
	if in.AllowedModels != nil {
		models := *in.AllowedModels
		if models == nil {
			models = []string{}
		}
		body["allowed_models"] = models
	}
	return body, nil
}

func (s *Source) CreateDepartment(ctx context.Context, in source.DepartmentInput) (source.Department, error) {
	body, err := departmentBody(in)
	if err != nil {
		return source.Department{}, err
	}
	var d modelflare.Department
	if err := s.c.Do(ctx, http.MethodPost, "/departments", body, &d); err != nil {
		return source.Department{}, err
	}
	return departmentOf(d), nil
}

func (s *Source) UpdateDepartment(ctx context.Context, id string, in source.DepartmentInput) (source.Department, error) {
	n, err := parseID(id)
	if err != nil {
		return source.Department{}, err
	}
	body, err := departmentBody(in)
	if err != nil {
		return source.Department{}, err
	}
	var d modelflare.Department
	if err := s.c.Do(ctx, http.MethodPatch, "/departments/"+strconv.Itoa(n), body, &d); err != nil {
		return source.Department{}, mapErr(err)
	}
	return departmentOf(d), nil
}

func (s *Source) DeleteDepartment(ctx context.Context, id string) error {
	n, err := parseID(id)
	if err != nil {
		return err
	}
	return mapErr(s.c.Do(ctx, http.MethodDelete, "/departments/"+strconv.Itoa(n), nil, nil))
}

func (s *Source) UpdateBalanceAlert(ctx context.Context, belowUSD float64) error {
	return s.c.Do(ctx, http.MethodPut, "/alerts/balance", map[string]any{"threshold_usd": belowUSD}, nil)
}

func (s *Source) TopupURL(ctx context.Context) (string, error) {
	var w modelflare.Wallet
	if err := s.c.Get(ctx, "/wallet", nil, &w); err != nil {
		return "", err
	}
	return w.TopupURL, nil
}

func (s *Source) UpdateRedactionPolicy(ctx context.Context, in source.RedactionUpdate) (source.RedactionPolicy, error) {
	var p modelflare.RedactionPolicy
	if err := s.c.Do(ctx, http.MethodPut, "/redaction/policy", in, &p); err != nil {
		return source.RedactionPolicy{}, err
	}
	return redactionPolicy(p), nil
}

func (s *Source) UpdateFeatures(ctx context.Context, in source.FeaturesUpdate) (source.Features, error) {
	body := map[string]any{}
	if in.Redaction != nil {
		body["redaction"] = *in.Redaction
	}
	if in.UsageLabels != nil {
		body["usage_labels"] = *in.UsageLabels
	}
	if in.MemberKeys != nil {
		body["member_keys"] = *in.MemberKeys
	}
	if in.ReportTimezone != nil {
		body["report_timezone"] = *in.ReportTimezone
	}
	if u := in.UsageClassifier; u != nil {
		key := 0
		if strings.TrimSpace(u.KeyID) != "" {
			n, err := parseID(u.KeyID)
			if err != nil {
				return source.Features{}, err
			}
			key = n
		}
		body["usage_classifier"] = map[string]any{"key_id": key, "model": u.Model}
	}
	var f modelflare.Features
	if err := s.c.Do(ctx, http.MethodPut, "/settings", body, &f); err != nil {
		return source.Features{}, err
	}
	s.rememberZone(f.ReportTimezone)
	return features(f), nil
}

func (s *Source) CreateUsageImport(ctx context.Context, in source.UsageImportInput) (source.UsageImport, error) {
	users := make([]map[string]any, len(in.Users))
	for i, u := range in.Users {
		member := 0
		if u.MemberID != "" {
			n, err := parseID(u.MemberID)
			if err != nil {
				return source.UsageImport{}, err
			}
			member = n
		}
		users[i] = map[string]any{"name": u.Name, "email": u.Email, "member_id": member}
	}
	body := map[string]any{
		"source":     in.Source,
		"timezone":   in.Timezone,
		"file_names": in.FileNames,
		"days":       in.Days,
		"users":      users,
		"models":     in.Models,
		"rows":       in.Rows,
	}
	var res struct {
		ID       int     `json:"id"`
		Requests int64   `json:"requests"`
		SpendUSD float64 `json:"spend_usd"`
	}
	// Storing up to 200,000 rows takes longer than an ordinary call.
	if err := s.c.Do(modelflare.WithSlowCall(ctx), http.MethodPost, "/usage/imports", body, &res); err != nil {
		return source.UsageImport{}, mapErr(err)
	}
	return source.UsageImport{
		ID: strconv.Itoa(res.ID), Source: in.Source, FileNames: in.FileNames,
		Requests: res.Requests, SpendUSD: round2(res.SpendUSD), CreatedAt: s.now(),
	}, nil
}

func (s *Source) DeleteUsageImport(ctx context.Context, id string) error {
	n, err := parseID(id)
	if err != nil {
		return err
	}
	return mapErr(s.c.Do(ctx, http.MethodDelete, "/usage/imports/"+strconv.Itoa(n), nil, nil))
}

func (s *Source) UpdateImportedUser(ctx context.Context, in source.ImportedUserInput) (source.ImportedUser, error) {
	member := 0
	if in.MemberID != "" {
		n, err := parseID(in.MemberID)
		if err != nil {
			return source.ImportedUser{}, err
		}
		member = n
	}
	var u modelflare.ImportedUser
	body := map[string]any{"name": in.Name, "email": in.Email, "member_id": member}
	if err := s.c.Do(ctx, http.MethodPut, "/usage/imports/users", body, &u); err != nil {
		return source.ImportedUser{}, mapErr(err)
	}
	return importedUserOf(u), nil
}
