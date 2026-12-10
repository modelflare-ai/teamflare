// Package demo is the data source behind the guest workspace: a fictional
// company with a month of history, regenerated every hour so it always looks
// current. It is read-only and never talks to Modelflare.
package demo

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/modelflare-ai/teamflare/internal/source"
)

// Source serves the demo company in the viewer's language.
type Source struct {
	mu    sync.Mutex
	cache map[string]*dataset
	now   func() time.Time
}

// New returns the demo source.
func New() *Source {
	return &Source{cache: map[string]*dataset{}, now: time.Now}
}

var _ source.Source = (*Source)(nil)

func (s *Source) data(ctx context.Context) *dataset {
	lang := source.Lang(ctx)
	lc, ok := locales[lang]
	if !ok {
		lang, lc = "en", locales["en"]
	}
	anchor := s.now().UTC().Truncate(time.Hour)
	s.mu.Lock()
	defer s.mu.Unlock()
	if d, ok := s.cache[lang]; ok && d.anchor.Equal(anchor) {
		return d
	}
	d := generate(lc, anchor)
	s.cache[lang] = d
	return d
}

func (s *Source) Workspace(ctx context.Context) (source.Workspace, error) {
	return s.data(ctx).ws, nil
}

func (s *Source) Overview(ctx context.Context) (source.Overview, error) {
	d := s.data(ctx)
	o := source.Overview{PeriodDays: periodDays, BalanceUSD: d.wallet.BalanceUSD}
	var totals source.UsageTotals
	for _, e := range d.usage {
		totals.Add(e.totals)
	}
	o.SpendUSD = round2(totals.SpendUSD)
	o.Requests = totals.Requests
	for _, dep := range d.departments {
		o.BudgetUSD += dep.Budget.LimitUSD
	}
	weekAgo := d.anchor.AddDate(0, 0, -7)
	for _, m := range d.members {
		if m.Status != "active" {
			continue
		}
		o.TotalMembers++
		if m.LastActiveAt != nil && m.LastActiveAt.After(weekAgo) {
			o.ActiveMembers++
		}
		if m.Budget.NearLimit() {
			o.NearLimit++
		}
	}
	redactions := 0
	for _, e := range d.events {
		redactions += e.Count
	}
	o.Redactions = &redactions
	o.Daily = append(slices.Clone(d.history), d.report("day", periodDays).Rows...)
	o.TopDepartments = topRows(d.report("department", periodDays).Rows, 6)
	o.TopModels = topRows(d.report("model", periodDays).Rows, 5)
	return o, nil
}

func topRows(rows []source.UsageRow, n int) []source.UsageRow {
	if len(rows) > n {
		rows = rows[:n]
	}
	return rows
}

func (s *Source) Departments(ctx context.Context) ([]source.Department, error) {
	return slices.Clone(s.data(ctx).departments), nil
}

func (s *Source) Members(ctx context.Context, q source.MemberQuery) (source.Page[source.Member], error) {
	d := s.data(ctx)
	search := strings.ToLower(strings.TrimSpace(q.Search))
	var out []source.Member
	for _, m := range d.members {
		if q.DepartmentID != "" && m.DepartmentID != q.DepartmentID {
			continue
		}
		if q.Status != "" && m.Status != q.Status {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(m.Name), search) &&
			!strings.Contains(strings.ToLower(m.Email), search) {
			continue
		}
		out = append(out, m)
	}
	slices.SortStableFunc(out, func(a, b source.Member) int { return cmp.Compare(b.SpendUSD, a.SpendUSD) })
	return source.Paginate(out, q.PageQuery), nil
}

func (s *Source) Member(ctx context.Context, id string) (source.Member, error) {
	d := s.data(ctx)
	if i := memberIndex(d.members, id); i >= 0 {
		return d.members[i], nil
	}
	return source.Member{}, source.ErrNotFound
}

func (s *Source) Keys(ctx context.Context, q source.KeyQuery) (source.Page[source.APIKey], error) {
	d := s.data(ctx)
	search := strings.ToLower(strings.TrimSpace(q.Search))
	var out []source.APIKey
	for _, k := range d.keys {
		if q.MemberID != "" && k.MemberID != q.MemberID {
			continue
		}
		if q.Status != "" && k.Status != q.Status {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(k.Name), search) &&
			!strings.Contains(strings.ToLower(k.Masked), search) {
			continue
		}
		out = append(out, k)
	}
	slices.SortStableFunc(out, func(a, b source.APIKey) int { return cmp.Compare(b.SpendUSD, a.SpendUSD) })
	return source.Paginate(out, q.PageQuery), nil
}

