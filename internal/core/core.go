// Package core is the built-in plugin behind the console's standard pages:
// overview, members, departments, keys, usage, logs, audit, billing,
// redaction and the employee pages. Integrations are served by httpapi,
// which keeps their settings.
package core

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"

	"github.com/modelflare-ai/teamflare/internal/plugin"
	"github.com/modelflare-ai/teamflare/internal/source"
)

// Plugin is the built-in core plugin.
type Plugin struct{}

// New returns the core plugin.
func New() Plugin { return Plugin{} }

func (Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: "core", Version: "0.1.0", Builtin: true, Category: "core"}
}

func (Plugin) Register(r plugin.Router) {
	r.Get("overview", func(c *plugin.Call) (any, error) { return c.Source.Overview(c.Context()) })
	r.Get("departments", func(c *plugin.Call) (any, error) { return c.Source.Departments(c.Context()) })
	r.Get("members", members)
	r.Get("members/{id}", member)
	r.Get("keys", func(c *plugin.Call) (any, error) {
		return c.Source.Keys(c.Context(), source.KeyQuery{
			PageQuery: c.PageQuery(), MemberID: c.Query("member_id"), Status: c.Query("status"),
			Search: c.Query("q"), Channel: c.Query("channel"),
		})
	})
	r.Get("groups", groups)
	r.Get("invitations", func(c *plugin.Call) (any, error) { return c.Source.Invitations(c.Context()) })
	r.Get("creations", func(c *plugin.Call) (any, error) {
		return c.Source.Creations(c.Context(), source.CreationQuery{
			MemberID: c.Query("member_id"), Cursor: c.Query("cursor"), Limit: c.IntQuery("limit", 24),
		})
	})
	r.Get("wallet/topups/{trade_no}/invoice", func(c *plugin.Call) (any, error) {
		tradeNo := c.PathValue("trade_no")
		data, err := c.Source.TopupInvoice(c.Context(), tradeNo)
		if err != nil {
			return nil, err
		}
		return plugin.File{Name: "invoice-" + tradeNo + ".pdf", ContentType: "application/pdf", Data: data}, nil
	})
	r.Get("models", func(c *plugin.Call) (any, error) { return c.Source.Models(c.Context()) })
	r.Get("usage", func(c *plugin.Call) (any, error) {
		return c.Source.Usage(c.Context(), source.UsageQuery{
			Days: c.IntQuery("days", 30), GroupBy: c.Query("group_by"), Channel: c.Query("channel"),
		})
	})
	r.Get("usage/imports", func(c *plugin.Call) (any, error) { return c.Source.UsageImports(c.Context()) })
	r.Get("logs", func(c *plugin.Call) (any, error) {
		return c.Source.Logs(c.Context(), source.LogQuery{
			PageQuery: c.PageQuery(), MemberID: c.Query("member_id"),
			Model: c.Query("model"), Status: c.Query("status"), Channel: c.Query("channel"),
		})
	})
	r.Get("audit-logs", func(c *plugin.Call) (any, error) { return c.Source.AuditLogs(c.Context(), c.PageQuery()) })
	r.Get("wallet", func(c *plugin.Call) (any, error) { return c.Source.Wallet(c.Context()) })
	r.Get("redaction/policy", func(c *plugin.Call) (any, error) { return c.Source.RedactionPolicy(c.Context()) })
	r.Get("redaction/events", func(c *plugin.Call) (any, error) {
		return c.Source.RedactionEvents(c.Context(), c.PageQuery())
	})

	// The employee pages: every signed-in member, for themselves.
	r.Self(http.MethodGet, "me", me)
	r.Self(http.MethodGet, "me/logs", func(c *plugin.Call) (any, error) {
		if c.Self == "" {
			return nil, source.ErrNotFound
		}
		return c.Source.Logs(c.Context(), source.LogQuery{PageQuery: c.PageQuery(), MemberID: c.Self, Model: c.Query("model")})
	})
	r.Self(http.MethodPost, "me/keys", func(c *plugin.Call) (any, error) {
		var in source.KeyCreate
		if err := c.DecodeJSON(&in); err != nil {
			return nil, err
		}
		in.MemberID = c.Self
		if in.Channel != "" && in.Channel != "modelflare" {
			if err := ownChannelKey(c, &in); err != nil {
				return nil, err
			}
		}
		return c.Writer.CreateKey(c.Context(), in)
	})
	r.Self(http.MethodPost, "me/keys/{id}/revoke", func(c *plugin.Call) (any, error) {
		id, err := ownKey(c)
		if err != nil {
			return nil, err
		}
		return ok(c.Writer.RevokeKey(c.Context(), id))
	})
	r.Self(http.MethodPost, "me/keys/{id}/reveal", func(c *plugin.Call) (any, error) {
		id, err := ownKey(c)
		if err != nil {
			return nil, err
		}
		return reveal(c, id)
	})
	r.Self(http.MethodPost, "me/keys/{id}/rotate", func(c *plugin.Call) (any, error) {
		id, err := ownKey(c)
		if err != nil {
			return nil, err
		}
		return c.Writer.RotateKey(c.Context(), id)
	})
	// The routes a member may pick for their own keys.
	r.Self(http.MethodGet, "me/groups", groups)

	// Writes. The demo workspace refuses them before these run.
	r.Write(http.MethodPost, "members/invite", func(c *plugin.Call) (any, error) {
		var in source.Invite
		if err := c.DecodeJSON(&in); err != nil {
			return nil, err
		}
		return c.Writer.InviteMember(c.Context(), in)
	})
	r.Write(http.MethodPost, "members/{id}/disable", func(c *plugin.Call) (any, error) {
		return c.Writer.SetMemberEnabled(c.Context(), c.PathValue("id"), false)
	})
	r.Write(http.MethodPost, "members/{id}/enable", func(c *plugin.Call) (any, error) {
		return c.Writer.SetMemberEnabled(c.Context(), c.PathValue("id"), true)
	})
	r.Write(http.MethodPatch, "members/{id}", func(c *plugin.Call) (any, error) {
		var in source.MemberUpdate
		if err := c.DecodeJSON(&in); err != nil {
			return nil, err
		}
		return c.Writer.UpdateMember(c.Context(), c.PathValue("id"), in)
	})
	r.Write(http.MethodPost, "keys", func(c *plugin.Call) (any, error) {
		var in source.KeyCreate
		if err := c.DecodeJSON(&in); err != nil {
			return nil, err
		}
		return c.Writer.CreateKey(c.Context(), in)
	})
	r.Write(http.MethodPatch, "keys/{id}", func(c *plugin.Call) (any, error) {
		var in source.KeyUpdate
		if err := c.DecodeJSON(&in); err != nil {
			return nil, err
		}
		return c.Writer.UpdateKey(c.Context(), c.PathValue("id"), in)
	})
	r.Write(http.MethodPost, "keys/{id}/revoke", func(c *plugin.Call) (any, error) {
		return ok(c.Writer.RevokeKey(c.Context(), c.PathValue("id")))
	})
	r.Write(http.MethodPost, "keys/{id}/reveal", func(c *plugin.Call) (any, error) {
		return reveal(c, c.PathValue("id"))
	})
	r.Write(http.MethodPost, "keys/{id}/rotate", func(c *plugin.Call) (any, error) {
		return c.Writer.RotateKey(c.Context(), c.PathValue("id"))
	})
	r.Write(http.MethodPost, "keys/reveal", func(c *plugin.Call) (any, error) {
		ids, err := keyBatch(c)
		if err != nil {
			return nil, err
		}
		secrets, err := c.Writer.RevealKeys(c.Context(), ids)
		if err != nil {
			return nil, err
		}
		return map[string]any{"secrets": secrets}, nil
	})
	r.Write(http.MethodPost, "keys/revoke", func(c *plugin.Call) (any, error) {
		ids, err := keyBatch(c)
		if err != nil {
			return nil, err
		}
		return c.Writer.RevokeKeys(c.Context(), ids)
	})
	r.Write(http.MethodPost, "invitations/{id}/resend", func(c *plugin.Call) (any, error) {
		return c.Writer.ResendInvitation(c.Context(), c.PathValue("id"))
	})
	r.Write(http.MethodPost, "invitations/{id}/revoke", func(c *plugin.Call) (any, error) {
		return ok(c.Writer.RevokeInvitation(c.Context(), c.PathValue("id")))
	})
	r.Write(http.MethodPost, "members/{id}/offboard", func(c *plugin.Call) (any, error) {
		return c.Writer.OffboardMember(c.Context(), c.PathValue("id"))
	})
	r.Write(http.MethodDelete, "creations/{id}", func(c *plugin.Call) (any, error) {
		return ok(c.Writer.DeleteCreation(c.Context(), c.PathValue("id")))
	})
	r.Write(http.MethodPost, "departments", func(c *plugin.Call) (any, error) {
		var in source.DepartmentInput
		if err := c.DecodeJSON(&in); err != nil {
			return nil, err
		}
		return c.Writer.CreateDepartment(c.Context(), in)
	})
	r.Write(http.MethodPatch, "departments/{id}", func(c *plugin.Call) (any, error) {
		var in source.DepartmentInput
		if err := c.DecodeJSON(&in); err != nil {
			return nil, err
		}
		return c.Writer.UpdateDepartment(c.Context(), c.PathValue("id"), in)
	})
	r.Write(http.MethodDelete, "departments/{id}", func(c *plugin.Call) (any, error) {
		return ok(c.Writer.DeleteDepartment(c.Context(), c.PathValue("id")))
	})
	r.Write(http.MethodPut, "wallet/alert", func(c *plugin.Call) (any, error) {
		var in struct {
			BelowUSD float64 `json:"below_usd"`
		}
		if err := c.DecodeJSON(&in); err != nil {
			return nil, err
		}
		if in.BelowUSD < 0 {
			return nil, plugin.Errorf(http.StatusBadRequest, "invalid_amount", "the amount must not be negative")
		}
		return ok(c.Writer.UpdateBalanceAlert(c.Context(), in.BelowUSD))
	})
	// Paying happens on Modelflare; the console opens its checkout.
	r.Write(http.MethodPost, "topups/checkout", func(c *plugin.Call) (any, error) {
		u, err := c.Writer.TopupURL(c.Context())
		if err != nil {
			return nil, err
		}
		return map[string]string{"url": u}, nil
	})
	// An import is daily totals the console made from another platform's
	// export, up to about 9 MB, more than DecodeJSON allows.
	r.Write(http.MethodPost, "usage/imports", func(c *plugin.Call) (any, error) {
		var in source.UsageImportInput
		dec := json.NewDecoder(io.LimitReader(c.Request.Body, 12<<20))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&in); err != nil {
			return nil, plugin.Errorf(http.StatusBadRequest, "invalid_body", "invalid request body: %v", err)
		}
		return c.Writer.CreateUsageImport(c.Context(), in)
	})
	r.Write(http.MethodDelete, "usage/imports/{id}", func(c *plugin.Call) (any, error) {
		return ok(c.Writer.DeleteUsageImport(c.Context(), c.PathValue("id")))
	})
	r.Write(http.MethodPut, "usage/imports/users", func(c *plugin.Call) (any, error) {
		var in source.ImportedUserInput
		if err := c.DecodeJSON(&in); err != nil {
			return nil, err
		}
		return c.Writer.UpdateImportedUser(c.Context(), in)
	})
	r.Write(http.MethodPut, "redaction/policy", func(c *plugin.Call) (any, error) {
		var in source.RedactionUpdate
		if err := c.DecodeJSON(&in); err != nil {
			return nil, err
		}
		return c.Writer.UpdateRedactionPolicy(c.Context(), in)
	})
}

