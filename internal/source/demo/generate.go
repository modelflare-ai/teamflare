package demo

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/modelflare-ai/teamflare/internal/source"
)

// periodDays is how much history the demo company has.
const periodDays = 30

// usageEntry is one member's usage of one model on one day.
type usageEntry struct {
	day    int // index into dataset.days, 0 = oldest
	member int // index into dataset.members
	model  string
	totals source.UsageTotals
}

// memberState is generation-time bookkeeping for one member.
type memberState struct {
	dept       int
	weight     float64
	client     string
	lowCache   bool
	lastActive time.Time
	primaryKey string
	// The member used AI from startAgo days before today until stopAgo days
	// before today (0: still does). A negative startAgo means never.
	startAgo, stopAgo int
}

// adoptionLag is how far behind each department is in taking up AI: the
// share of its members who started late, stopped, or never started.
var adoptionLag = map[string]float64{
	"dep_eng": 0.08, "dep_product": 0.3, "dep_design": 0.5,
	"dep_data": 0.15, "dep_marketing": 0.55, "dep_success": 0.25,
}

// planAdoption decides when each member started and stopped using AI. It
// draws from its own stream so the rest of the company stays as it was.
func (d *dataset) planAdoption() {
	r := rand.New(rand.NewPCG(0xad097105, 0x20261208))
	for mi := range d.members {
		st := &d.states[mi]
		st.startAgo = 120 + r.IntN(150)
		lag := adoptionLag[deptBases[st.dept].id]
		x := r.Float64()
		if d.members[mi].Role != "member" || d.members[mi].Status != "active" {
			continue
		}
		switch {
		case x < lag*0.3:
			st.startAgo = -1
		case x < lag*0.55:
			st.startAgo, st.stopAgo = 90+r.IntN(120), 35+r.IntN(45)
		case x < lag*1.5:
			st.startAgo = 3 + r.IntN(80)
		}
	}
}

// usedOn reports whether the member was using AI ago days before today.
func (st *memberState) usedOn(ago int) bool {
	return st.startAgo >= 0 && ago <= st.startAgo && ago >= st.stopAgo
}

type dataset struct {
	lang         string
	ws           source.Workspace
	anchor       time.Time
	days         []string
	departments  []source.Department
	members      []source.Member
	states       []memberState
	keys         []source.APIKey
	usage        []usageEntry
	history      []source.UsageRow
	logs         []source.RequestLog
	audit        []source.AuditEntry
	groups       []source.Group
	invitations  []source.PendingInvitation
	creations    []source.Creation
	wallet       source.Wallet
	policy       source.RedactionPolicy
	events       []source.RedactionEvent
	integrations []source.Integration
}

// tokenProfile is the per-request token range for a kind of client.
type tokenProfile struct {
	inLo, inHi       float64
	cacheLo, cacheHi float64
	outLo, outHi     float64
}

var (
	agentProfile   = tokenProfile{4000, 14000, 30000, 110000, 400, 2600}
	chatProfile    = tokenProfile{800, 5000, 0, 3000, 200, 1500}
	scriptProfile  = tokenProfile{1000, 8000, 0, 1000, 100, 800}
	noCacheProfile = tokenProfile{20000, 60000, 0, 4000, 300, 1500}
)

func profileFor(client string, lowCache bool) tokenProfile {
	if lowCache {
		return noCacheProfile
	}
	switch client {
	case "claude-code", "codex", "cursor":
		return agentProfile
	case "api":
		return scriptProfile
	default:
		return chatProfile
	}
}

func between(r *rand.Rand, lo, hi float64) float64 { return lo + r.Float64()*(hi-lo) }

func modelByID(id string) source.Model {
	for _, m := range demoModels {
		if m.ID == id {
			return m
		}
	}
	return source.Model{ID: id}
}

func costOf(model string, t source.UsageTotals) float64 {
	m := modelByID(model)
	return (float64(t.InputTokens)*m.InputPerMTokUSD +
		float64(t.OutputTokens)*m.OutputPerMTokUSD +
		float64(t.CacheReadTokens)*m.CacheReadPerMTokUSD) / 1e6
}

// batch returns the totals of n requests drawn from p.
func batch(r *rand.Rand, p tokenProfile, n int64, model string) source.UsageTotals {
	f := float64(n)
	t := source.UsageTotals{
		Requests:        n,
		InputTokens:     int64(f * between(r, p.inLo, p.inHi)),
		CacheReadTokens: int64(f * between(r, p.cacheLo, p.cacheHi)),
		OutputTokens:    int64(f * between(r, p.outLo, p.outHi)),
	}
	t.SpendUSD = costOf(model, t)
	return t
}

