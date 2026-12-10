package source

import "context"

// Writer changes a workspace. The connected Modelflare source implements it;
// the demo source does not, and its writes are refused before they reach a
// source.
type Writer interface {
	UpdateMember(ctx context.Context, id string, in MemberUpdate) (Member, error)
	SetMemberEnabled(ctx context.Context, id string, enabled bool) (Member, error)
	InviteMember(ctx context.Context, in Invite) (Invitation, error)
	CreateKey(ctx context.Context, in KeyCreate) (CreatedKey, error)
	UpdateKey(ctx context.Context, id string, in KeyUpdate) (APIKey, error)
	RevokeKey(ctx context.Context, id string) error
	CreateDepartment(ctx context.Context, in DepartmentInput) (Department, error)
	UpdateDepartment(ctx context.Context, id string, in DepartmentInput) (Department, error)
	DeleteDepartment(ctx context.Context, id string) error
	UpdateBalanceAlert(ctx context.Context, belowUSD float64) error
	// TopupURL is where an administrator pays into the wallet.
	TopupURL(ctx context.Context) (string, error)
	UpdateRedactionPolicy(ctx context.Context, in RedactionUpdate) (RedactionPolicy, error)
	UpdateFeatures(ctx context.Context, in FeaturesUpdate) (Features, error)
	CreateUsageImport(ctx context.Context, in UsageImportInput) (UsageImport, error)
	DeleteUsageImport(ctx context.Context, id string) error
	UpdateImportedUser(ctx context.Context, in ImportedUserInput) (ImportedUser, error)
	// RevealKey returns a key's full secret again.
	RevealKey(ctx context.Context, id string) (string, error)
	// RotateKey replaces a key's secret; the old one stops working.
	RotateKey(ctx context.Context, id string) (CreatedKey, error)
	// RevealKeys returns several keys' secrets, by key ID.
	RevealKeys(ctx context.Context, ids []string) (map[string]string, error)
	// RevokeKeys revokes several keys.
	RevokeKeys(ctx context.Context, ids []string) (KeyBatchResult, error)
	ResendInvitation(ctx context.Context, id string) (PendingInvitation, error)
	RevokeInvitation(ctx context.Context, id string) error
	// OffboardMember disables someone who left and revokes all their keys.
	OffboardMember(ctx context.Context, id string) (Offboarded, error)
	DeleteCreation(ctx context.Context, id string) error
}

// KeyBatchResult reports a batch: Failed maps a key ID to why it failed,
// "key_not_found" or "key_protected".
type KeyBatchResult struct {
	Revoked []string          `json:"revoked"`
	Failed  map[string]string `json:"failed"`
}

// Offboarded is a member after offboarding and how many keys it revoked.
type Offboarded struct {
	Member      Member `json:"member"`
	KeysRevoked int    `json:"keys_revoked"`
}

// FeaturesUpdate switches features; fields left out stay as they are.
type FeaturesUpdate struct {
	Redaction   *bool `json:"redaction,omitempty"`
	UsageLabels *bool `json:"usage_labels,omitempty"`
	MemberKeys  *bool `json:"member_keys,omitempty"`
	// ReportTimezone is an IANA name; "" goes back to UTC.
	ReportTimezone *string `json:"report_timezone,omitempty"`
	// UsageClassifier picks the key and model that label requests; an
	// empty KeyID goes back to keywords.
	UsageClassifier *UsageClassifierUpdate `json:"usage_classifier,omitempty"`
}

// UsageClassifierUpdate picks an enterprise-wide key and a text model.
type UsageClassifierUpdate struct {
	KeyID string `json:"key_id"`
	Model string `json:"model"`
}

// RedactionUpdate changes a masking policy. Fields left out stay as they
// are; CustomRules replaces every custom rule. AddNeverMask takes values in
// the clear: Modelflare keeps only a keyed hash and a preview.
type RedactionUpdate struct {
	Actions         map[string]string `json:"actions,omitempty"`
	CustomRules     *[]CustomRule     `json:"custom_rules,omitempty"`
	AddNeverMask    []string          `json:"add_never_mask,omitempty"`
	RemoveNeverMask []string          `json:"remove_never_mask,omitempty"`
}

// CustomRule is a word or RE2 pattern an enterprise masks, warns about or
// blocks.
type CustomRule struct {
	Label   string `json:"label"`
	Pattern string `json:"pattern"`
	Action  string `json:"action"`
}

// MemberUpdate changes the fields that are set. DepartmentID "" moves the
// member out of every department.
type MemberUpdate struct {
	Role           *string  `json:"role"`
	BudgetMode     *string  `json:"budget_mode"`
	BudgetLimitUSD *float64 `json:"budget_limit_usd"`
	DepartmentID   *string  `json:"department_id"`
}

// Invite emails someone an invitation to join.
type Invite struct {
	Email          string   `json:"email"`
	Role           string   `json:"role"`
	BudgetMode     string   `json:"budget_mode"`
	BudgetLimitUSD *float64 `json:"budget_limit_usd"`
}

// Invitation is a sent invitation.
type Invitation struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	ExpiresAt int64  `json:"expires_at"`
}

// KeyCreate creates a key for a member, with limits when they are set.
// MemberID "" creates an enterprise-wide key, which belongs to no member
// and spends from the balance directly. Channel "" (or "modelflare") makes
// it on Modelflare; a self-built channel's ID makes it there, on the
// channel's pricing group Group.
type KeyCreate struct {
	MemberID string `json:"member_id"`
	Name     string `json:"name"`
	Channel  string `json:"channel,omitempty"`
	KeyLimits
	KeyRoute
}

// KeyRoute is how a key routes its requests; fields left out stay as they
// are, and a new key without a route gets the platform's default one. A
// RoutingStrategy ("balanced", "stable" or "low_cost") makes a smart key,
// which picks among the routes itself and takes no Group or fallbacks; ""
// makes a regular key on Group, trying FallbackGroups in order.
type KeyRoute struct {
	Group           *string   `json:"group,omitempty"`
	FallbackGroups  *[]string `json:"fallback_groups,omitempty"`
	RoutingStrategy *string   `json:"routing_strategy,omitempty"`
}

// KeyLimits are what a key may do. Fields left out stay as they are, or
// have no limit on a new key. LimitUSD 0 removes the spending limit and
// ExpiresAt 0 (Unix seconds) the date; an empty Models or AllowedIPs list
// allows every model or every address.
type KeyLimits struct {
	LimitUSD   *float64  `json:"limit_usd,omitempty"`
	ExpiresAt  *int64    `json:"expires_at,omitempty"`
	Models     *[]string `json:"models,omitempty"`
	AllowedIPs *[]string `json:"allowed_ips,omitempty"`
}

// KeyUpdate renames a key, turns it on or off, and changes its limits.
type KeyUpdate struct {
	Name    *string `json:"name,omitempty"`
	Enabled *bool   `json:"enabled,omitempty"`
	KeyLimits
	KeyRoute
}

// CreatedKey carries the full secret, shown once.
type CreatedKey struct {
	Key    APIKey `json:"key"`
	Secret string `json:"secret"`
}

// DepartmentInput creates a department or changes the fields that are set.
// ManagerID "" clears the manager; an empty AllowedModels allows every model.
type DepartmentInput struct {
	Name           *string   `json:"name"`
	ManagerID      *string   `json:"manager_id"`
	BudgetMode     *string   `json:"budget_mode"`
	BudgetLimitUSD *float64  `json:"budget_limit_usd"`
	AllowedModels  *[]string `json:"allowed_models"`
}