func members(c *plugin.Call) (any, error) {
	return c.Source.Members(c.Context(), source.MemberQuery{
		PageQuery:    c.PageQuery(),
		DepartmentID: c.Query("department_id"),
		Status:       c.Query("status"),
		Search:       c.Query("q"),
	})
}

// MemberDetail is one member with their keys and recent requests.
type MemberDetail struct {
	Member source.Member       `json:"member"`
	Keys   []source.APIKey     `json:"keys"`
	Logs   []source.RequestLog `json:"logs"`
}

func member(c *plugin.Call) (any, error) {
	id := c.PathValue("id")
	m, err := c.Source.Member(c.Context(), id)
	if err != nil {
		return nil, err
	}
	keys, err := c.Source.Keys(c.Context(), source.KeyQuery{PageQuery: source.PageQuery{PageSize: 100}, MemberID: id})
	if err != nil {
		return nil, err
	}
	logs, err := c.Source.Logs(c.Context(), source.LogQuery{PageQuery: source.PageQuery{PageSize: 20}, MemberID: id})
	if err != nil {
		return nil, err
	}
	return MemberDetail{Member: m, Keys: keys.Items, Logs: logs.Items}, nil
}

// Me is what an employee sees about themselves: their keys and recent
// requests, and what they need to set up their tools.
type Me struct {
	Member     source.Member       `json:"member"`
	Department string              `json:"department"`
	Keys       []source.APIKey     `json:"keys"`
	Logs       []source.RequestLog `json:"logs"`
	Models     []string            `json:"models"`
	APIBaseURL string              `json:"api_base_url"`
	KeyPrefix  string              `json:"key_prefix"`
	// CanCreateKeys is false when the workspace leaves creating keys to
	// administrators. Redaction and UsageLabels say whether the gateway
	// checks this member's requests for secrets and labels what they are
	// for, for the employee guide. UsageLabelModel is the model the
	// workspace has label them, sent each request's latest message after
	// masking; "" when keywords do.
	CanCreateKeys   bool   `json:"can_create_keys"`
	Redaction       bool   `json:"redaction"`
	UsageLabels     bool   `json:"usage_labels"`
	UsageLabelModel string `json:"usage_label_model"`
}