func pickModel(r *rand.Rand, mix []modelShare) string {
	x := r.Float64()
	for _, s := range mix {
		if x < s.share {
			return s.model
		}
		x -= s.share
	}
	return mix[len(mix)-1].model
}

func randomKeyTail(r *rand.Rand) string {
	const alphabet = "abcdefghjkmnpqrstuvwxyz23456789"
	var b strings.Builder
	for range 4 {
		b.WriteByte(alphabet[r.IntN(len(alphabet))])
	}
	return b.String()
}

// generate builds the demo company as of now. The random stream has a fixed
// seed, so every language and every hour shows the same company; only the
// timestamps move with now.
func generate(lc *locale, now time.Time) *dataset {
	r := rand.New(rand.NewPCG(0x7ea3f1a2, 0x20261207))
	anchor := now.UTC().Truncate(time.Hour)
	today := time.Date(anchor.Year(), anchor.Month(), anchor.Day(), 0, 0, 0, 0, time.UTC)
	d := &dataset{
		anchor: anchor,
		ws:     source.Workspace{ID: "demo", Name: lc.company, KeyPrefix: "nw", Demo: true, APIBaseURL: "https://modelflare.dev"},
	}
	for i := periodDays - 1; i >= 0; i-- {
		d.days = append(d.days, today.AddDate(0, 0, -i).Format(time.DateOnly))
	}

	d.buildMembers(r, lc, today)
	d.planAdoption()
	d.buildUsage(r, today)
	d.buildKeys(r, lc)
	d.finishTotals()
	d.buildLogs(r)
	d.buildRedaction(r, lc)
	d.buildAudit(r, lc)
	d.buildWallet(lc)
	d.buildIntegrations(lc)
	d.buildHistory(r, today)
	d.buildExtras(lc)
	return d
}

// buildHistory makes up daily spend for the calendar before the detailed
// period: the company started using AI about nine months ago and grew into
// today's rhythm, slower at weekends. Days are scaled from the detailed
// period's own weekday and weekend averages so the two join without a step.
func (d *dataset) buildHistory(r *rand.Rand, today time.Time) {
	const adopted = 270 // days ago
	var sum [2]float64
	var n [2]int
	var requests int64
	var spend float64
	for _, row := range d.report("day", periodDays).Rows[:periodDays-1] {
		day, _ := time.Parse(time.DateOnly, row.Key)
		w := weekendIndex(day)
		sum[w] += row.SpendUSD
		n[w]++
		requests += row.Requests
		spend += row.SpendUSD
	}
	perRequest := spend / math.Max(1, float64(requests))
	for ago := source.CalendarDays - 1; ago >= periodDays; ago-- {
		day := today.AddDate(0, 0, -ago)
		key := day.Format(time.DateOnly)
		row := source.UsageRow{Key: key, Label: key}
		if ago < adopted && r.Float64() >= 0.04 {
			w := weekendIndex(day)
			growth := math.Pow(float64(adopted-ago)/float64(adopted-periodDays), 1.4)
			row.SpendUSD = round2(sum[w] / math.Max(1, float64(n[w])) * math.Max(0.03, growth) * between(r, 0.7, 1.3))
			if perRequest > 0 {
				row.Requests = int64(math.Round(row.SpendUSD / perRequest))
			}
		}
		d.history = append(d.history, row)
	}
}

func weekendIndex(day time.Time) int {
	if wd := day.Weekday(); wd == time.Saturday || wd == time.Sunday {
		return 1
	}
	return 0
}

