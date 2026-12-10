package modelflare

// JSON shapes of the Enterprise Admin API v1. Times are Unix seconds and
// amounts are US dollars.

type Enterprise struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	KeyPrefix  string `json:"key_prefix"`
	Status     string `json:"status"`
	CreatedAt  int64  `json:"created_at"`
	ConsoleURL string `json:"console_url"`
	Actor      *struct {
		UserID int    `json:"user_id"`
		Role   string `json:"role"`
	} `json:"actor,omitempty"`
}

type Budget struct {
	Mode     string  `json:"mode"`
	LimitUSD float64 `json:"limit_usd"`
	UsedUSD  float64 `json:"used_usd"`
	Period   int     `json:"period"`
}

type Member struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	Email        string `json:"email"`
	Role         string `json:"role"`
	Status       string `json:"status"`
	DepartmentID int    `json:"department_id"`
	ExternalID   string `json:"external_id"`
	ContactEmail string `json:"contact_email"`
	Source       string `json:"source"`
	Budget       Budget `json:"budget"`
	KeyCount     int    `json:"key_count"`
	JoinedAt     int64  `json:"joined_at"`
	LastLoginAt  int64  `json:"last_login_at"`
}

type Department struct {
	ID            int      `json:"id"`
	Name          string   `json:"name"`
	ManagerUserID int      `json:"manager_user_id"`
	ManagerName   string   `json:"manager_name"`
	MemberCount   int      `json:"member_count"`
	Budget        Budget   `json:"budget"`
	AllowedModels []string `json:"allowed_models"`
}

type Key struct {
	ID           int      `json:"id"`
	Name         string   `json:"name"`
	MemberUserID int      `json:"member_user_id"`
	Masked       string   `json:"masked"`
	Status       string   `json:"status"`
	CreatedAt    int64    `json:"created_at"`
	LastUsedAt   int64    `json:"last_used_at"`
	UsedUSD      float64  `json:"used_usd"`
	LimitUSD     *float64 `json:"limit_usd"`
	ExpiresAt    int64    `json:"expires_at"`
	Models       []string `json:"models"`
	AllowedIPs   []string `json:"allowed_ips"`
	// Group is the key's route, "auto" for a smart key, whose
	// RoutingStrategy says how it picks among the routes.
	Group           string   `json:"group"`
	FallbackGroups  []string `json:"fallback_groups"`
	RoutingStrategy string   `json:"routing_strategy"`
}

// Group is a route keys can send their requests through: GET /groups.
// Ratio multiplies the list price; ModelRatioOnly routes price each model
// on its own instead.
type Group struct {
	ID               string  `json:"id"`
	Label            string  `json:"label"`
	Description      string  `json:"description"`
	Note             string  `json:"note"`
	Family           string  `json:"family"`
	ContentType      string  `json:"content_type"`
	Kind             string  `json:"kind"`
	Ratio            float64 `json:"ratio"`
	ModelRatioOnly   bool    `json:"model_ratio_only"`
	Default          bool    `json:"default"`
	Recommended      bool    `json:"recommended"`
	RPM              int     `json:"rpm"`
	Unlocked         bool    `json:"unlocked"`
	FallbackRequired bool    `json:"fallback_required"`
	UnlockTopupUSD   float64 `json:"unlock_topup_usd"`
}

// Invitation is GET /invitations: status is pending, expired, accepted or
// revoked.
type Invitation struct {
	ID             int      `json:"id"`
	Email          string   `json:"email"`
	Role           string   `json:"role"`
	BudgetMode     string   `json:"budget_mode"`
	BudgetLimitUSD *float64 `json:"budget_limit_usd"`
	Status         string   `json:"status"`
	InvitedBy      int      `json:"invited_by"`
	CreatedAt      int64    `json:"created_at"`
	ExpiresAt      int64    `json:"expires_at"`
}

