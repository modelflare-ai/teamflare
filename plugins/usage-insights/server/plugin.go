// Package usageinsights shows how far the company has taken up AI and what
// for: who uses it week by week, which departments lag, which tools people
// work in, who has a seat but does not use it, and what requests are for.
//
// It follows what adoption dashboards for coding assistants report (active
// users against seats, by team and by editor) and reads only metadata:
// members' last activity, usage by week and by calling tool, and the
// category label Modelflare's gateway puts on each request, from the tool
// and keywords in the latest message, or from a model the workspace chose
// (see source.UsageClassifier). No request content is kept or read.
package usageinsights

import (
	"cmp"
	"context"
	"math"
	"slices"
	"time"

	"github.com/modelflare-ai/teamflare/internal/plugin"
	"github.com/modelflare-ai/teamflare/internal/source"
)

// Categories in display order.
var Categories = []string{"coding", "analysis", "writing", "research", "translation", "support", "other"}

// trendWeeks is how many weeks the adoption trend shows.
const trendWeeks = 12

// Plugin is the usage insights plugin.
type Plugin struct{}

// New returns the plugin.
func New() Plugin { return Plugin{} }

func (Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: "usage-insights", Version: "0.2.0", Category: "insights", Options: []plugin.Option{
		// idle_names lists who has a seat but does not use it; off, only
		// the count shows, which suits a plugin every member can open.
		{Key: "idle_names", Default: true},
		// uses shows what requests are for.
		{Key: "uses", Default: true},
	}}
}

func (Plugin) Register(r plugin.Router) {
	r.Get("summary", summary)
}

// WeekRow is one week of the adoption trend; Week is its Monday.
type WeekRow struct {
	Week     string  `json:"week"`
	Active   int     `json:"active"`
	SpendUSD float64 `json:"spend_usd"`
}

// DepartmentRow is one department's uptake and use. Active counts members
// who used AI in the period; Shares splits its labeled spend by category.
type DepartmentRow struct {
	ID       string             `json:"id"`
	Name     string             `json:"name"`
	Members  int                `json:"members"`
	Active   int                `json:"active"`
	SpendUSD float64            `json:"spend_usd"`
	Shares   map[string]float64 `json:"shares"`
}

// ToolRow is one calling tool: how many members used it and what it cost.
// Key "" holds requests from before Modelflare logged the tool.
type ToolRow struct {
	Key      string  `json:"key"`
	Members  int     `json:"members"`
	Requests int64   `json:"requests"`
	SpendUSD float64 `json:"spend_usd"`
}

// IdleMember has a seat but did not use AI in the period. LastActiveAt is
// nil for someone who never has.
type IdleMember struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Department   string     `json:"department"`
	LastActiveAt *time.Time `json:"last_active_at"`
	KeyCount     int        `json:"key_count"`
}

// CategoryRow is one category's share of labeled spend.
type CategoryRow struct {
	Key      string  `json:"key"`
	Share    float64 `json:"share"`
	SpendUSD float64 `json:"spend_usd"`
	Requests int64   `json:"requests"`
}

// Summary is the plugin's report over the last Days days. IdleCount and
// NeverUsed count the seats not in use; Idle names them unless the option
// is off. Uses is false when the use breakdown is switched off here; Labels
// is false when the workspace switched labeling off; Classifier is the
// model that labels requests, nil for keywords; Unlabeled is spend without
// a label, from before labeling began or while it was off.
type Summary struct {
	Days        int                     `json:"days"`
	Members     int                     `json:"members"`
	Active      int                     `json:"active"`
	Weekly      []WeekRow               `json:"weekly"`
	Departments []DepartmentRow         `json:"departments"`
	Tools       []ToolRow               `json:"tools"`
	IdleCount   int                     `json:"idle_count"`
	NeverUsed   int                     `json:"never_used"`
	Idle        []IdleMember            `json:"idle"`
	Uses        bool                    `json:"uses"`
	Labels      bool                    `json:"labels"`
	Classifier  *source.UsageClassifier `json:"classifier"`
	Categories  []CategoryRow           `json:"categories"`
	Unlabeled   source.UsageTotals      `json:"unlabeled"`
}