func (d *dataset) buildMembers(r *rand.Rand, lc *locale, today time.Time) {
	idx := 0
	for di, base := range deptBases {
		dept := source.Department{
			ID:            base.id,
			Name:          lc.deptNames[base.id],
			Budget:        source.Budget{Mode: "monthly", LimitUSD: base.budgetUSD},
			AllowedModels: slices.Clone(base.allowed),
		}
		if dept.AllowedModels == nil {
			dept.AllowedModels = []string{}
		}
		for j := 0; j < base.size; j++ {
			p := lc.people[idx]
			m := source.Member{
				ID:           fmt.Sprintf("mem_%02d", idx+1),
				Name:         p.name,
				Email:        p.email + "@" + emailDomain,
				DepartmentID: base.id,
				Role:         "member",
				Status:       "active",
				Source:       lc.directory,
				Budget:       source.Budget{Mode: "monthly", LimitUSD: base.memberBudget},
				JoinedAt:     today.AddDate(0, 0, -(45 + r.IntN(420))),
			}
			switch {
			case idx == 0:
				m.Role, m.Source = "owner", "invite"
			case j == 0 && (base.id == "dep_product" || base.id == "dep_data"):
				m.Role = "admin"
			}
			if idx >= 40 {
				m.Source = "invite"
			}
			if idx == 17 || idx == 47 {
				m.Status = "disabled"
			}
			if m.Role != "member" {
				m.Budget = source.Budget{Mode: "unlimited"}
			}
			if j == 0 {
				dept.ManagerID, dept.Manager = m.ID, p.name
			}
			st := memberState{
				dept:     di,
				weight:   0.55 + r.Float64()*1.1,
				client:   base.clients[r.IntN(len(base.clients))],
				lowCache: idx == 5 || idx == 9 || idx == 13 || idx == 33,
			}
			if st.lowCache {
				st.client = "api"
			}
			d.members = append(d.members, m)
			d.states = append(d.states, st)
			dept.MemberCount++
			idx++
		}
		d.departments = append(d.departments, dept)
	}
}

func (d *dataset) buildUsage(r *rand.Rand, today time.Time) {
	todayShare := math.Max(0.1, float64(d.anchor.Hour())/24)
	for dayIdx := range d.days {
		date := today.AddDate(0, 0, -(periodDays - 1 - dayIdx))
		factor := 1.0
		if wd := date.Weekday(); wd == time.Saturday || wd == time.Sunday {
			factor = 0.22
		}
		if dayIdx == periodDays-1 {
			factor *= todayShare
		}
		for mi := range d.members {
			st := &d.states[mi]
			base := deptBases[st.dept]
			if d.members[mi].Status == "disabled" && dayIdx >= periodDays-10 {
				continue
			}
			if !st.usedOn(periodDays - 1 - dayIdx) {
				continue
			}
			if r.Float64() < 0.08 {
				continue
			}
			n := base.reqPerDay * st.weight * factor * between(r, 0.7, 1.3)
			if n < 1 {
				continue
			}
			profile := profileFor(st.client, st.lowCache)
			for _, share := range base.mix {
				k := int64(math.Round(n * share.share * between(r, 0.8, 1.2)))
				if k == 0 {
					continue
				}
				d.usage = append(d.usage, usageEntry{
					day: dayIdx, member: mi, model: share.model,
					totals: batch(r, profile, k, share.model),
				})
			}
			hour := 9 + r.IntN(10)
			active := date.Add(time.Duration(hour)*time.Hour + time.Duration(r.IntN(60))*time.Minute)
			if active.After(d.anchor) {
				active = d.anchor.Add(-time.Duration(1+r.IntN(50)) * time.Minute)
			}
			if active.After(st.lastActive) {
				st.lastActive = active
			}
		}
	}
	// Members who stopped last used AI on the day they stopped.
	for mi := range d.states {
		st := &d.states[mi]
		if st.startAgo >= 0 && st.stopAgo > 0 && st.lastActive.IsZero() {
			st.lastActive = today.AddDate(0, 0, -st.stopAgo).Add(time.Duration(10+mi%8) * time.Hour)
		}
	}
}

func (d *dataset) buildKeys(r *rand.Rand, lc *locale) {
	idle := 0
	for mi := range d.members {
		m := &d.members[mi]
		st := &d.states[mi]
		created := m.JoinedAt.AddDate(0, 0, 1+r.IntN(5))
		primary := source.APIKey{
			ID:         fmt.Sprintf("key_%03d", len(d.keys)+1),
			Name:       lc.keyNames[st.client],
			MemberID:   m.ID,
			MemberName: m.Name,
			Masked:     d.ws.KeyPrefix + "-…" + randomKeyTail(r),
			Status:     "active",
			CreatedAt:  created,
		}
		if !st.lastActive.IsZero() {
			last := st.lastActive
			primary.LastUsedAt = &last
		}
		st.primaryKey = primary.Name
		keys := []source.APIKey{primary}
		if r.Float64() < 0.4 {
			second := source.APIKey{
				ID:         fmt.Sprintf("key_%03d", len(d.keys)+2),
				Name:       lc.keyNames["chat"],
				MemberID:   m.ID,
				MemberName: m.Name,
				Masked:     d.ws.KeyPrefix + "-…" + randomKeyTail(r),
				Status:     "active",
				CreatedAt:  created.AddDate(0, 0, 3+r.IntN(30)),
			}
			if idle < 5 && m.Status == "active" {
				last := d.anchor.AddDate(0, 0, -(36 + r.IntN(50)))
				second.LastUsedAt = &last
				idle++
			} else if !st.lastActive.IsZero() {
				last := st.lastActive.Add(-time.Duration(r.IntN(72)) * time.Hour)
				second.LastUsedAt = &last
			}
			keys = append(keys, second)
		}
		for i := range keys {
			if m.Status == "disabled" {
				keys[i].Status = "revoked"
			} else {
				m.KeyCount++
			}
		}
		d.keys = append(d.keys, keys...)
	}
}

