// Package source defines the data a Teamflare workspace shows and the
// interface every data source implements. The JSON shapes here are the
// console's own /api/v1 contract; the Modelflare source maps the Enterprise
// Admin API onto them, the demo source generates them.
package source

import "time"

// Workspace is the enterprise a console session is looking at.
type Workspace struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	KeyPrefix string `json:"key_prefix"`
	Demo      bool   `json:"demo"`
	// APIBaseURL is where members' tools send requests.
	APIBaseURL string `json:"api_base_url"`
}

// Budget is a spending cap. Mode is "unlimited", "monthly" or "fixed".
type Budget struct {
	Mode     string  `json:"mode"`
	LimitUSD float64 `json:"limit_usd"`
	UsedUSD  float64 `json:"used_usd"`
}

// Department groups members and carries a budget and a model allowlist.
// An empty AllowedModels means every model the enterprise can use.
type Department struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	ManagerID     string   `json:"manager_id"`
	Manager       string   `json:"manager"`
	MemberCount   int      `json:"member_count"`
	Budget        Budget   `json:"budget"`
	AllowedModels []string `json:"allowed_models"`
}

// Member is one person in the enterprise. Source says how the member got
// there: "invite" or the directory connector that synced them.
type Member struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Email        string     `json:"email"`
	DepartmentID string     `json:"department_id"`
	Role         string     `json:"role"`
	Status       string     `json:"status"`
	Source       string     `json:"source"`
	Budget       Budget     `json:"budget"`
	KeyCount     int        `json:"key_count"`
	SpendUSD     float64    `json:"spend_usd"`
	Requests     int64      `json:"requests"`
	LastActiveAt *time.Time `json:"last_active_at"`
	JoinedAt     time.Time  `json:"joined_at"`
}