func summary(c *plugin.Call) (any, error) {
	days := c.IntQuery("days", 30)
	if days != 7 && days != 30 && days != 90 {
		days = 30
	}
	ctx := c.Context()
	members, err := allMembers(ctx, c.Source)
	if err != nil {
		return nil, err
	}
	departments, err := c.Source.Departments(ctx)
	if err != nil {
		return nil, err
	}
	weekly, err := c.Source.Usage(ctx, source.UsageQuery{Days: trendWeeks * 7, GroupBy: "week"})
	if err != nil {
		return nil, err
	}
	tools, err := c.Source.Usage(ctx, source.UsageQuery{Days: days, GroupBy: "client"})
	if err != nil {
		return nil, err
	}
	out := Summary{Days: days, Uses: c.Option("uses"), Categories: []CategoryRow{},
		Weekly: []WeekRow{}, Departments: []DepartmentRow{}, Tools: []ToolRow{}, Idle: []IdleMember{}}
	var categories source.CategoryUsage
	if out.Uses {
		if categories, err = c.Source.UsageCategories(ctx, days); err != nil {
			return nil, err
		}
		features, err := c.Source.Features(ctx)
		if err != nil {
			return nil, err
		}
		out.Labels, out.Unlabeled = features.UsageLabels, categories.Unlabeled
		if out.Labels {
			out.Classifier = features.UsageClassifier
		}
	}
	for _, w := range weekly.Rows {
		out.Weekly = append(out.Weekly, WeekRow{Week: w.Key, Active: w.ActiveMembers, SpendUSD: w.SpendUSD})
	}
	for _, t := range tools.Rows {
		out.Tools = append(out.Tools, ToolRow{Key: t.Key, Members: t.ActiveMembers, Requests: t.Requests, SpendUSD: t.SpendUSD})
	}

	// Uptake per department, from each member's last activity.
	cutoff := time.Now().AddDate(0, 0, -days)
	byDept := map[string]*DepartmentRow{}
	var order []string
	names := map[string]string{}
	for _, d := range departments {
		names[d.ID] = d.Name
		byDept[d.ID] = &DepartmentRow{ID: d.ID, Name: d.Name, Shares: map[string]float64{}}
		order = append(order, d.ID)
	}
	for _, m := range members {
		if m.Status != "active" {
			continue
		}
		d := byDept[m.DepartmentID]
		if d == nil {
			d = &DepartmentRow{ID: m.DepartmentID, Shares: map[string]float64{}}
			byDept[m.DepartmentID] = d
			order = append(order, m.DepartmentID)
		}
		d.Members++
		out.Members++
		if m.LastActiveAt != nil && m.LastActiveAt.After(cutoff) {
			d.Active++
			out.Active++
			continue
		}
		out.IdleCount++
		if m.LastActiveAt == nil {
			out.NeverUsed++
		}
		out.Idle = append(out.Idle, IdleMember{
			ID: m.ID, Name: m.Name, Department: names[m.DepartmentID],
			LastActiveAt: m.LastActiveAt, KeyCount: m.KeyCount,
		})
	}
	// Never-used first, then the longest idle.
	slices.SortStableFunc(out.Idle, func(a, b IdleMember) int {
		switch {
		case a.LastActiveAt == nil && b.LastActiveAt == nil:
			return 0
		case a.LastActiveAt == nil:
			return -1
		case b.LastActiveAt == nil:
			return 1
		}
		return a.LastActiveAt.Compare(*b.LastActiveAt)
	})

	if !c.Option("idle_names") {
		out.Idle = []IdleMember{}
	}

	// What requests were for, overall and per department.
	totals := map[string]*CategoryRow{}
	for _, k := range Categories {
		totals[k] = &CategoryRow{Key: k}
	}
	var labeled float64
	for _, row := range categories.Rows {
		t := totals[row.Category]
		if t == nil {
			t = totals["other"]
		}
		t.SpendUSD += row.SpendUSD
		t.Requests += row.Requests
		labeled += row.SpendUSD
		if d := byDept[row.DepartmentID]; d != nil {
			d.SpendUSD += row.SpendUSD
			d.Shares[t.Key] += row.SpendUSD
		}
	}
	for _, k := range Categories {
		if !out.Uses {
			break
		}
		t := *totals[k]
		if labeled > 0 {
			t.Share = t.SpendUSD / labeled
		}
		t.SpendUSD = round2(t.SpendUSD)
		out.Categories = append(out.Categories, t)
	}
	slices.SortStableFunc(out.Categories, func(a, b CategoryRow) int { return cmp.Compare(b.SpendUSD, a.SpendUSD) })
	for _, id := range order {
		d := *byDept[id]
		if d.Members == 0 {
			continue
		}
		for k, v := range d.Shares {
			d.Shares[k] = v / d.SpendUSD
		}
		d.SpendUSD = round2(d.SpendUSD)
		out.Departments = append(out.Departments, d)
	}
	// Lowest uptake first: that is where an administrator can help.
	slices.SortStableFunc(out.Departments, func(a, b DepartmentRow) int {
		return cmp.Compare(float64(a.Active)/float64(a.Members), float64(b.Active)/float64(b.Members))
	})
	return out, nil
}

func allMembers(ctx context.Context, s source.Source) ([]source.Member, error) {
	var out []source.Member
	for page := 1; ; page++ {
		p, err := s.Members(ctx, source.MemberQuery{PageQuery: source.PageQuery{Page: page, PageSize: 100}})
		if err != nil {
			return nil, err
		}
		out = append(out, p.Items...)
		if len(p.Items) == 0 || len(out) >= p.Total {
			return out, nil
		}
	}
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