// finishTotals fills the spend fields derived from usage.
func (d *dataset) finishTotals() {
	memberTotals := make([]source.UsageTotals, len(d.members))
	for _, e := range d.usage {
		memberTotals[e.member].Add(e.totals)
	}
	deptSpend := map[string]float64{}
	for mi := range d.members {
		m := &d.members[mi]
		m.SpendUSD = round2(memberTotals[mi].SpendUSD)
		m.Requests = memberTotals[mi].Requests
		m.Budget.UsedUSD = m.SpendUSD
		if last := d.states[mi].lastActive; !last.IsZero() {
			m.LastActiveAt = &last
		}
		deptSpend[m.DepartmentID] += memberTotals[mi].SpendUSD
	}
	for i := range d.departments {
		d.departments[i].Budget.UsedUSD = round2(deptSpend[d.departments[i].ID])
	}
	cutoff := d.anchor.AddDate(0, 0, -periodDays)
	recent := map[string]int{}
	for _, k := range d.keys {
		if k.LastUsedAt != nil && !k.LastUsedAt.Before(cutoff) {
			recent[k.MemberID]++
		}
	}
	for i := range d.keys {
		k := &d.keys[i]
		mi := memberIndex(d.members, k.MemberID)
		if mi < 0 || k.LastUsedAt == nil || k.LastUsedAt.Before(cutoff) {
			continue
		}
		share := 1.0
		if recent[k.MemberID] > 1 {
			share = 0.15
			if k.Name == d.states[mi].primaryKey {
				share = 0.85
			}
		}
		k.SpendUSD = round2(d.members[mi].SpendUSD * share)
	}
	d.limitKeys()
}

// limitKeys gives some keys the limits a company sets: a spending limit on
// side keys, a date on a few, and a model or address list on others. It
// draws nothing from the random source, so the rest of the data stays as
// it was.
func (d *dataset) limitKeys() {
	for i := range d.keys {
		k := &d.keys[i]
		k.Models = []string{}
		k.AllowedIPs = []string{}
		if k.Status == "revoked" {
			continue
		}
		mi := memberIndex(d.members, k.MemberID)
		side := mi >= 0 && k.Name != d.states[mi].primaryKey
		if side || i%7 == 3 {
			limit := math.Ceil((k.SpendUSD*1.6+20)/10) * 10
			k.LimitUSD = &limit
		}
		if i%5 == 2 {
			at := d.anchor.AddDate(0, 0, 20+i%60).Truncate(24 * time.Hour)
			k.ExpiresAt = &at
		}
		if i%6 == 1 {
			k.Models = []string{"claude-sonnet-5-5", "gpt-6.1-terra"}
		}
		if i%11 == 4 {
			k.AllowedIPs = []string{"203.0.113.0/24"}
		}
	}
	d.routeKeys()
}

