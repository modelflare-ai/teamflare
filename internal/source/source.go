package source

import (
	"context"
	"errors"
	"strings"
)

// Source is where a workspace's data comes from. The demo source serves the
// guest workspace; the Modelflare source reads the Enterprise Admin API.
type Source interface {
	Workspace(ctx context.Context) (Workspace, error)
	Overview(ctx context.Context) (Overview, error)
	Departments(ctx context.Context) ([]Department, error)
	Members(ctx context.Context, q MemberQuery) (Page[Member], error)
	Member(ctx context.Context, id string) (Member, error)
	Keys(ctx context.Context, q KeyQuery) (Page[APIKey], error)
	Models(ctx context.Context) ([]Model, error)
	Usage(ctx context.Context, q UsageQuery) (UsageReport, error)
	Logs(ctx context.Context, q LogQuery) (Page[RequestLog], error)
	AuditLogs(ctx context.Context, q PageQuery) (Page[AuditEntry], error)
	Wallet(ctx context.Context) (Wallet, error)
	RedactionPolicy(ctx context.Context) (RedactionPolicy, error)
	RedactionEvents(ctx context.Context, q PageQuery) (Page[RedactionEvent], error)
	Integrations(ctx context.Context) ([]Integration, error)
	UsageCategories(ctx context.Context, days int) (CategoryUsage, error)
	Features(ctx context.Context) (Features, error)
	CacheRebuilds(ctx context.Context, days int) ([]CacheRebuild, error)
	UsageImports(ctx context.Context) (UsageImports, error)
	// Groups lists the routes keys may use.
	Groups(ctx context.Context) ([]Group, error)
	// Invitations lists the invitations nobody has accepted or revoked
	// yet, expired ones included.
	Invitations(ctx context.Context) ([]PendingInvitation, error)
	Creations(ctx context.Context, q CreationQuery) (CreationPage, error)
	// TopupInvoice is the PDF invoice of a top-up.
	TopupInvoice(ctx context.Context, tradeNo string) ([]byte, error)
}

// CreationQuery pages creations, optionally of one member.
type CreationQuery struct {
	MemberID string
	Cursor   string
	Limit    int
}

// ErrNotFound is returned when an id does not exist in the workspace.
var ErrNotFound = errors.New("not found")

// ErrUnavailable is returned for a feature the workspace's source does not
// offer yet.
var ErrUnavailable = errors.New("not available for this workspace")

// PageQuery selects one page. Normalize fills defaults.
type PageQuery struct {
	Page     int
	PageSize int
}

// Normalize clamps the page to sane bounds.
func (q PageQuery) Normalize() PageQuery {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PageSize < 1 {
		q.PageSize = 20
	}
	if q.PageSize > 100 {
		q.PageSize = 100
	}
	return q
}

// MemberQuery filters members.
type MemberQuery struct {
	PageQuery
	DepartmentID string
	Status       string
	Search       string
}

// KeyQuery filters keys. Search matches the name or the masked key.
// Channel is "" for every key, Modelflare's first, "modelflare" for
// Modelflare's only, or a self-built channel's ID.
type KeyQuery struct {
	PageQuery
	MemberID string
	Status   string
	Search   string
	Channel  string
}

// UsageQuery asks for usage over the last Days days grouped by GroupBy:
// "day", "member", "department" or "model".
type UsageQuery struct {
	Days int
	// GroupBy is "day", "week", "member", "department", "model" or "client".
	GroupBy string
	// MaxInput and MaxOutput, when positive, keep only requests with at
	// most that many input tokens (cached ones included) and output tokens.
	MaxInput  int64
	MaxOutput int64
	// Channel is "" for all usage, "modelflare" for Modelflare's only, or a
	// self-built channel's ID.
	Channel string
}

// LogQuery filters request logs. Channel is "" or "modelflare" for
// Modelflare's requests, or a self-built channel's ID for the requests
// read back from it.
type LogQuery struct {
	PageQuery
	MemberID string
	Model    string
	Status   string
	Channel  string
}

// Paginate returns the requested page of items.
func Paginate[T any](items []T, q PageQuery) Page[T] {
	q = q.Normalize()
	start := (q.Page - 1) * q.PageSize
	if start > len(items) {
		start = len(items)
	}
	end := min(start+q.PageSize, len(items))
	out := make([]T, end-start)
	copy(out, items[start:end])
	return Page[T]{Items: out, Total: len(items), Page: q.Page, PageSize: q.PageSize}
}

type langKey struct{}

// WithLang attaches the viewer's language ("en" or "zh-CN") to ctx. The demo
// source uses it to pick names; real sources ignore it.
func WithLang(ctx context.Context, lang string) context.Context {
	return context.WithValue(ctx, langKey{}, lang)
}

// Lang returns the viewer's language, "en" when unset.
func Lang(ctx context.Context) string {
	if v, ok := ctx.Value(langKey{}).(string); ok && v != "" {
		return v
	}
	return "en"
}

// NormalizeLang maps an Accept-Language value or a lang parameter onto the
// languages the console ships.
func NormalizeLang(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if strings.HasPrefix(v, "zh") {
		return "zh-CN"
	}
	return "en"
}