func me(c *plugin.Call) (any, error) {
	if c.Self == "" {
		return nil, source.ErrNotFound
	}
	ctx := c.Context()
	ws, err := c.Source.Workspace(ctx)
	if err != nil {
		return nil, err
	}
	detail, err := member(withID(c, c.Self))
	if err != nil {
		return nil, err
	}
	d := detail.(MemberDetail)
	out := Me{
		Member: d.Member, Keys: d.Keys, Logs: d.Logs, APIBaseURL: ws.APIBaseURL, KeyPrefix: ws.KeyPrefix, Models: []string{},
		CanCreateKeys: true, Redaction: true, UsageLabels: true,
	}
	if f, err := c.Source.Features(ctx); err == nil {
		out.Redaction, out.UsageLabels = f.Redaction, f.UsageLabels
		if f.UsageLabels && f.UsageClassifier != nil {
			out.UsageLabelModel = f.UsageClassifier.Model
		}
		// Modelflare refuses the key either way; this only hides the button.
		if d.Member.Role == "member" {
			out.CanCreateKeys = f.MemberKeys
		}
	}
	departments, err := c.Source.Departments(ctx)
	if err != nil {
		return nil, err
	}
	var allowed []string
	for _, dept := range departments {
		if dept.ID == d.Member.DepartmentID {
			out.Department, allowed = dept.Name, dept.AllowedModels
		}
	}
	models, err := c.Source.Models(ctx)
	if err != nil {
		return nil, err
	}
	for _, m := range models {
		if len(allowed) == 0 || slices.Contains(allowed, m.ID) {
			out.Models = append(out.Models, m.ID)
		}
	}
	return out, nil
}