func (d *dataset) buildLogs(r *rand.Rand) {
	var pool []int
	var weights []float64
	total := 0.0
	for mi, m := range d.members {
		if m.Status != "active" {
			continue
		}
		w := deptBases[d.states[mi].dept].reqPerDay * d.states[mi].weight
		pool = append(pool, mi)
		weights = append(weights, w)
		total += w
	}
	for i := 0; i < 400; i++ {
		x := r.Float64() * total
		mi := pool[len(pool)-1]
		for j, w := range weights {
			if x < w {
				mi = pool[j]
				break
			}
			x -= w
		}
		m := d.members[mi]
		st := d.states[mi]
		model := pickModel(r, deptBases[st.dept].mix)
		t := batch(r, profileFor(st.client, st.lowCache), 1, model)
		log := source.RequestLog{
			ID:              fmt.Sprintf("req_%05d", 40000-i),
			Time:            d.anchor.Add(-time.Duration(r.Int64N(int64(48 * time.Hour)))).Truncate(time.Second),
			MemberID:        m.ID,
			MemberName:      m.Name,
			DepartmentID:    m.DepartmentID,
			KeyName:         st.primaryKey,
			Model:           model,
			Client:          st.client,
			InputTokens:     t.InputTokens,
			OutputTokens:    t.OutputTokens,
			CacheReadTokens: t.CacheReadTokens,
			CostUSD:         round4(t.SpendUSD),
			LatencyMs:       int(float64(t.OutputTokens)*between(r, 8, 20)) + 300 + r.IntN(1200),
			Status:          "ok",
		}
		switch x := r.Float64(); {
		case x < 0.012:
			log.Status, log.Redactions = "blocked", 1
			log.OutputTokens, log.CostUSD, log.LatencyMs = 0, 0, 40+r.IntN(60)
		case x < 0.035:
			log.Status = "error"
			log.OutputTokens, log.CostUSD = 0, 0
		case x < 0.075:
			log.Redactions = 1 + r.IntN(2)
		}
		d.logs = append(d.logs, log)
	}
	slices.SortFunc(d.logs, func(a, b source.RequestLog) int { return b.Time.Compare(a.Time) })
}

func (d *dataset) buildRedaction(r *rand.Rand, lc *locale) {
	d.policy = source.RedactionPolicy{
		Rules:     append(slices.Clone(builtinRedaction), lc.customRules...),
		NeverMask: []source.NeverMaskEntry{{ID: "nm_1", Preview: "sk-test-…0000"}, {ID: "nm_2", Preview: "nw-sandbox-…demo"}},
	}
	actionFor := map[string]string{}
	for _, rule := range d.policy.Rules {
		if _, ok := actionFor[rule.Kind]; !ok {
			actionFor[rule.Kind] = rule.Action
		}
	}
	var active []int
	for mi, m := range d.members {
		if m.Status == "active" {
			active = append(active, mi)
		}
	}
	for i := 0; i < 64; i++ {
		x := r.Float64()
		kind := redactionWeights[len(redactionWeights)-1].kind
		for _, w := range redactionWeights {
			if x < w.weight {
				kind = w.kind
				break
			}
			x -= w.weight
		}
		// Engineers paste most of the secrets.
		mi := active[r.IntN(len(active))]
		if r.Float64() < 0.55 {
			mi = active[r.IntN(deptBases[0].size-1)]
		}
		previews := redactionPreviews[kind]
		d.events = append(d.events, source.RedactionEvent{
			ID:         fmt.Sprintf("red_%04d", 900-i),
			Time:       d.anchor.Add(-time.Duration(r.Int64N(int64(periodDays * 24 * time.Hour)))).Truncate(time.Second),
			MemberName: d.members[mi].Name,
			Kind:       kind,
			Label:      customLabel(kind, lc),
			Action:     actionFor[kind],
			Preview:    previews[r.IntN(len(previews))],
			Client:     d.states[mi].client,
			Count:      1 + r.IntN(3),
		})
	}
	slices.SortFunc(d.events, func(a, b source.RedactionEvent) int { return b.Time.Compare(a.Time) })
}

func (d *dataset) buildAudit(r *rand.Rand, lc *locale) {
	owner := d.members[0].Name
	productAdmin := d.members[18].Name
	dataAdmin := d.members[30].Name
	directory := connectorName(lc.directory)
	at := func(daysAgo int) time.Time {
		return d.anchor.AddDate(0, 0, -daysAgo).Add(-time.Duration(r.IntN(9*60)) * time.Minute)
	}
	add := func(daysAgo int, actor, action, target string) {
		d.audit = append(d.audit, source.AuditEntry{Time: at(daysAgo), Actor: actor, Action: action, Target: target})
	}
	add(0, owner, "redaction.policy_updated", lc.customRules[1].Label)
	add(1, dataAdmin, "budget.updated", d.departments[3].Name)
	add(2, directory, "member.synced", d.members[39].Name)
	add(3, owner, "topup.paid", "$5,000.00")
	add(4, d.members[3].Name, "key.created", d.ws.KeyPrefix+"-…"+randomKeyTail(r))
	add(5, productAdmin, "department.models_updated", d.departments[1].Name)
	add(6, owner, "member.invited", d.members[44].Email)
	add(8, d.members[8].Name, "key.created", d.ws.KeyPrefix+"-…"+randomKeyTail(r))
	add(10, directory, "member.offboarded", d.members[17].Name)
	add(10, directory, "key.revoked", d.members[17].Name)
	add(11, directory, "member.offboarded", d.members[47].Name)
	add(11, directory, "key.revoked", d.members[47].Name)
	add(13, owner, "alert.updated", "$2,000.00")
	add(14, productAdmin, "budget.updated", d.members[21].Name)
	add(16, owner, "role.updated", dataAdmin)
	add(17, dataAdmin, "department.models_updated", d.departments[4].Name)
	add(19, owner, "topup.paid", "$5,000.00")
	add(21, directory, "member.synced", d.members[38].Name)
	add(22, owner, "redaction.policy_updated", lc.customRules[0].Label)
	add(24, owner, "integration.connected", connectorName(lc.notify))
	add(26, owner, "member.invited", d.members[45].Email)
	add(27, owner, "department.created", d.departments[5].Name)
	add(28, owner, "integration.connected", directory)
	add(29, owner, "budget.updated", d.departments[0].Name)
	slices.SortFunc(d.audit, func(a, b source.AuditEntry) int { return b.Time.Compare(a.Time) })
	for i := range d.audit {
		d.audit[i].ID = fmt.Sprintf("aud_%04d", 500-i)
	}
}