func (s *Source) Models(context.Context) ([]source.Model, error) {
	out := slices.Clone(demoModels)
	for i := range out {
		out[i].Groups = demoModelGroups(out[i].ID)
	}
	return out, nil
}

func (s *Source) Usage(ctx context.Context, q source.UsageQuery) (source.UsageReport, error) {
	d := s.data(ctx)
	if q.GroupBy == "week" {
		return d.weekly(q.Days), nil
	}
	days := q.Days
	if days <= 0 || days > periodDays {
		days = periodDays
	}
	groupBy := q.GroupBy
	switch groupBy {
	case "day", "member", "department", "model", "client":
	default:
		groupBy = "day"
	}
	if q.MaxInput > 0 || q.MaxOutput > 0 {
		return d.smallReport(groupBy, days), nil
	}
	if groupBy == "day" && q.Days > periodDays {
		return d.longDaily(min(q.Days, source.CalendarDays)), nil
	}
	return d.report(groupBy, days), nil
}

// longDaily is the day report over more days than the detailed period: the
// calendar history, which has spend and requests only, then the detail.
func (d *dataset) longDaily(days int) source.UsageReport {
	out := d.report("day", periodDays)
	older := d.history[max(0, len(d.history)-(days-periodDays)):]
	rows := slices.Clone(older)
	for _, r := range older {
		out.Totals.Add(r.UsageTotals)
	}
	out.Rows = append(rows, out.Rows...)
	out.Totals.SpendUSD = round2(out.Totals.SpendUSD)
	if len(rows) > 0 {
		out.From = rows[0].Key
	}
	return out
}

func (s *Source) Features(context.Context) (source.Features, error) {
	// The demo's days are UTC days.
	return source.Features{Redaction: true, UsageLabels: true, MemberKeys: true, ReportTimezone: "UTC"}, nil
}

// UsageImports is empty: the demo company has always used Modelflare, and
// a guest's import is refused before it is stored.
func (s *Source) UsageImports(context.Context) (source.UsageImports, error) {
	return source.UsageImports{Imports: []source.UsageImport{}, Users: []source.ImportedUser{}}, nil
}

func (s *Source) CacheRebuilds(ctx context.Context, days int) ([]source.CacheRebuild, error) {
	return s.data(ctx).cacheRebuilds(days), nil
}

// report aggregates the last days days of usage by groupBy. Day rows come
// oldest first; every other grouping comes by spend, highest first.
func (d *dataset) report(groupBy string, days int) source.UsageReport {
	return d.reportOf(groupBy, days, func(e usageEntry) source.UsageTotals { return e.totals })
}

// reportOf is report over the part of each entry that part returns.
func (d *dataset) reportOf(groupBy string, days int, part func(usageEntry) source.UsageTotals) source.UsageReport {
	first := periodDays - days
	active := map[string]map[int]bool{}
	rows := map[string]*source.UsageRow{}
	var order []string
	row := func(key, label string) *source.UsageRow {
		if r, ok := rows[key]; ok {
			return r
		}
		r := &source.UsageRow{Key: key, Label: label}
		rows[key] = r
		order = append(order, key)
		return r
	}
	if groupBy == "day" {
		for i := first; i < periodDays; i++ {
			row(d.days[i], d.days[i])
		}
	}
	var totals source.UsageTotals
	for _, e := range d.usage {
		if e.day < first {
			continue
		}
		t := part(e)
		if t.Requests == 0 {
			continue
		}
		totals.Add(t)
		m := d.members[e.member]
		var r *source.UsageRow
		switch groupBy {
		case "day":
			r = rows[d.days[e.day]]
		case "member":
			r = row(m.ID, m.Name)
		case "department":
			r = row(m.DepartmentID, d.departmentName(m.DepartmentID))
		case "model":
			r = row(e.model, e.model)
		case "client":
			r = row(d.states[e.member].client, d.states[e.member].client)
		}
		r.Add(t)
		if active[r.Key] == nil {
			active[r.Key] = map[int]bool{}
		}
		active[r.Key][e.member] = true
	}
	out := source.UsageReport{
		From:    d.days[first],
		To:      d.days[periodDays-1],
		GroupBy: groupBy,
		Totals:  totals,
	}
	out.Totals.SpendUSD = round2(out.Totals.SpendUSD)
	for _, key := range order {
		r := *rows[key]
		r.SpendUSD = round2(r.SpendUSD)
		r.ActiveMembers = len(active[key])
		out.Rows = append(out.Rows, r)
	}
	if groupBy != "day" {
		slices.SortStableFunc(out.Rows, func(a, b source.UsageRow) int { return cmp.Compare(b.SpendUSD, a.SpendUSD) })
	}
	return out
}