// APIKey is a member's key. Masked never carries the full secret.
// LimitUSD is what the key may spend in all, spend included, and nil
// without a limit; ExpiresAt is nil for a key that never expires; empty
// Models and AllowedIPs allow every model and every address.
type APIKey struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	MemberID   string     `json:"member_id"`
	MemberName string     `json:"member_name"`
	Masked     string     `json:"masked"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	SpendUSD   float64    `json:"spend_usd"`
	LimitUSD   *float64   `json:"limit_usd"`
	ExpiresAt  *time.Time `json:"expires_at"`
	Models     []string   `json:"models"`
	AllowedIPs []string   `json:"allowed_ips"`
	// Group is the key's route, or "auto" for a smart key, which picks
	// among the enterprise's routes as RoutingStrategy ("balanced",
	// "stable" or "low_cost") says. FallbackGroups are tried in order when
	// the route fails.
	Group           string   `json:"group"`
	FallbackGroups  []string `json:"fallback_groups"`
	RoutingStrategy string   `json:"routing_strategy"`
	// Channel is the company's own channel (New API or sub2api) a key was
	// made on, "" for a Modelflare key. Its requests go to BaseURL and
	// never pass Modelflare; Group is then the channel's pricing group.
	Channel     string `json:"channel,omitempty"`
	ChannelName string `json:"channel_name,omitempty"`
	ChannelKind string `json:"channel_kind,omitempty"`
	BaseURL     string `json:"base_url,omitempty"`
	// GroupLabel names a channel key's group; "" is the account's default.
	GroupLabel string `json:"group_label,omitempty"`
}

// Group is a route a key sends its requests through. Each route carries
// some models (Family, ContentType) at Ratio times the list price, except
// ModelRatioOnly routes, which price each model on its own. A locked route
// opens after a top-up of UnlockTopupUSD, when that is what it takes.
type Group struct {
	ID               string  `json:"id"`
	Label            string  `json:"label"`
	Description      string  `json:"description"`
	Note             string  `json:"note,omitempty"`
	Family           string  `json:"family,omitempty"`
	ContentType      string  `json:"content_type,omitempty"`
	Ratio            float64 `json:"ratio"`
	ModelRatioOnly   bool    `json:"model_ratio_only"`
	Default          bool    `json:"default"`
	Recommended      bool    `json:"recommended"`
	RPM              int     `json:"rpm"`
	Unlocked         bool    `json:"unlocked"`
	FallbackRequired bool    `json:"fallback_required"`
	UnlockTopupUSD   float64 `json:"unlock_topup_usd,omitempty"`
}

// PendingInvitation is an invitation sent to someone who has not joined:
// Status is "pending" or "expired".
type PendingInvitation struct {
	ID             string    `json:"id"`
	Email          string    `json:"email"`
	Role           string    `json:"role"`
	BudgetMode     string    `json:"budget_mode"`
	BudgetLimitUSD *float64  `json:"budget_limit_usd"`
	Status         string    `json:"status"`
	InvitedBy      string    `json:"invited_by"`
	CreatedAt      time.Time `json:"created_at"`
	ExpiresAt      time.Time `json:"expires_at"`
}

// Creation is an image or video a member made with the enterprise's
// balance. It belongs to the enterprise.
type Creation struct {
	ID         string           `json:"id"`
	MemberID   string           `json:"member_id"`
	MemberName string           `json:"member_name"`
	Type       string           `json:"type"`
	Model      string           `json:"model"`
	Prompt     string           `json:"prompt"`
	CostUSD    float64          `json:"cost_usd"`
	CreatedAt  time.Time        `json:"created_at"`
	Outputs    []CreationOutput `json:"outputs"`
}

// CreationOutput is one image or video of a creation. Saving is true for a
// video Modelflare has not stored yet, which has no URL until then.
type CreationOutput struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	URL      string `json:"url"`
	CoverURL string `json:"cover_url,omitempty"`
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
	Saving   bool   `json:"saving"`
}

// CreationPage is one page of creations, newest first; NextCursor is ""
// on the last page.
type CreationPage struct {
	Items      []Creation `json:"items"`
	NextCursor string     `json:"next_cursor"`
}

// Model is a model the enterprise can call, with its price per million
// tokens. Tier is "flagship", "balanced" or "fast"; it is empty when the
// source does not rank models.
type Model struct {
	ID                  string  `json:"id"`
	Vendor              string  `json:"vendor"`
	Tier                string  `json:"tier"`
	InputPerMTokUSD     float64 `json:"input_per_mtok_usd"`
	OutputPerMTokUSD    float64 `json:"output_per_mtok_usd"`
	CacheReadPerMTokUSD float64 `json:"cache_read_per_mtok_usd"`
	// Groups are the routes that carry the model; nil when the source does
	// not say.
	Groups []string `json:"groups"`
}

// UsageTotals is spend and token volume over a period.
type UsageTotals struct {
	SpendUSD        float64 `json:"spend_usd"`
	Requests        int64   `json:"requests"`
	InputTokens     int64   `json:"input_tokens"`
	OutputTokens    int64   `json:"output_tokens"`
	CacheReadTokens int64   `json:"cache_read_tokens"`
	// CacheWriteTokens are prompt tokens written into the cache, which
	// vendors such as Anthropic charge above the input price.
	CacheWriteTokens int64 `json:"cache_write_tokens"`
}

// Add accumulates o into t.
func (t *UsageTotals) Add(o UsageTotals) {
	t.SpendUSD += o.SpendUSD
	t.Requests += o.Requests
	t.InputTokens += o.InputTokens
	t.OutputTokens += o.OutputTokens
	t.CacheReadTokens += o.CacheReadTokens
	t.CacheWriteTokens += o.CacheWriteTokens
}

// CacheHitRate is the share of prompt tokens served from cache.
func (t UsageTotals) CacheHitRate() float64 {
	prompt := t.InputTokens + t.CacheReadTokens
	if prompt == 0 {
		return 0
	}
	return float64(t.CacheReadTokens) / float64(prompt)
}

// UsageRow is one group in a usage report. Key is the group's id (a date,
// the Monday of a week, a member, department or model id, or a client);
// Label is what to show. ActiveMembers counts the members with a request
// in the group.
type UsageRow struct {
	Key           string `json:"key"`
	Label         string `json:"label"`
	ActiveMembers int    `json:"active_members"`
	UsageTotals
}

// UsageReport is usage over [From, To] grouped by GroupBy.
type UsageReport struct {
	From    string      `json:"from"`
	To      string      `json:"to"`
	GroupBy string      `json:"group_by"`
	Totals  UsageTotals `json:"totals"`
	Rows    []UsageRow  `json:"rows"`
	// Imported is the history brought over from the platform the company
	// used before, grouped the same way, or nil when the period has none.
	// It is never part of Totals or Rows.
	Imported *ImportedUsage `json:"imported,omitempty"`
}

// ImportedUsage is usage imported from another platform (see
// UsageImport). SpendUSD is what that platform charged. In member rows, an
// old-platform user nobody owns has the key "imported:<name>" and its name
// as the label.
type ImportedUsage struct {
	Totals UsageTotals `json:"totals"`
	Rows   []UsageRow  `json:"rows"`
}

// UsageImport is one upload of history from another platform: daily totals
// the console made from that platform's export in the browser.
type UsageImport struct {
	ID string `json:"id"`
	// Source is "newapi", "sub2api" or "csv".
	Source    string   `json:"source"`
	FileNames []string `json:"file_names"`
	// From and To are the first and last dates it covers.
	From      string    `json:"from"`
	To        string    `json:"to"`
	Requests  int64     `json:"requests"`
	SpendUSD  float64   `json:"spend_usd"`
	CreatedAt time.Time `json:"created_at"`
	CreatedBy string    `json:"created_by"`
}

// ImportedUser is a user of the old platform and whose usage it is: a
// member, or an email that becomes a member's once someone with it joins.
type ImportedUser struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	MemberID string `json:"member_id"`
	Requests int64  `json:"requests"`
}

// UsageImports lists the imports and the old-platform users in them.
type UsageImports struct {
	Imports []UsageImport  `json:"imports"`
	Users   []ImportedUser `json:"users"`
}

// UsageImportInput is an upload. Rows refer to Days (dates in the report
// time zone), Users and Models by index: day, user, model, requests, input
// tokens, output tokens, cache read tokens, cache write tokens, cost in USD.
type UsageImportInput struct {
	Source    string              `json:"source"`
	Timezone  string              `json:"timezone"`
	FileNames []string            `json:"file_names"`
	Days      []string            `json:"days"`
	Users     []ImportedUserInput `json:"users"`
	Models    []string            `json:"models"`
	Rows      [][]float64         `json:"rows"`
}

// ImportedUserInput says whose an old-platform user's usage is; MemberID
// "" leaves it to Email, or to nobody.
type ImportedUserInput struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	MemberID string `json:"member_id"`
}

// CategoryUsage splits spend by what requests were used for, per
// department. Modelflare labels each request as it passes the gateway and
// keeps only the label. Unlabeled counts requests from before labeling
// began.
type CategoryUsage struct {
	Days       int           `json:"days"`
	Categories []string      `json:"categories"`
	Rows       []CategoryRow `json:"rows"`
	Unlabeled  UsageTotals   `json:"unlabeled"`
}

// CategoryRow is one department's use of one category. DepartmentID is
// empty for members outside any department.
type CategoryRow struct {
	DepartmentID string  `json:"department_id"`
	Category     string  `json:"category"`
	Requests     int64   `json:"requests"`
	SpendUSD     float64 `json:"spend_usd"`
}

// Features are what an administrator can switch off for the whole
// workspace on Modelflare. Redaction checks requests for sensitive values;
// UsageLabels labels what each request is used for; MemberKeys lets
// ordinary members create their own keys. ReportTimezone is the IANA time
// zone whose midnights start report days and weeks; empty means UTC.
//
// UsageClassifier, when set, labels requests with a model the workspace
// chose instead of keywords; nil means keywords.
type Features struct {
	Redaction       bool             `json:"redaction"`
	UsageLabels     bool             `json:"usage_labels"`
	MemberKeys      bool             `json:"member_keys"`
	ReportTimezone  string           `json:"report_timezone"`
	UsageClassifier *UsageClassifier `json:"usage_classifier"`
}

// UsageClassifier is the key and model that label what requests are for.
// The key is enterprise-wide: Modelflare bills the calls to the workspace's
// balance and stops them at the key's limits. Requests from coding tools
// are not sent, and only the label is kept. Status is "active", or
// "key_unavailable" while the key is revoked, off, expired or spent, when
// keywords label requests instead.
type UsageClassifier struct {
	KeyID  string `json:"key_id"`
	Model  string `json:"model"`
	Status string `json:"status"`
}

// CacheRebuildMinWrite is the least a request writes to the prompt cache to
// count as a cache rebuild; Modelflare uses the same figure.
const CacheRebuildMinWrite = 40_000

// CacheRebuild sums one member's cache rebuilds on one model: requests that
// wrote a long conversation back into the prompt cache because the member
// came back after the cache had expired (five minutes, or an hour).
type CacheRebuild struct {
	MemberID         string  `json:"member_id"`
	MemberName       string  `json:"member_name"`
	Model            string  `json:"model"`
	Rebuilds         int64   `json:"rebuilds"`
	CacheWriteTokens int64   `json:"cache_write_tokens"`
	SpendUSD         float64 `json:"spend_usd"`
}

// CalendarDays is how far back the overview's daily calendar reaches.
const CalendarDays = 365

// NearLimitShare is the budget share from which a member counts as near the
// limit; Modelflare emails members at the same point.
const NearLimitShare = 0.8

// NearLimit reports whether a budget is limited and NearLimitShare used.
func (b Budget) NearLimit() bool {
	return b.Mode != "unlimited" && b.LimitUSD > 0 && b.UsedUSD >= NearLimitShare*b.LimitUSD
}

// Overview is the home page: the last PeriodDays days at a glance, and
// daily spend over the past CalendarDays.
type Overview struct {
	PeriodDays    int     `json:"period_days"`
	BalanceUSD    float64 `json:"balance_usd"`
	SpendUSD      float64 `json:"spend_usd"`
	BudgetUSD     float64 `json:"budget_usd"`
	ActiveMembers int     `json:"active_members"`
	TotalMembers  int     `json:"total_members"`
	// NearLimit counts active members who have used NearLimitShare or more
	// of a limited budget: the people an administrator may need to act for.
	NearLimit int   `json:"near_limit"`
	Requests  int64 `json:"requests"`
	// Redactions is nil when the source does not measure it.
	Redactions *int `json:"redactions"`
	// Daily is spend per day (in the report time zone) over the past
	// CalendarDays, oldest first, with a row for every day, for the
	// year-long calendar.
	Daily          []UsageRow `json:"daily"`
	TopDepartments []UsageRow `json:"top_departments"`
	TopModels      []UsageRow `json:"top_models"`
}

// RequestLog is the metadata of one model request. Request content is
// never stored or shown.
type RequestLog struct {
	ID              string    `json:"id"`
	Time            time.Time `json:"time"`
	MemberID        string    `json:"member_id"`
	MemberName      string    `json:"member_name"`
	DepartmentID    string    `json:"department_id"`
	KeyName         string    `json:"key_name"`
	Model           string    `json:"model"`
	Client          string    `json:"client"`
	InputTokens     int64     `json:"input_tokens"`
	OutputTokens    int64     `json:"output_tokens"`
	CacheReadTokens int64     `json:"cache_read_tokens"`
	CostUSD         float64   `json:"cost_usd"`
	LatencyMs       int       `json:"latency_ms"`
	Status          string    `json:"status"`
	Redactions      int       `json:"redactions"`
}

// AuditEntry records an administrative action. Action is a stable code
// such as "member.invited"; the console translates it.
type AuditEntry struct {
	ID     string    `json:"id"`
	Time   time.Time `json:"time"`
	Actor  string    `json:"actor"`
	Action string    `json:"action"`
	Target string    `json:"target"`
}

// Topup is one payment into the enterprise wallet.
type Topup struct {
	ID        string    `json:"id"`
	Time      time.Time `json:"time"`
	AmountUSD float64   `json:"amount_usd"`
	Method    string    `json:"method"`
	Status    string    `json:"status"`
	// Invoice is true when a PDF invoice can be downloaded, by TradeNo.
	Invoice bool   `json:"invoice"`
	TradeNo string `json:"trade_no"`
}

// Wallet is the enterprise balance. Paying happens on Modelflare.
type Wallet struct {
	BalanceUSD    float64 `json:"balance_usd"`
	AlertBelowUSD float64 `json:"alert_below_usd"`
	Topups        []Topup `json:"topups"`
}

// RedactionRule says what the gateway does when it finds Kind in a
// request: "mask", "warn" or "block". Custom rules carry their pattern.
type RedactionRule struct {
	Kind    string `json:"kind"`
	Action  string `json:"action"`
	Builtin bool   `json:"builtin"`
	Label   string `json:"label,omitempty"`
	Pattern string `json:"pattern,omitempty"`
}

// RedactionPolicy is the enterprise's masking policy. NeverMask lists
// values (shown masked) that are always sent as-is.
type RedactionPolicy struct {
	Rules     []RedactionRule  `json:"rules"`
	NeverMask []NeverMaskEntry `json:"never_mask"`
}

// NeverMaskEntry is a value that is never masked. Only a preview is kept.
type NeverMaskEntry struct {
	ID      string `json:"id"`
	Preview string `json:"preview"`
}

// RedactionEvent is one request in which the gateway found sensitive
// values. Preview is the masked form; the value itself is never stored.
type RedactionEvent struct {
	ID         string    `json:"id"`
	Time       time.Time `json:"time"`
	MemberName string    `json:"member_name"`
	Kind       string    `json:"kind"`
	Label      string    `json:"label,omitempty"`
	Action     string    `json:"action"`
	Preview    string    `json:"preview"`
	Client     string    `json:"client"`
	Count      int       `json:"count"`
}

// Integration is a login, directory or notification connector.
type Integration struct {
	ID         string     `json:"id"`
	Category   string     `json:"category"`
	Region     string     `json:"region"`
	Status     string     `json:"status"`
	SyncedAt   *time.Time `json:"synced_at,omitempty"`
	SyncedUser int        `json:"synced_users,omitempty"`
}

// Page is one page of a list.
type Page[T any] struct {
	Items    []T `json:"items"`
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
}