func (d *dataset) buildWallet(lc *locale) {
	plan := []struct {
		daysAgo int
		amount  float64
	}{{3, 5000}, {19, 5000}, {34, 3000}, {51, 5000}, {66, 2000}, {83, 1000}}
	d.wallet = source.Wallet{BalanceUSD: 12480.35, AlertBelowUSD: 2000}
	for i, p := range plan {
		method := lc.topupMethods[i%len(lc.topupMethods)]
		d.wallet.Topups = append(d.wallet.Topups, source.Topup{
			ID:        fmt.Sprintf("top_%03d", 120-i),
			Time:      d.anchor.AddDate(0, 0, -p.daysAgo).Add(-3 * time.Hour),
			AmountUSD: p.amount,
			Method:    method,
			Status:    "paid",
			Invoice:   method == "card",
			TradeNo:   fmt.Sprintf("demo_%03d", 120-i),
		})
	}
}

func (d *dataset) buildIntegrations(lc *locale) {
	type spec struct{ id, category, region string }
	specs := []spec{
		{"modelflare", "login", "global"}, {"okta", "login", "global"}, {"entra", "login", "global"},
		{"google", "login", "global"}, {"oidc", "login", "global"}, {"saml", "login", "global"},
		{"feishu", "login", "cn"}, {"lark", "login", "global"}, {"wecom", "login", "cn"}, {"dingtalk", "login", "cn"},
		{"okta", "directory", "global"}, {"entra", "directory", "global"}, {"google", "directory", "global"},
		{"scim", "directory", "global"}, {"ldap", "directory", "global"},
		{"feishu", "directory", "cn"}, {"lark", "directory", "global"}, {"wecom", "directory", "cn"}, {"dingtalk", "directory", "cn"},
		{"email", "notify", "global"}, {"webhook", "notify", "global"}, {"slack", "notify", "global"},
		{"teams", "notify", "global"}, {"feishu", "notify", "cn"}, {"lark", "notify", "global"},
		{"wecom", "notify", "cn"}, {"dingtalk", "notify", "cn"},
	}
	synced := 0
	for _, m := range d.members {
		if m.Source == lc.directory {
			synced++
		}
	}
	for _, s := range specs {
		in := source.Integration{ID: s.id, Category: s.category, Region: s.region, Status: "available"}
		connected := s.id == "modelflare" ||
			(s.id == lc.directory && s.category != "notify") ||
			(s.id == lc.notify && s.category == "notify") ||
			(s.id == "email" && s.category == "notify")
		if connected {
			in.Status = "connected"
		}
		if connected && s.category == "directory" {
			at := d.anchor.Add(-47 * time.Minute)
			in.SyncedAt, in.SyncedUser = &at, synced
		}
		d.integrations = append(d.integrations, in)
	}
}

func connectorName(id string) string {
	switch id {
	case "okta":
		return "Okta"
	case "feishu":
		return "飞书"
	case "slack":
		return "Slack"
	}
	return id
}

func memberIndex(members []source.Member, id string) int {
	return slices.IndexFunc(members, func(m source.Member) bool { return m.ID == id })
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

// customLabel names the custom rule behind a demo event.
func customLabel(kind string, lc *locale) string {
	if kind != "custom" || len(lc.customRules) == 0 {
		return ""
	}
	return lc.customRules[0].Label
}