func (d *dataset) departmentName(id string) string {
	for _, dep := range d.departments {
		if dep.ID == id {
			return dep.Name
		}
	}
	return id
}

func (s *Source) Logs(ctx context.Context, q source.LogQuery) (source.Page[source.RequestLog], error) {
	d := s.data(ctx)
	var out []source.RequestLog
	for _, l := range d.logs {
		if q.MemberID != "" && l.MemberID != q.MemberID {
			continue
		}
		if q.Model != "" && l.Model != q.Model {
			continue
		}
		if q.Status != "" && l.Status != q.Status {
			continue
		}
		out = append(out, l)
	}
	return source.Paginate(out, q.PageQuery), nil
}

func (s *Source) AuditLogs(ctx context.Context, q source.PageQuery) (source.Page[source.AuditEntry], error) {
	return source.Paginate(s.data(ctx).audit, q), nil
}

func (s *Source) Wallet(ctx context.Context) (source.Wallet, error) {
	w := s.data(ctx).wallet
	w.Topups = slices.Clone(w.Topups)
	return w, nil
}

func (s *Source) RedactionPolicy(ctx context.Context) (source.RedactionPolicy, error) {
	p := s.data(ctx).policy
	p.Rules = slices.Clone(p.Rules)
	p.NeverMask = slices.Clone(p.NeverMask)
	return p, nil
}

func (s *Source) RedactionEvents(ctx context.Context, q source.PageQuery) (source.Page[source.RedactionEvent], error) {
	return source.Paginate(s.data(ctx).events, q), nil
}

func (s *Source) Integrations(ctx context.Context) ([]source.Integration, error) {
	return slices.Clone(s.data(ctx).integrations), nil
}

// Viewers are the people a guest can look at the demo as: the owner, then an
// ordinary member who has keys.
func (s *Source) Viewers(ctx context.Context) []source.Member {
	members := s.data(ctx).members
	var owner, member *source.Member
	for i, m := range members {
		if m.Status != "active" {
			continue
		}
		if owner == nil && m.Role == "owner" {
			owner = &members[i]
		}
		if member == nil && m.Role == "member" && m.KeyCount > 0 {
			member = &members[i]
		}
	}
	if owner == nil || member == nil {
		return nil
	}
	return []source.Member{*owner, *member}
}

// demoCategories is how each demo department splits its work.
var demoCategories = map[string]map[string]float64{
	"dep_eng":       {"coding": 0.58, "analysis": 0.12, "research": 0.10, "writing": 0.08, "translation": 0.02, "support": 0.02, "other": 0.08},
	"dep_product":   {"writing": 0.34, "research": 0.22, "analysis": 0.18, "coding": 0.10, "translation": 0.06, "support": 0.02, "other": 0.08},
	"dep_design":    {"writing": 0.30, "research": 0.25, "translation": 0.10, "analysis": 0.10, "coding": 0.10, "other": 0.15},
	"dep_data":      {"analysis": 0.46, "coding": 0.30, "research": 0.10, "writing": 0.06, "other": 0.08},
	"dep_marketing": {"writing": 0.50, "translation": 0.20, "research": 0.14, "analysis": 0.08, "other": 0.08},
	"dep_success":   {"support": 0.62, "writing": 0.14, "translation": 0.12, "research": 0.04, "other": 0.08},
	"":              {"coding": 0.25, "writing": 0.25, "research": 0.15, "analysis": 0.15, "translation": 0.05, "support": 0.05, "other": 0.10},
}

func (s *Source) UsageCategories(ctx context.Context, days int) (source.CategoryUsage, error) {
	report, err := s.Usage(ctx, source.UsageQuery{Days: days, GroupBy: "department"})
	if err != nil {
		return source.CategoryUsage{}, err
	}
	out := source.CategoryUsage{
		Days:       days,
		Categories: []string{"coding", "analysis", "writing", "research", "translation", "support", "other"},
		Rows:       []source.CategoryRow{},
	}
	for _, row := range report.Rows {
		shares := demoCategories[row.Key]
		if shares == nil {
			shares = demoCategories[""]
		}
		for _, category := range out.Categories {
			share := shares[category]
			if share == 0 {
				continue
			}
			out.Rows = append(out.Rows, source.CategoryRow{
				DepartmentID: row.Key, Category: category,
				Requests: int64(float64(row.Requests) * share), SpendUSD: round2(row.SpendUSD * share),
			})
		}
	}
	return out, nil
}
