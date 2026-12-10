// Package mfsource is the data source of a console connected to a Modelflare
// enterprise. It maps the Enterprise Admin API onto the console's data.
package mfsource

import (
	"cmp"
	"context"
	"errors"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelflare-ai/teamflare/internal/modelflare"
	"github.com/modelflare-ai/teamflare/internal/source"
)

const periodDays = 30

// Source reads and writes one connected enterprise.
type Source struct {
	c   *modelflare.Client
	now func() time.Time

	// zone caches the enterprise's report time zone for a minute.
	zoneMu sync.Mutex
	zone   *time.Location
	zoneAt time.Time
}

// New returns the source for the enterprise behind the client's admin key.
func New(c *modelflare.Client) *Source {
	return &Source{c: c, now: time.Now}
}

// Client is the Admin API client the source reads through.
func (s *Source) Client() *modelflare.Client { return s.c }

var (
	_ source.Source = (*Source)(nil)
	_ source.Writer = (*Source)(nil)
)

// mapErr turns Admin API errors the console knows into source errors.
func mapErr(err error) error {
	var apiErr *modelflare.APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
		return source.ErrNotFound
	}
	return err
}

func idString(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func parseID(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n <= 0 {
		return 0, source.ErrNotFound
	}
	return n, nil
}

func unixTime(sec int64) time.Time { return time.Unix(sec, 0).UTC() }

func unixPtr(sec int64) *time.Time {
	if sec <= 0 {
		return nil
	}
	t := unixTime(sec)
	return &t
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func budgetOf(b modelflare.Budget) source.Budget {
	return source.Budget{Mode: b.Mode, LimitUSD: b.LimitUSD, UsedUSD: b.UsedUSD}
}

// MemberOf converts a member as the Admin API returns it.
func MemberOf(m modelflare.Member) source.Member { return memberOf(m) }

func memberOf(m modelflare.Member) source.Member {
	src := m.Source
	if src == "" {
		src = "invite"
	}
	return source.Member{
		ID:           idString(m.ID),
		Name:         m.Name,
		Email:        m.Email,
		DepartmentID: idString(m.DepartmentID),
		Role:         m.Role,
		Status:       m.Status,
		Source:       src,
		Budget:       budgetOf(m.Budget),
		KeyCount:     m.KeyCount,
		JoinedAt:     unixTime(m.JoinedAt),
	}
}

func departmentOf(d modelflare.Department) source.Department {
	models := d.AllowedModels
	if models == nil {
		models = []string{}
	}
	return source.Department{
		ID:            idString(d.ID),
		Name:          d.Name,
		ManagerID:     idString(d.ManagerUserID),
		Manager:       d.ManagerName,
		MemberCount:   d.MemberCount,
		Budget:        budgetOf(d.Budget),
		AllowedModels: models,
	}
}

// parallel runs fns at once and returns the first error.
func parallel(fns ...func() error) error {
	var wg sync.WaitGroup
	errs := make([]error, len(fns))
	for i, fn := range fns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = fn()
		}()
	}
	wg.Wait()
	return errors.Join(errs...)
}

func (s *Source) Workspace(ctx context.Context) (source.Workspace, error) {
	var e modelflare.Enterprise
	if err := s.c.Get(ctx, "/enterprise", nil, &e); err != nil {
		return source.Workspace{}, err
	}
	return source.Workspace{ID: idString(e.ID), Name: e.Name, KeyPrefix: e.KeyPrefix, APIBaseURL: s.c.Base()}, nil
}

// allMembers reads every member, page by page.
func (s *Source) allMembers(ctx context.Context) ([]modelflare.Member, error) {
	var out []modelflare.Member
	for page := 1; page <= 100; page++ {
		var p modelflare.Page[modelflare.Member]
		q := url.Values{"page": {strconv.Itoa(page)}, "page_size": {"100"}}
		if err := s.c.Get(ctx, "/members", q, &p); err != nil {
			return nil, err
		}
		out = append(out, p.Items...)
		if len(p.Items) < 100 || len(out) >= p.Total {
			break
		}
	}
	return out, nil
}