// Creation is an image or video a member made: GET /creations.
type Creation struct {
	ID          string  `json:"id"`
	MemberID    int     `json:"member_id"`
	Type        string  `json:"type"`
	Model       string  `json:"model"`
	Prompt      string  `json:"prompt"`
	CostUSD     float64 `json:"cost_usd"`
	CreatedAt   int64   `json:"created_at"`
	CompletedAt int64   `json:"completed_at"`
	Outputs     []struct {
		ID       string `json:"id"`
		Type     string `json:"type"`
		URL      string `json:"url"`
		CoverURL string `json:"cover_url"`
		Width    int    `json:"width"`
		Height   int    `json:"height"`
		Saving   bool   `json:"saving"`
	} `json:"outputs"`
}

type CreatedKey struct {
	Key    Key    `json:"key"`
	Secret string `json:"secret"`
}

// Model prices are list prices per million tokens, before group discounts;
// zero for models billed per request.
type Model struct {
	ID                  string  `json:"id"`
	Vendor              string  `json:"vendor"`
	InputPerMTokUSD     float64 `json:"input_per_mtok_usd"`
	OutputPerMTokUSD    float64 `json:"output_per_mtok_usd"`
	CacheReadPerMTokUSD float64 `json:"cache_read_per_mtok_usd"`
	// Groups are the routes that carry the model.
	Groups []string `json:"groups"`
}

type UsageRow struct {
	Key                 string  `json:"key"`
	Label               string  `json:"label"`
	Requests            int64   `json:"requests"`
	SpendUSD            float64 `json:"spend_usd"`
	InputTokens         int64   `json:"input_tokens"`
	OutputTokens        int64   `json:"output_tokens"`
	UncachedInputTokens int64   `json:"uncached_input_tokens"`
	CacheReadTokens     int64   `json:"cache_read_tokens"`
	CacheWriteTokens    int64   `json:"cache_write_tokens"`
	ActiveMembers       int     `json:"active_members"`
	LastAt              int64   `json:"last_at"`
}

// CacheRebuilds answers /usage/cache-rebuilds.
type CacheRebuilds struct {
	Items []struct {
		MemberID         int     `json:"member_id"`
		Model            string  `json:"model"`
		Rebuilds         int64   `json:"rebuilds"`
		CacheWriteTokens int64   `json:"cache_write_tokens"`
		SpendUSD         float64 `json:"spend_usd"`
	} `json:"items"`
}

// Features answers /settings.
type Features struct {
	Redaction       bool             `json:"redaction"`
	UsageLabels     bool             `json:"usage_labels"`
	MemberKeys      bool             `json:"member_keys"`
	ReportTimezone  string           `json:"report_timezone"`
	UsageClassifier *UsageClassifier `json:"usage_classifier"`
}

// UsageClassifier is the enterprise-wide key and model that label what
// requests are for; Status is "active" or "key_unavailable".
type UsageClassifier struct {
	KeyID  int    `json:"key_id"`
	Model  string `json:"model"`
	Status string `json:"status"`
}

type Usage struct {
	From    int64  `json:"from"`
	To      int64  `json:"to"`
	GroupBy string `json:"group_by"`
	// Timezone is where day and week rows begin; their keys are its dates.
	Timezone string     `json:"timezone"`
	Totals   UsageRow   `json:"totals"`
	Rows     []UsageRow `json:"rows"`
	// Imported is history imported from another platform, apart from
	// Totals and Rows; nil when the range has none.
	Imported *ImportedUsage `json:"imported"`
}

// ImportedUsage is the imported part of /usage/summary.
type ImportedUsage struct {
	Totals UsageRow   `json:"totals"`
	Rows   []UsageRow `json:"rows"`
}

// UsageImports answers /usage/imports.
type UsageImports struct {
	Imports []UsageImport  `json:"imports"`
	Users   []ImportedUser `json:"users"`
}