// withID returns a copy of c whose {id} path value is id.
func withID(c *plugin.Call, id string) *plugin.Call {
	r := c.Request.Clone(c.Context())
	r.SetPathValue("id", id)
	copy := *c
	copy.Request = r
	return &copy
}

// ok answers a write that returns nothing.
func ok(err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, nil
}

func groups(c *plugin.Call) (any, error) { return c.Source.Groups(c.Context()) }

func reveal(c *plugin.Call, id string) (any, error) {
	secret, err := c.Writer.RevealKey(c.Context(), id)
	if err != nil {
		return nil, err
	}
	return map[string]string{"secret": secret}, nil
}

// keyBatch reads {"ids": [...]}: at least one key and at most 100.
func keyBatch(c *plugin.Call) ([]string, error) {
	var in struct {
		IDs []string `json:"ids"`
	}
	if err := c.DecodeJSON(&in); err != nil {
		return nil, err
	}
	if len(in.IDs) == 0 || len(in.IDs) > 100 {
		return nil, plugin.Errorf(http.StatusBadRequest, "invalid_batch", "choose between 1 and 100 keys")
	}
	return in.IDs, nil
}

// ownChannelKey applies to a member's own key on a self-built channel what
// Modelflare applies on its own: ordinary members make keys only when the
// workspace lets them, and only for their department's models.
func ownChannelKey(c *plugin.Call, in *source.KeyCreate) error {
	ctx := c.Context()
	m, err := c.Source.Member(ctx, c.Self)
	if err != nil {
		return err
	}
	if m.Status != "active" {
		return plugin.Errorf(http.StatusForbidden, "member_disabled", "your account is disabled")
	}
	if m.Role == "member" {
		f, err := c.Source.Features(ctx)
		if err != nil {
			return err
		}
		if !f.MemberKeys {
			return plugin.Errorf(http.StatusForbidden, "member_keys_off", "administrators hand out keys in this workspace")
		}
	}
	departments, err := c.Source.Departments(ctx)
	if err != nil {
		return err
	}
	for _, d := range departments {
		if d.ID != m.DepartmentID || len(d.AllowedModels) == 0 {
			continue
		}
		allowed := slices.Clone(d.AllowedModels)
		if in.Models != nil && len(*in.Models) > 0 {
			allowed = slices.DeleteFunc(slices.Clone(*in.Models), func(id string) bool { return !slices.Contains(d.AllowedModels, id) })
			if len(allowed) == 0 {
				return plugin.Errorf(http.StatusForbidden, "model_not_allowed", "your department does not use these models")
			}
		}
		in.Models = &allowed
	}
	return nil
}

// ownKey is the key in the path when it belongs to whoever is signed in.
func ownKey(c *plugin.Call) (string, error) {
	if c.Self == "" {
		return "", source.ErrNotFound
	}
	keys, err := c.Source.Keys(c.Context(), source.KeyQuery{PageQuery: source.PageQuery{PageSize: 100}, MemberID: c.Self})
	if err != nil {
		return "", err
	}
	for _, k := range keys.Items {
		if k.ID == c.PathValue("id") {
			return k.ID, nil
		}
	}
	return "", source.ErrNotFound
}