// AllMembers lists every member, without their activity.
func (s *Source) AllMembers(ctx context.Context) ([]source.Member, error) {
	list, err := s.allMembers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]source.Member, 0, len(list))
	for _, m := range list {
		out = append(out, memberOf(m))
	}
	return out, nil
}

func (s *Source) departments(ctx context.Context) ([]modelflare.Department, error) {
	var list modelflare.List[modelflare.Department]
	if err := s.c.Get(ctx, "/departments", nil, &list); err != nil {
		return nil, err
	}
	return list.Items, nil
}

func (s *Source) usage(ctx context.Context, groupBy string, days int, filters ...source.UsageQuery) (modelflare.Usage, error) {
	to := s.now()
	from := to.AddDate(0, 0, -days)
	switch groupBy {
	case "day":
		// Whole local days, so the first bar is not a partial day.
		f := from.In(s.location(ctx))
		from = time.Date(f.Year(), f.Month(), f.Day()+1, 0, 0, 0, 0, f.Location())
	case "week":
		// Whole weeks from a Monday, so the first week is not a partial one.
		from = mondayOf(from, s.location(ctx)).AddDate(0, 0, 7)
	}
	var u modelflare.Usage
	q := url.Values{
		"group_by": {groupBy},
		"from":     {strconv.FormatInt(from.Unix(), 10)},
		"to":       {strconv.FormatInt(to.Unix(), 10)},
	}
	for _, f := range filters {
		if f.MaxInput > 0 {
			q.Set("max_input", strconv.FormatInt(f.MaxInput, 10))
		}
		if f.MaxOutput > 0 {
			q.Set("max_output", strconv.FormatInt(f.MaxOutput, 10))
		}
	}
	err := s.c.Get(ctx, "/usage/summary", q, &u)
	return u, err
}

// mondayOf is the start of t's week in loc.
func mondayOf(t time.Time, loc *time.Location) time.Time {
	t = t.In(loc)
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
	return day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
}