// UsageImport is one upload of history from another platform.
type UsageImport struct {
	ID        int      `json:"id"`
	Source    string   `json:"source"`
	FileNames []string `json:"file_names"`
	FirstDay  string   `json:"first_day"`
	LastDay   string   `json:"last_day"`
	Requests  int64    `json:"requests"`
	SpendUSD  float64  `json:"spend_usd"`
	CreatedAt int64    `json:"created_at"`
	CreatedBy string   `json:"created_by"`
}

// ImportedUser is an old-platform user; MemberID 0 is nobody.
type ImportedUser struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	MemberID int    `json:"member_id"`
	Requests int64  `json:"requests"`
}

type Log struct {
	ID              int     `json:"id"`
	Time            int64   `json:"time"`
	MemberUserID    int     `json:"member_user_id"`
	KeyName         string  `json:"key_name"`
	Model           string  `json:"model"`
	InputTokens     int64   `json:"input_tokens"`
	OutputTokens    int64   `json:"output_tokens"`
	CacheReadTokens int64   `json:"cache_read_tokens"`
	Redactions      int     `json:"redactions"`
	Client          string  `json:"client"`
	CostUSD         float64 `json:"cost_usd"`
	LatencyMs       int     `json:"latency_ms"`
	Stream          bool    `json:"stream"`
	Status          string  `json:"status"`
}

type AuditLog struct {
	ID         int64          `json:"id"`
	Time       int64          `json:"time"`
	ActorID    int            `json:"actor_id"`
	Actor      string         `json:"actor"`
	ActorScope string         `json:"actor_scope"`
	Action     string         `json:"action"`
	TargetType string         `json:"target_type"`
	TargetID   int            `json:"target_id"`
	Detail     map[string]any `json:"detail"`
}

type Topup struct {
	ID        int     `json:"id"`
	Time      int64   `json:"time"`
	AmountUSD float64 `json:"amount_usd"`
	Method    string  `json:"method"`
	Status    string  `json:"status"`
	Invoice   bool    `json:"invoice"`
	TradeNo   string  `json:"trade_no"`
}

// RedactionPolicy is the gateway's masking policy: every built-in kind, then
// the custom rules.
type RedactionPolicy struct {
	Rules []struct {
		Kind    string `json:"kind"`
		Action  string `json:"action"`
		Builtin bool   `json:"builtin"`
		Label   string `json:"label"`
		Pattern string `json:"pattern"`
	} `json:"rules"`
	NeverMask []struct {
		ID      string `json:"id"`
		Preview string `json:"preview"`
	} `json:"never_mask"`
}

type RedactionEvent struct {
	ID       int64  `json:"id"`
	Time     int64  `json:"time"`
	MemberID int    `json:"member_id"`
	KeyID    int    `json:"key_id"`
	Kind     string `json:"kind"`
	Label    string `json:"label"`
	Action   string `json:"action"`
	Preview  string `json:"preview"`
	Count    int    `json:"count"`
	Client   string `json:"client"`
}

type RedactionSummary struct {
	Total    int            `json:"total"`
	ByAction map[string]int `json:"by_action"`
	ByKind   map[string]int `json:"by_kind"`
}

type Wallet struct {
	BalanceUSD    float64 `json:"balance_usd"`
	AlertBelowUSD float64 `json:"alert_below_usd"`
	Topups        []Topup `json:"topups"`
	TopupURL      string  `json:"topup_url"`
}

// Page is one page of a list.
type Page[T any] struct {
	Items    []T `json:"items"`
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
}

// List is an unpaged list.
type List[T any] struct {
	Items []T `json:"items"`
}

// CategoryUsage is GET /usage/categories: spend per member and category.
type CategoryUsage struct {
	From       int64    `json:"from"`
	To         int64    `json:"to"`
	Categories []string `json:"categories"`
	Rows       []struct {
		MemberUserID int     `json:"member_user_id"`
		Category     string  `json:"category"`
		Requests     int64   `json:"requests"`
		CostUSD      float64 `json:"cost_usd"`
	} `json:"rows"`
	Unlabeled struct {
		Requests int64   `json:"requests"`
		CostUSD  float64 `json:"cost_usd"`
	} `json:"unlabeled"`
}
