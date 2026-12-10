package channel

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/modelflare-ai/teamflare/internal/source"
)

// periodDays is the window of a member's spend and requests, as on
// Modelflare.
const periodDays = 30

// ClientKey is the client every request on a self-built channel is filed
// under in usage by client: the console cannot tell the tools apart there.
const ClientKey = "channel"

// Merged is a workspace's Modelflare source with its self-built channels
// added: their keys after Modelflare's, their usage in the reports, their
// requests in the request log under the channel's own tab. Without a
// channel every call goes straight to Modelflare.
type Merged struct {
	source.Source
	source.Writer
	m *Manager
}

// Wrap adds the manager's channels to a workspace's source and writer.
func (m *Manager) Wrap(src source.Source, w source.Writer) *Merged {
	return &Merged{Source: src, Writer: w, m: m}
}

type memberLister interface {
	AllMembers(ctx context.Context) ([]source.Member, error)
}

// members maps every member by ID.
func (x *Merged) members(ctx context.Context) (map[string]source.Member, error) {
	var list []source.Member
	if l, ok := x.Source.(memberLister); ok {
		var err error
		if list, err = l.AllMembers(ctx); err != nil {
			return nil, err
		}
	} else {
		for page := 1; page <= 100; page++ {
			p, err := x.Source.Members(ctx, source.MemberQuery{PageQuery: source.PageQuery{Page: page, PageSize: 100}})
			if err != nil {
				return nil, err
			}
			list = append(list, p.Items...)
			if len(p.Items) < 100 {
				break
			}
		}
	}
	out := make(map[string]source.Member, len(list))
	for _, mem := range list {
		out[mem.ID] = mem
	}
	return out, nil
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func nonNil(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

// sourceErr turns a channel's errors into the ones the console knows.
func sourceErr(err error) error {
	if errors.Is(err, ErrNotFound) {
		return source.ErrNotFound
	}
	return err
}

func apiKeyOf(k Key, c Channel, names map[string]source.Member) source.APIKey {
	return source.APIKey{
		ID: k.ID, Name: k.Name, MemberID: k.MemberID, MemberName: names[k.MemberID].Name, Masked: k.Masked,
		Status: k.Status, CreatedAt: k.CreatedAt, LastUsedAt: k.LastUsedAt, SpendUSD: round2(k.SpendUSD),
		LimitUSD: k.LimitUSD, ExpiresAt: k.ExpiresAt, Models: nonNil(k.Models), AllowedIPs: nonNil(k.AllowedIPs),
		Group: k.Group, FallbackGroups: []string{}, RoutingStrategy: "",
		Channel: c.ID, ChannelName: c.Name, ChannelKind: c.Kind, BaseURL: c.BaseURL, GroupLabel: k.GroupLabel,
	}
}

// localKeys lists the keys made on channels that q selects, newest first.
func (x *Merged) localKeys(ctx context.Context, q source.KeyQuery) ([]source.APIKey, error) {
	d, err := x.m.load()
	if err != nil {
		return nil, err
	}
	channels := map[string]Channel{}
	for _, c := range d.Channels {
		channels[c.ID] = c
	}
	search := strings.ToLower(strings.TrimSpace(q.Search))
	var picked []Key
	for _, k := range d.Keys {
		c, ok := channels[k.Channel]
		switch {
		case !ok || k.GoneAt != nil,
			q.Channel != "" && k.Channel != q.Channel,
			q.MemberID != "" && k.MemberID != q.MemberID,
			q.Status != "" && k.Status != q.Status,
			search != "" && !strings.Contains(strings.ToLower(k.Name), search) && !strings.Contains(strings.ToLower(k.Masked), search) &&
				!strings.Contains(strings.ToLower(c.Name), search):
			continue
		}
		picked = append(picked, k)
	}
	if len(picked) == 0 {
		return nil, nil
	}
	names, err := x.members(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(picked, func(a, b Key) int { return b.CreatedAt.Compare(a.CreatedAt) })
	out := make([]source.APIKey, 0, len(picked))
	for _, k := range picked {
		out = append(out, apiKeyOf(k, channels[k.Channel], names))
	}
	return out, nil
}

// Keys lists Modelflare's keys, then those on channels, page by page.
func (x *Merged) Keys(ctx context.Context, q source.KeyQuery) (source.Page[source.APIKey], error) {
	if q.Channel == "modelflare" || !x.m.Any() {
		q.Channel = ""
		return x.Source.Keys(ctx, q)
	}
	q.PageQuery = q.PageQuery.Normalize()
	local, err := x.localKeys(ctx, q)
	if err != nil {
		return source.Page[source.APIKey]{}, err
	}
	if q.Channel != "" {
		return source.Paginate(local, q.PageQuery), nil
	}
	page, err := x.Source.Keys(ctx, q)
	if err != nil {
		return page, err
	}
	start := (q.Page - 1) * q.PageSize
	if need := q.PageSize - len(page.Items); need > 0 && start+len(page.Items) >= page.Total {
		from := min(max(start-page.Total, 0), len(local))
		page.Items = append(page.Items, local[from:min(from+need, len(local))]...)
	}
	page.Total += len(local)
	page.Page, page.PageSize = q.Page, q.PageSize
	return page, nil
}

// activity is a member's use of channels over the last periodDays.
type activity struct {
	spend    float64
	requests int64
	last     int64
}

func (x *Merged) memberActivity() map[string]activity {
	u, _ := x.m.loadUsage()
	since := time.Now().In(loadZone(u.Zone)).AddDate(0, 0, -(periodDays - 1)).Format(time.DateOnly)
	out := map[string]activity{}
	for _, r := range x.m.Rows(nil) {
		if r.Day < since {
			continue
		}
		a := out[r.Member]
		a.spend += r.CostUSD
		a.requests += r.Requests
		a.last = max(a.last, r.LastAt)
		out[r.Member] = a
	}
	return out
}

func (x *Merged) withActivity(members []source.Member) {
	if !x.m.Any() {
		return
	}
	acts := x.memberActivity()
	keys, _ := x.m.Keys()
	counts := map[string]int{}
	for _, k := range keys {
		counts[k.MemberID]++
	}
	for i := range members {
		mem := &members[i]
		mem.KeyCount += counts[mem.ID]
		a, ok := acts[mem.ID]
		if !ok {
			continue
		}
		mem.SpendUSD = round2(mem.SpendUSD + a.spend)
		mem.Requests += a.requests
		if a.last > 0 && (mem.LastActiveAt == nil || mem.LastActiveAt.Unix() < a.last) {
			t := time.Unix(a.last, 0).UTC()
			mem.LastActiveAt = &t
		}
	}
}

// Members adds each member's keys and use on channels.
func (x *Merged) Members(ctx context.Context, q source.MemberQuery) (source.Page[source.Member], error) {
	p, err := x.Source.Members(ctx, q)
	if err == nil {
		x.withActivity(p.Items)
	}
	return p, err
}

// Member adds a member's keys and use on channels.
func (x *Merged) Member(ctx context.Context, id string) (source.Member, error) {
	mem, err := x.Source.Member(ctx, id)
	if err != nil {
		return mem, err
	}
	list := []source.Member{mem}
	x.withActivity(list)
	return list[0], nil
}

// Usage adds channels' usage to Modelflare's, or shows one source alone.
// Reports filtered by request size are Modelflare's: channels keep daily
// sums only.
func (x *Merged) Usage(ctx context.Context, q source.UsageQuery) (source.UsageReport, error) {
	only := q.Channel
	q.Channel = ""
	if only == "modelflare" || !x.m.Any() || q.MaxInput > 0 || q.MaxOutput > 0 {
		return x.Source.Usage(ctx, q)
	}
	r, err := x.Source.Usage(ctx, q)
	if err != nil {
		return r, err
	}
	if only != "" {
		r = emptied(r)
	}
	var rows []Row
	for _, row := range x.m.Rows(func(ch string) bool { return only == "" || ch == only }) {
		if row.Day >= r.From && row.Day <= r.To {
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 {
		return r, nil
	}
	return x.merge(ctx, r, rows)
}

// emptied keeps a report's period and its days or weeks, with nothing in
// them.
func emptied(r source.UsageReport) source.UsageReport {
	r.Totals = source.UsageTotals{}
	r.Imported = nil
	if r.GroupBy != "day" && r.GroupBy != "week" {
		r.Rows = []source.UsageRow{}
		return r
	}
	rows := make([]source.UsageRow, len(r.Rows))
	for i, row := range r.Rows {
		rows[i] = source.UsageRow{Key: row.Key, Label: row.Label}
	}
	r.Rows = rows
	return r
}

func totalsOf(t Totals) source.UsageTotals {
	return source.UsageTotals{
		SpendUSD: t.CostUSD, Requests: t.Requests, InputTokens: t.Input, OutputTokens: t.Output,
		CacheReadTokens: t.CacheRead, CacheWriteTokens: t.CacheWrite,
	}
}

// mondayOf is the Monday starting the week of a YYYY-MM-DD day.
func mondayOf(day string) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7)).Format(time.DateOnly)
}

func noDepartment(ctx context.Context) string {
	if source.Lang(ctx) == "zh-CN" {
		return "未分配部门"
	}
	return "No department"
}

func clientLabel(ctx context.Context) string {
	if source.Lang(ctx) == "zh-CN" {
		return "自建渠道"
	}
	return "Self-built channels"
}

// merge adds channel rows to a report, grouped as it is.
func (x *Merged) merge(ctx context.Context, r source.UsageReport, rows []Row) (source.UsageReport, error) {
	var names map[string]source.Member
	if r.GroupBy == "member" || r.GroupBy == "department" {
		var err error
		if names, err = x.members(ctx); err != nil {
			return r, err
		}
	}
	labels := map[string]string{}
	if r.GroupBy == "department" {
		deps, err := x.Source.Departments(ctx)
		if err != nil {
			return r, err
		}
		for _, d := range deps {
			labels[d.ID] = d.Name
		}
	}
	index := map[string]int{}
	for i, row := range r.Rows {
		index[row.Key] = i
	}
	active := map[string]map[string]bool{}
	for _, row := range rows {
		var key, label string
		switch r.GroupBy {
		case "day":
			key = row.Day
		case "week":
			key = mondayOf(row.Day)
		case "member":
			key, label = row.Member, names[row.Member].Name
		case "department":
			key = names[row.Member].DepartmentID
			if key == "0" {
				key = ""
			}
			label = labels[key]
			if key == "" {
				label = noDepartment(ctx)
			}
		case "model":
			key, label = row.Model, row.Model
		case "client":
			key, label = ClientKey, clientLabel(ctx)
		default:
			continue
		}
		i, ok := index[key]
		if !ok {
			if r.GroupBy == "day" || r.GroupBy == "week" {
				continue
			}
			r.Rows = append(r.Rows, source.UsageRow{Key: key, Label: label})
			i = len(r.Rows) - 1
			index[key] = i
		}
		t := totalsOf(row.Totals)
		r.Rows[i].UsageTotals.Add(t)
		r.Totals.Add(t)
		if row.Requests > 0 {
			if active[key] == nil {
				active[key] = map[string]bool{}
			}
			active[key][row.Member] = true
		}
	}
	for key, set := range active {
		i := index[key]
		r.Rows[i].ActiveMembers = max(r.Rows[i].ActiveMembers, len(set))
	}
	for i := range r.Rows {
		r.Rows[i].SpendUSD = round2(r.Rows[i].SpendUSD)
	}
	r.Totals.SpendUSD = round2(r.Totals.SpendUSD)
	if r.GroupBy != "day" && r.GroupBy != "week" {
		slices.SortStableFunc(r.Rows, func(a, b source.UsageRow) int { return cmp.Compare(b.SpendUSD, a.SpendUSD) })
	}
	return r, nil
}

// Overview adds channels' spend to the calendar, the period and the top
// lists. The balance stays Modelflare's: paying happens there.
func (x *Merged) Overview(ctx context.Context) (source.Overview, error) {
	o, err := x.Source.Overview(ctx)
	if err != nil || !x.m.Any() {
		return o, err
	}
	rows := x.m.Rows(nil)
	if len(rows) == 0 {
		return o, nil
	}
	byDay := map[string]source.UsageTotals{}
	for _, row := range rows {
		t := byDay[row.Day]
		t.Add(totalsOf(row.Totals))
		byDay[row.Day] = t
	}
	for i := range o.Daily {
		if t, ok := byDay[o.Daily[i].Key]; ok {
			o.Daily[i].UsageTotals.Add(t)
			o.Daily[i].SpendUSD = round2(o.Daily[i].SpendUSD)
		}
	}
	o.SpendUSD, o.Requests = 0, 0
	for _, d := range o.Daily[max(len(o.Daily)-o.PeriodDays, 0):] {
		o.SpendUSD += d.SpendUSD
		o.Requests += d.Requests
	}
	o.SpendUSD = round2(o.SpendUSD)
	period := o.PeriodDays
	if models, err := x.Usage(ctx, source.UsageQuery{Days: period, GroupBy: "model"}); err == nil {
		o.TopModels = models.Rows[:min(len(models.Rows), 5)]
	}
	if deps, err := x.Usage(ctx, source.UsageQuery{Days: period, GroupBy: "department"}); err == nil {
		o.TopDepartments = deps.Rows[:min(len(deps.Rows), 6)]
	}
	if recent, err := x.Usage(ctx, source.UsageQuery{Days: 7, GroupBy: "member"}); err == nil {
		if names, err := x.members(ctx); err == nil {
			n := 0
			for _, row := range recent.Rows {
				if row.Requests > 0 && names[row.Key].Status == "active" {
					n++
				}
			}
			o.ActiveMembers = max(o.ActiveMembers, n)
		}
	}
	return o, nil
}

// Logs shows Modelflare's request log, or with a channel's ID the latest
// requests read back from that channel.
func (x *Merged) Logs(ctx context.Context, q source.LogQuery) (source.Page[source.RequestLog], error) {
	ch := q.Channel
	q.Channel = ""
	if ch == "" || ch == "modelflare" || !x.m.Any() {
		return x.Source.Logs(ctx, q)
	}
	if _, err := x.m.Channel(ch); err != nil {
		return source.Page[source.RequestLog]{}, sourceErr(err)
	}
	if q.Status != "" && q.Status != "ok" {
		return source.Paginate([]source.RequestLog{}, q.PageQuery), nil
	}
	names, err := x.members(ctx)
	if err != nil {
		return source.Page[source.RequestLog]{}, err
	}
	var out []source.RequestLog
	for _, r := range x.m.Recent(ch) {
		if q.MemberID != "" && r.MemberID != q.MemberID || q.Model != "" && r.Model != q.Model {
			continue
		}
		mem := names[r.MemberID]
		out = append(out, source.RequestLog{
			ID: ch + "-" + r.ID, Time: time.Unix(r.Time, 0).UTC(), MemberID: r.MemberID, MemberName: mem.Name,
			DepartmentID: mem.DepartmentID, KeyName: r.KeyName, Model: r.Model, Client: ClientKey,
			InputTokens: r.Input, OutputTokens: r.Output, CacheReadTokens: r.CacheRead,
			CostUSD: r.CostUSD, LatencyMs: r.LatencyMs, Status: "ok",
		})
	}
	if out == nil {
		out = []source.RequestLog{}
	}
	return source.Paginate(out, q.PageQuery), nil
}

func changeOf(name *string, enabled *bool, l source.KeyLimits, group *string) KeyChange {
	return KeyChange{Name: name, Enabled: enabled, LimitUSD: l.LimitUSD, ExpiresAt: l.ExpiresAt, Models: l.Models, AllowedIPs: l.AllowedIPs, Group: group}
}

// apiKey describes a key the console made, with its member's name.
func (x *Merged) apiKey(ctx context.Context, k Key) (source.APIKey, error) {
	c, err := x.m.Channel(k.Channel)
	if err != nil {
		return source.APIKey{}, sourceErr(err)
	}
	names, err := x.members(ctx)
	if err != nil {
		return source.APIKey{}, err
	}
	return apiKeyOf(k, c, names), nil
}

// CreateKey makes the key on Modelflare unless a self-built channel is
// chosen. A channel key of no member is the owner's, as on Modelflare.
func (x *Merged) CreateKey(ctx context.Context, in source.KeyCreate) (source.CreatedKey, error) {
	if in.Channel == "" || in.Channel == "modelflare" {
		in.Channel = ""
		return x.Writer.CreateKey(ctx, in)
	}
	memberID := in.MemberID
	if memberID == "" {
		names, err := x.members(ctx)
		if err != nil {
			return source.CreatedKey{}, err
		}
		for _, mem := range names {
			if mem.Role == "owner" {
				memberID = mem.ID
			}
		}
	}
	name := strings.TrimSpace(in.Name)
	k, secret, err := x.m.CreateKey(ctx, in.Channel, memberID, changeOf(&name, nil, in.KeyLimits, in.Group))
	if err != nil {
		return source.CreatedKey{}, sourceErr(err)
	}
	out, err := x.apiKey(ctx, k)
	return source.CreatedKey{Key: out, Secret: secret}, err
}

// UpdateKey changes a key where it lives. Routes are Modelflare's; on a
// channel only the pricing group (Group) applies.
func (x *Merged) UpdateKey(ctx context.Context, id string, in source.KeyUpdate) (source.APIKey, error) {
	if !IsKeyID(id) {
		return x.Writer.UpdateKey(ctx, id, in)
	}
	k, err := x.m.ChangeKey(ctx, id, changeOf(in.Name, in.Enabled, in.KeyLimits, in.Group))
	if err != nil {
		return source.APIKey{}, sourceErr(err)
	}
	return x.apiKey(ctx, k)
}

func (x *Merged) RevokeKey(ctx context.Context, id string) error {
	if !IsKeyID(id) {
		return x.Writer.RevokeKey(ctx, id)
	}
	return sourceErr(x.m.RevokeKey(ctx, id))
}

func (x *Merged) RevealKey(ctx context.Context, id string) (string, error) {
	if !IsKeyID(id) {
		return x.Writer.RevealKey(ctx, id)
	}
	s, err := x.m.RevealKey(ctx, id)
	return s, sourceErr(err)
}

func (x *Merged) RotateKey(ctx context.Context, id string) (source.CreatedKey, error) {
	if !IsKeyID(id) {
		return x.Writer.RotateKey(ctx, id)
	}
	k, secret, err := x.m.RotateKey(ctx, id)
	if err != nil && k.ID == "" {
		return source.CreatedKey{}, sourceErr(err)
	}
	out, aerr := x.apiKey(ctx, k)
	if aerr != nil {
		return source.CreatedKey{}, aerr
	}
	return source.CreatedKey{Key: out, Secret: secret}, sourceErr(err)
}

func split(ids []string) (modelflare, channels []string) {
	for _, id := range ids {
		if IsKeyID(id) {
			channels = append(channels, id)
		} else {
			modelflare = append(modelflare, id)
		}
	}
	return
}

// RevealKeys reveals Modelflare's keys there and channel keys one by one;
// a channel key whose secret cannot be shown again is left out.
func (x *Merged) RevealKeys(ctx context.Context, ids []string) (map[string]string, error) {
	mf, local := split(ids)
	out := map[string]string{}
	if len(mf) > 0 {
		got, err := x.Writer.RevealKeys(ctx, mf)
		if err != nil {
			return nil, err
		}
		for k, v := range got {
			out[k] = v
		}
	}
	for _, id := range local {
		if s, err := x.m.RevealKey(ctx, id); err == nil && s != "" {
			out[id] = s
		}
	}
	return out, nil
}

func (x *Merged) RevokeKeys(ctx context.Context, ids []string) (source.KeyBatchResult, error) {
	mf, local := split(ids)
	out := source.KeyBatchResult{Revoked: []string{}, Failed: map[string]string{}}
	if len(mf) > 0 {
		r, err := x.Writer.RevokeKeys(ctx, mf)
		if err != nil {
			return out, err
		}
		out.Revoked = append(out.Revoked, r.Revoked...)
		for k, v := range r.Failed {
			out.Failed[k] = v
		}
	}
	for _, id := range local {
		if err := x.m.RevokeKey(ctx, id); err != nil {
			out.Failed[id] = "key_not_found"
			if !errors.Is(err, ErrNotFound) {
				out.Failed[id] = "channel_error"
			}
			continue
		}
		out.Revoked = append(out.Revoked, id)
	}
	return out, nil
}

// OffboardMember also deletes the member's keys on channels.
func (x *Merged) OffboardMember(ctx context.Context, id string) (source.Offboarded, error) {
	out, err := x.Writer.OffboardMember(ctx, id)
	if err != nil {
		return out, err
	}
	n, err := x.m.RevokeMemberKeys(ctx, id)
	out.KeysRevoked += n
	if out.Member.ID != "" {
		list := []source.Member{out.Member}
		x.withActivity(list)
		out.Member = list[0]
	}
	return out, err
}

// SetMemberEnabled also turns a disabled member's channel keys off, and
// back on when the member is enabled again.
func (x *Merged) SetMemberEnabled(ctx context.Context, id string, enabled bool) (source.Member, error) {
	mem, err := x.Writer.SetMemberEnabled(ctx, id, enabled)
	if err != nil {
		return mem, err
	}
	if err := x.m.PauseMemberKeys(ctx, id, !enabled); err != nil {
		return mem, err
	}
	list := []source.Member{mem}
	x.withActivity(list)
	return list[0], nil
}

// AlignMembers turns off the channel keys of members who are no longer
// active, however that happened (the console, a directory sync, SCIM or
// Modelflare itself), and turns back on those it turned off once the
// member is active again.
func (x *Merged) AlignMembers(ctx context.Context) {
	keys, err := x.m.Keys()
	if err != nil || len(keys) == 0 {
		return
	}
	names, err := x.members(ctx)
	if err != nil {
		return
	}
	paused := map[string]bool{}
	for _, k := range keys {
		mem, ok := names[k.MemberID]
		active := ok && mem.Status == "active"
		switch {
		case !active && k.Status == "active":
			paused[k.MemberID] = true
		case active && k.PausedForMember:
			paused[k.MemberID] = false
		}
	}
	for id, pause := range paused {
		if err := x.m.PauseMemberKeys(ctx, id, pause); err != nil {
			slog.Warn("aligning a member's channel keys failed", "member", id, "err", err)
		}
	}
}