// loadZone reads a report time zone; empty or unknown is UTC.
func loadZone(name string) *time.Location {
	if name == "" || name == "UTC" {
		return time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

// location is where the enterprise's report days begin, read from its
// settings and kept for a minute. It only aligns query ranges; the rows
// come back keyed in the zone Modelflare used.
func (s *Source) location(ctx context.Context) *time.Location {
	s.zoneMu.Lock()
	defer s.zoneMu.Unlock()
	if s.zone != nil && s.now().Sub(s.zoneAt) < time.Minute {
		return s.zone
	}
	f, err := s.Features(ctx)
	if err != nil {
		if s.zone != nil {
			return s.zone
		}
		return time.UTC
	}
	s.zone, s.zoneAt = loadZone(f.ReportTimezone), s.now()
	return s.zone
}

func (s *Source) rememberZone(name string) {
	s.zoneMu.Lock()
	s.zone, s.zoneAt = loadZone(name), s.now()
	s.zoneMu.Unlock()
}

// totalsOf reads a usage row. Input tokens are the uncached part, as in the
// demo, so cache hit rates and costs add up the same for every vendor.
func totalsOf(r modelflare.UsageRow) source.UsageTotals {
	return source.UsageTotals{
		SpendUSD:         r.SpendUSD,
		Requests:         r.Requests,
		InputTokens:      r.UncachedInputTokens,
		OutputTokens:     r.OutputTokens,
		CacheReadTokens:  r.CacheReadTokens,
		CacheWriteTokens: r.CacheWriteTokens,
	}
}

// report maps an Admin API usage answer onto a usage report. Day rows cover
// every day of the period, oldest first; other rows come by spend.
func (s *Source) report(ctx context.Context, u modelflare.Usage, groupBy string, days int) source.UsageReport {
	out := source.UsageReport{GroupBy: groupBy, Totals: totalsOf(u.Totals)}
	out.Totals.SpendUSD = round2(out.Totals.SpendUSD)
	loc := loadZone(u.Timezone)
	today := s.now().In(loc)
	first := today.AddDate(0, 0, -(days - 1))
	out.From = first.Format(time.DateOnly)
	out.To = today.Format(time.DateOnly)
	out.Rows = reportRows(ctx, u.Rows, groupBy, days, loc, today)
	if u.Imported != nil && u.Imported.Totals.Requests > 0 {
		imported := &source.ImportedUsage{
			Totals: totalsOf(u.Imported.Totals),
			Rows:   reportRows(ctx, u.Imported.Rows, groupBy, days, loc, today),
		}
		imported.Totals.SpendUSD = round2(imported.Totals.SpendUSD)
		out.Imported = imported
	}
	return out
}

// reportRows turns summary rows into report rows: every day or week of the
// period for day and week groups, oldest first; any other group by spend,
// highest first.
func reportRows(ctx context.Context, rows []modelflare.UsageRow, groupBy string, days int, loc *time.Location, today time.Time) []source.UsageRow {
	out := []source.UsageRow{}
	first := today.AddDate(0, 0, -(days - 1))
	if groupBy == "day" {
		byDay := map[string]modelflare.UsageRow{}
		for _, r := range rows {
			byDay[r.Key] = r
		}
		for i := 0; i < days; i++ {
			day := first.AddDate(0, 0, i).Format(time.DateOnly)
			row := source.UsageRow{Key: day, Label: day, UsageTotals: totalsOf(byDay[day])}
			row.SpendUSD = round2(row.SpendUSD)
			out = append(out, row)
		}
		return out
	}
	if groupBy == "week" {
		// Every week from the first whole one to the current, oldest first.
		byWeek := map[string]modelflare.UsageRow{}
		for _, r := range rows {
			byWeek[r.Key] = r
		}
		for week := mondayOf(today.AddDate(0, 0, -days), loc).AddDate(0, 0, 7); !week.After(today); week = week.AddDate(0, 0, 7) {
			key := week.Format(time.DateOnly)
			r := byWeek[key]
			row := source.UsageRow{Key: key, Label: key, ActiveMembers: r.ActiveMembers, UsageTotals: totalsOf(r)}
			row.SpendUSD = round2(row.SpendUSD)
			out = append(out, row)
		}
		return out
	}
	for _, r := range rows {
		row := source.UsageRow{Key: r.Key, Label: r.Label, ActiveMembers: r.ActiveMembers, UsageTotals: totalsOf(r)}
		row.SpendUSD = round2(row.SpendUSD)
		if groupBy == "department" && (r.Key == "" || r.Key == "0") {
			row.Key = ""
			row.Label = unassigned(ctx)
		}
		out = append(out, row)
	}
	slices.SortStableFunc(out, func(a, b source.UsageRow) int { return cmp.Compare(b.SpendUSD, a.SpendUSD) })
	return out
}

func unassigned(ctx context.Context) string {
	if source.Lang(ctx) == "zh-CN" {
		return "未分配部门"
	}
	return "No department"
}

func clampDays(days int) int {
	if days <= 0 {
		return periodDays
	}
	return min(days, 365)
}

func (s *Source) Usage(ctx context.Context, q source.UsageQuery) (source.UsageReport, error) {
	days := clampDays(q.Days)
	groupBy := q.GroupBy
	switch groupBy {
	case "day", "week", "member", "department", "model", "client":
	default:
		groupBy = "day"
	}
	u, err := s.usage(ctx, groupBy, days, q)
	if err != nil {
		return source.UsageReport{}, err
	}
	return s.report(ctx, u, groupBy, days), nil
}

func (s *Source) Overview(ctx context.Context) (source.Overview, error) {
	var (
		wallet                        modelflare.Wallet
		byDay, byDep, byModel, recent modelflare.Usage
		members                       []modelflare.Member
		departments                   []modelflare.Department
		redactions                    modelflare.RedactionSummary
	)
	err := parallel(
		func() error { return s.c.Get(ctx, "/wallet", nil, &wallet) },
		func() (err error) { byDay, err = s.usage(ctx, "day", source.CalendarDays); return },
		func() (err error) { byDep, err = s.usage(ctx, "department", periodDays); return },
		func() (err error) { byModel, err = s.usage(ctx, "model", periodDays); return },
		func() (err error) { recent, err = s.usage(ctx, "member", 7); return },
		func() (err error) { members, err = s.allMembers(ctx); return },
		func() (err error) { departments, err = s.departments(ctx); return },
		func() error {
			now := time.Now()
			q := url.Values{
				"from": {strconv.FormatInt(now.AddDate(0, 0, -periodDays).Unix(), 10)},
				"to":   {strconv.FormatInt(now.Unix(), 10)},
			}
			return s.c.Get(ctx, "/redaction/summary", q, &redactions)
		},
	)
	if err != nil {
		return source.Overview{}, err
	}
	daily := s.report(ctx, byDay, "day", source.CalendarDays)
	o := source.Overview{
		PeriodDays: periodDays,
		BalanceUSD: wallet.BalanceUSD,
		Daily:      daily.Rows,
		Redactions: &redactions.Total,
	}
	for _, r := range daily.Rows[len(daily.Rows)-periodDays:] {
		o.SpendUSD += r.SpendUSD
		o.Requests += r.Requests
	}
	o.SpendUSD = round2(o.SpendUSD)
	for _, d := range departments {
		if d.Budget.Mode != "unlimited" {
			o.BudgetUSD += d.Budget.LimitUSD
		}
	}
	activeRecently := map[string]bool{}
	for _, r := range recent.Rows {
		if r.Requests > 0 {
			activeRecently[r.Key] = true
		}
	}
	for _, m := range members {
		if m.Status != "active" {
			continue
		}
		o.TotalMembers++
		if activeRecently[strconv.Itoa(m.ID)] {
			o.ActiveMembers++
		}
		if budgetOf(m.Budget).NearLimit() {
			o.NearLimit++
		}
	}
	o.TopDepartments = top(s.report(ctx, byDep, "department", periodDays).Rows, 6)
	o.TopModels = top(s.report(ctx, byModel, "model", periodDays).Rows, 5)
	return o, nil
}

func top(rows []source.UsageRow, n int) []source.UsageRow {
	if len(rows) > n {
		rows = rows[:n]
	}
	return rows
}

func (s *Source) Departments(ctx context.Context) ([]source.Department, error) {
	list, err := s.departments(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]source.Department, 0, len(list))
	for _, d := range list {
		out = append(out, departmentOf(d))
	}
	return out, nil
}

// withActivity fills spend, requests and last activity over the period.
func withActivity(members []source.Member, u modelflare.Usage) {
	rows := map[string]modelflare.UsageRow{}
	for _, r := range u.Rows {
		rows[r.Key] = r
	}
	for i := range members {
		r := rows[members[i].ID]
		members[i].SpendUSD = round2(r.SpendUSD)
		members[i].Requests = r.Requests
		members[i].LastActiveAt = unixPtrFromRow(r)
	}
}

func unixPtrFromRow(r modelflare.UsageRow) *time.Time { return unixPtr(r.LastAt) }

func (s *Source) Members(ctx context.Context, q source.MemberQuery) (source.Page[source.Member], error) {
	q.PageQuery = q.PageQuery.Normalize()
	query := url.Values{
		"page":      {strconv.Itoa(q.Page)},
		"page_size": {strconv.Itoa(q.PageSize)},
	}
	if q.DepartmentID != "" {
		query.Set("department_id", q.DepartmentID)
	}
	if q.Status != "" {
		query.Set("status", q.Status)
	}
	if q.Search != "" {
		query.Set("q", q.Search)
	}
	var (
		page  modelflare.Page[modelflare.Member]
		usage modelflare.Usage
	)
	err := parallel(
		func() error { return s.c.Get(ctx, "/members", query, &page) },
		func() (err error) { usage, err = s.usage(ctx, "member", periodDays); return },
	)
	if err != nil {
		return source.Page[source.Member]{}, err
	}
	items := make([]source.Member, 0, len(page.Items))
	for _, m := range page.Items {
		items = append(items, memberOf(m))
	}
	withActivity(items, usage)
	return source.Page[source.Member]{Items: items, Total: page.Total, Page: page.Page, PageSize: page.PageSize}, nil
}

func (s *Source) Member(ctx context.Context, id string) (source.Member, error) {
	n, err := parseID(id)
	if err != nil {
		return source.Member{}, err
	}
	var (
		m     modelflare.Member
		usage modelflare.Usage
	)
	err = parallel(
		func() error { return s.c.Get(ctx, "/members/"+strconv.Itoa(n), nil, &m) },
		func() (err error) { usage, err = s.usage(ctx, "member", periodDays); return },
	)
	if err != nil {
		return source.Member{}, mapErr(err)
	}
	out := []source.Member{memberOf(m)}
	withActivity(out, usage)
	return out[0], nil
}

func (s *Source) memberNames(ctx context.Context) (map[string]modelflare.Member, error) {
	members, err := s.allMembers(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]modelflare.Member, len(members))
	for _, m := range members {
		out[strconv.Itoa(m.ID)] = m
	}
	return out, nil
}

func keyOf(k modelflare.Key, members map[string]modelflare.Member) source.APIKey {
	memberID := idString(k.MemberUserID)
	return source.APIKey{
		ID:              idString(k.ID),
		Name:            k.Name,
		MemberID:        memberID,
		MemberName:      members[memberID].Name,
		Masked:          k.Masked,
		Status:          k.Status,
		CreatedAt:       unixTime(k.CreatedAt),
		LastUsedAt:      unixPtr(k.LastUsedAt),
		SpendUSD:        round2(k.UsedUSD),
		LimitUSD:        k.LimitUSD,
		ExpiresAt:       unixPtr(k.ExpiresAt),
		Models:          nonNil(k.Models),
		AllowedIPs:      nonNil(k.AllowedIPs),
		Group:           k.Group,
		FallbackGroups:  nonNil(k.FallbackGroups),
		RoutingStrategy: k.RoutingStrategy,
	}
}

// nonNil keeps an empty list a list in JSON.
func nonNil(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

func (s *Source) Keys(ctx context.Context, q source.KeyQuery) (source.Page[source.APIKey], error) {
	q.PageQuery = q.PageQuery.Normalize()
	query := url.Values{
		"page":      {strconv.Itoa(q.Page)},
		"page_size": {strconv.Itoa(q.PageSize)},
	}
	if q.MemberID != "" {
		query.Set("member_id", q.MemberID)
	}
	if q.Status != "" {
		query.Set("status", q.Status)
	}
	if q.Search != "" {
		query.Set("q", q.Search)
	}
	var (
		page    modelflare.Page[modelflare.Key]
		members map[string]modelflare.Member
	)
	err := parallel(
		func() error { return s.c.Get(ctx, "/keys", query, &page) },
		func() (err error) { members, err = s.memberNames(ctx); return },
	)
	if err != nil {
		return source.Page[source.APIKey]{}, err
	}
	items := make([]source.APIKey, 0, len(page.Items))
	for _, k := range page.Items {
		items = append(items, keyOf(k, members))
	}
	return source.Page[source.APIKey]{Items: items, Total: page.Total, Page: page.Page, PageSize: page.PageSize}, nil
}

func (s *Source) Models(ctx context.Context) ([]source.Model, error) {
	var list modelflare.List[modelflare.Model]
	if err := s.c.Get(ctx, "/models", nil, &list); err != nil {
		return nil, err
	}
	out := make([]source.Model, 0, len(list.Items))
	for _, m := range list.Items {
		out = append(out, source.Model{
			ID:                  m.ID,
			Vendor:              m.Vendor,
			Tier:                tierOf(m.ID),
			InputPerMTokUSD:     m.InputPerMTokUSD,
			OutputPerMTokUSD:    m.OutputPerMTokUSD,
			CacheReadPerMTokUSD: m.CacheReadPerMTokUSD,
			Groups:              m.Groups,
		})
	}
	return out, nil
}

func (s *Source) Logs(ctx context.Context, q source.LogQuery) (source.Page[source.RequestLog], error) {
	q.PageQuery = q.PageQuery.Normalize()
	query := url.Values{
		"page":      {strconv.Itoa(q.Page)},
		"page_size": {strconv.Itoa(q.PageSize)},
	}
	if q.MemberID != "" {
		query.Set("member_id", q.MemberID)
	}
	if q.Model != "" {
		query.Set("model", q.Model)
	}
	if q.Status != "" {
		query.Set("status", q.Status)
	}
	var (
		page    modelflare.Page[modelflare.Log]
		members map[string]modelflare.Member
	)
	err := parallel(
		func() error { return s.c.Get(ctx, "/logs", query, &page) },
		func() (err error) { members, err = s.memberNames(ctx); return },
	)
	if err != nil {
		return source.Page[source.RequestLog]{}, err
	}
	items := make([]source.RequestLog, 0, len(page.Items))
	for _, l := range page.Items {
		memberID := idString(l.MemberUserID)
		m := members[memberID]
		items = append(items, source.RequestLog{
			ID:              idString(l.ID),
			Time:            unixTime(l.Time),
			MemberID:        memberID,
			MemberName:      m.Name,
			DepartmentID:    idString(m.DepartmentID),
			KeyName:         l.KeyName,
			Model:           l.Model,
			InputTokens:     l.InputTokens,
			OutputTokens:    l.OutputTokens,
			CacheReadTokens: l.CacheReadTokens,
			Redactions:      l.Redactions,
			Client:          l.Client,
			CostUSD:         l.CostUSD,
			LatencyMs:       l.LatencyMs,
			Status:          l.Status,
		})
	}
	return source.Page[source.RequestLog]{Items: items, Total: page.Total, Page: page.Page, PageSize: page.PageSize}, nil
}

// auditTarget names what an audit entry changed, from its detail.
func auditTarget(a modelflare.AuditLog) string {
	for _, key := range []string{"email", "name", "instance_name", "key_hint"} {
		if v, ok := a.Detail[key].(string); ok && v != "" {
			return v
		}
	}
	if a.TargetType != "" && a.TargetID > 0 {
		return a.TargetType + " #" + strconv.Itoa(a.TargetID)
	}
	return ""
}

func (s *Source) AuditLogs(ctx context.Context, q source.PageQuery) (source.Page[source.AuditEntry], error) {
	q = q.Normalize()
	var page modelflare.Page[modelflare.AuditLog]
	query := url.Values{"page": {strconv.Itoa(q.Page)}, "page_size": {strconv.Itoa(q.PageSize)}}
	if err := s.c.Get(ctx, "/audit", query, &page); err != nil {
		return source.Page[source.AuditEntry]{}, err
	}
	items := make([]source.AuditEntry, 0, len(page.Items))
	for _, a := range page.Items {
		items = append(items, source.AuditEntry{
			ID:     strconv.FormatInt(a.ID, 10),
			Time:   unixTime(a.Time),
			Actor:  a.Actor,
			Action: a.Action,
			Target: auditTarget(a),
		})
	}
	return source.Page[source.AuditEntry]{Items: items, Total: page.Total, Page: page.Page, PageSize: page.PageSize}, nil
}

func (s *Source) Wallet(ctx context.Context) (source.Wallet, error) {
	var w modelflare.Wallet
	if err := s.c.Get(ctx, "/wallet", nil, &w); err != nil {
		return source.Wallet{}, err
	}
	out := source.Wallet{BalanceUSD: w.BalanceUSD, AlertBelowUSD: w.AlertBelowUSD, Topups: []source.Topup{}}
	for _, t := range w.Topups {
		out.Topups = append(out.Topups, source.Topup{
			ID:        idString(t.ID),
			Time:      unixTime(t.Time),
			AmountUSD: t.AmountUSD,
			Method:    t.Method,
			Status:    t.Status,
			Invoice:   t.Invoice,
			TradeNo:   t.TradeNo,
		})
	}
	return out, nil
}

// Masking runs in the Modelflare gateway; the console reads and edits its
// policy and reads what it found.
func (s *Source) RedactionPolicy(ctx context.Context) (source.RedactionPolicy, error) {
	var p modelflare.RedactionPolicy
	if err := s.c.Get(ctx, "/redaction/policy", nil, &p); err != nil {
		return source.RedactionPolicy{}, err
	}
	return redactionPolicy(p), nil
}

func redactionPolicy(p modelflare.RedactionPolicy) source.RedactionPolicy {
	out := source.RedactionPolicy{Rules: []source.RedactionRule{}, NeverMask: []source.NeverMaskEntry{}}
	for _, r := range p.Rules {
		out.Rules = append(out.Rules, source.RedactionRule{
			Kind: r.Kind, Action: r.Action, Builtin: r.Builtin, Label: r.Label, Pattern: r.Pattern,
		})
	}
	for _, n := range p.NeverMask {
		out.NeverMask = append(out.NeverMask, source.NeverMaskEntry{ID: n.ID, Preview: n.Preview})
	}
	return out
}

func (s *Source) RedactionEvents(ctx context.Context, q source.PageQuery) (source.Page[source.RedactionEvent], error) {
	q = q.Normalize()
	var (
		page    modelflare.Page[modelflare.RedactionEvent]
		members map[string]modelflare.Member
	)
	query := url.Values{"page": {strconv.Itoa(q.Page)}, "page_size": {strconv.Itoa(q.PageSize)}}
	err := parallel(
		func() error { return s.c.Get(ctx, "/redaction/events", query, &page) },
		func() (err error) { members, err = s.memberNames(ctx); return },
	)
	if err != nil {
		return source.Page[source.RedactionEvent]{}, err
	}
	items := make([]source.RedactionEvent, 0, len(page.Items))
	for _, e := range page.Items {
		items = append(items, source.RedactionEvent{
			ID:         strconv.FormatInt(e.ID, 10),
			Time:       unixTime(e.Time),
			MemberName: members[idString(e.MemberID)].Name,
			Kind:       e.Kind,
			Label:      e.Label,
			Action:     e.Action,
			Preview:    e.Preview,
			Client:     e.Client,
			Count:      e.Count,
		})
	}
	return source.Page[source.RedactionEvent]{Items: items, Total: page.Total, Page: page.Page, PageSize: page.PageSize}, nil
}

// Integrations: no connector is configured on a fresh connection.
func (s *Source) Integrations(context.Context) ([]source.Integration, error) {
	return []source.Integration{}, nil
}

// MemberBySubject finds the member who signed in with Modelflare.
func (s *Source) MemberBySubject(ctx context.Context, subject string) (source.Member, error) {
	var m modelflare.Member
	if err := s.c.Get(ctx, "/members/by-subject/"+url.PathEscape(subject), nil, &m); err != nil {
		return source.Member{}, err
	}
	return memberOf(m), nil
}

// UsageCategories reads spend per member and category and adds it up per
// department.
func (s *Source) UsageCategories(ctx context.Context, days int) (source.CategoryUsage, error) {
	to := s.now()
	from := to.AddDate(0, 0, -days)
	q := url.Values{"from": {strconv.FormatInt(from.Unix(), 10)}, "to": {strconv.FormatInt(to.Unix(), 10)}}
	var (
		u       modelflare.CategoryUsage
		members []modelflare.Member
	)
	err := parallel(
		func() error { return s.c.Get(ctx, "/usage/categories", q, &u) },
		func() (err error) { members, err = s.allMembers(ctx); return },
	)
	if err != nil {
		return source.CategoryUsage{}, mapErr(err)
	}
	department := map[int]string{}
	for _, m := range members {
		if m.DepartmentID > 0 {
			department[m.ID] = idString(m.DepartmentID)
		}
	}
	type key struct{ dept, category string }
	sums := map[key]*source.CategoryRow{}
	var order []key
	for _, r := range u.Rows {
		k := key{department[r.MemberUserID], r.Category}
		row := sums[k]
		if row == nil {
			row = &source.CategoryRow{DepartmentID: k.dept, Category: k.category}
			sums[k] = row
			order = append(order, k)
		}
		row.Requests += r.Requests
		row.SpendUSD += r.CostUSD
	}
	out := source.CategoryUsage{
		Days: days, Categories: u.Categories, Rows: make([]source.CategoryRow, 0, len(order)),
		Unlabeled: source.UsageTotals{Requests: u.Unlabeled.Requests, SpendUSD: u.Unlabeled.CostUSD},
	}
	for _, k := range order {
		out.Rows = append(out.Rows, *sums[k])
	}
	return out, nil
}

// tierOf ranks a model by its family name. Models outside the families
// below have no tier and get no tier-based advice.
func tierOf(id string) string {
	id = strings.ToLower(id)
	switch {
	case strings.Contains(id, "opus"):
		return "flagship"
	case strings.Contains(id, "sonnet"):
		return "balanced"
	case strings.Contains(id, "haiku"):
		return "fast"
	case strings.HasPrefix(id, "gemini") && strings.Contains(id, "flash-lite"):
		return "fast"
	case strings.HasPrefix(id, "gemini") && strings.Contains(id, "flash"):
		return "balanced"
	case strings.HasPrefix(id, "gemini") && strings.Contains(id, "-pro"):
		return "flagship"
	case strings.HasPrefix(id, "gpt-") && strings.Contains(id, "nano"):
		return "fast"
	case strings.HasPrefix(id, "gpt-") && strings.Contains(id, "mini"):
		return "balanced"
	case strings.HasPrefix(id, "gpt-5") && !strings.Contains(id, "codex") && !strings.Contains(id, "image") && !strings.Contains(id, "audio"):
		return "flagship"
	}
	return ""
}

func (s *Source) Features(ctx context.Context) (source.Features, error) {
	var f modelflare.Features
	if err := s.c.Get(ctx, "/settings", nil, &f); err != nil {
		return source.Features{}, mapErr(err)
	}
	return features(f), nil
}

func features(f modelflare.Features) source.Features {
	out := source.Features{
		Redaction: f.Redaction, UsageLabels: f.UsageLabels, MemberKeys: f.MemberKeys, ReportTimezone: f.ReportTimezone,
	}
	if u := f.UsageClassifier; u != nil {
		out.UsageClassifier = &source.UsageClassifier{KeyID: strconv.Itoa(u.KeyID), Model: u.Model, Status: u.Status}
	}
	return out
}

func (s *Source) UsageImports(ctx context.Context) (source.UsageImports, error) {
	var u modelflare.UsageImports
	if err := s.c.Get(ctx, "/usage/imports", nil, &u); err != nil {
		return source.UsageImports{}, err
	}
	out := source.UsageImports{
		Imports: make([]source.UsageImport, 0, len(u.Imports)),
		Users:   make([]source.ImportedUser, 0, len(u.Users)),
	}
	for _, i := range u.Imports {
		out.Imports = append(out.Imports, source.UsageImport{
			ID:        strconv.Itoa(i.ID),
			Source:    i.Source,
			FileNames: append([]string{}, i.FileNames...),
			From:      i.FirstDay,
			To:        i.LastDay,
			Requests:  i.Requests,
			SpendUSD:  round2(i.SpendUSD),
			CreatedAt: unixTime(i.CreatedAt),
			CreatedBy: i.CreatedBy,
		})
	}
	for _, u := range u.Users {
		out.Users = append(out.Users, importedUserOf(u))
	}
	return out, nil
}

func importedUserOf(u modelflare.ImportedUser) source.ImportedUser {
	return source.ImportedUser{Name: u.Name, Email: u.Email, MemberID: idString(u.MemberID), Requests: u.Requests}
}

func (s *Source) CacheRebuilds(ctx context.Context, days int) ([]source.CacheRebuild, error) {
	to := s.now()
	from := to.AddDate(0, 0, -clampDays(days))
	q := url.Values{"from": {strconv.FormatInt(from.Unix(), 10)}, "to": {strconv.FormatInt(to.Unix(), 10)}}
	var (
		r       modelflare.CacheRebuilds
		members []modelflare.Member
	)
	err := parallel(
		func() error { return s.c.Get(ctx, "/usage/cache-rebuilds", q, &r) },
		func() (err error) { members, err = s.allMembers(ctx); return },
	)
	if err != nil {
		return nil, mapErr(err)
	}
	names := map[int]string{}
	for _, m := range members {
		names[m.ID] = m.Name
	}
	out := make([]source.CacheRebuild, 0, len(r.Items))
	for _, item := range r.Items {
		out = append(out, source.CacheRebuild{
			MemberID:         idString(item.MemberID),
			MemberName:       names[item.MemberID],
			Model:            item.Model,
			Rebuilds:         item.Rebuilds,
			CacheWriteTokens: item.CacheWriteTokens,
			SpendUSD:         round2(item.SpendUSD),
		})
	}
	return out, nil
}
