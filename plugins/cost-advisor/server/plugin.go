// Package costadvisor finds money the enterprise spends without need and
// works out, from its own requests and model prices, what it would save.
// Every figure is measured on the last 30 days; none is a guessed share.
//
// Two findings come from published work on what wastes money with AI:
//   - Cache rebuilds. Coming back to a long conversation after the prompt
//     cache expired (five minutes, or an hour) writes the whole conversation
//     into the cache again, at a premium; measured on Claude Code that is
//     about ten times the next message of a warm session
//     (github.com/inevolin/claude-code-usage-analysis). Compacting before a
//     break, or clearing and restating the task after it, avoids it.
//   - Small requests on flagship models. Routers such as RouteLLM
//     (github.com/lm-sys/RouteLLM) send easy requests to a cheaper model
//     with little loss of quality. Requests with a short prompt and a short
//     answer are the easiest; their cost on the cheaper model is exact.
//
// Model prices are list prices, while the enterprise pays its group's
// ratio of them, a fraction for most groups. Each model's paid rate is
// measured from the same 30 days, its spend over the list cost of its
// tokens, and every saving is scaled by it.
package costadvisor

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/modelflare-ai/teamflare/internal/plugin"
	"github.com/modelflare-ai/teamflare/internal/source"
)

// Plugin is the cost advisor plugin.
type Plugin struct{}

// New returns the plugin.
func New() Plugin { return Plugin{} }

func (Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: "cost-advisor", Version: "0.2.0", Category: "insights", Options: []plugin.Option{
		// One switch per finding, and whether findings name people.
		{Key: "cache_rebuilds", Default: true},
		{Key: "small_on_flagship", Default: true},
		{Key: "idle_keys", Default: true},
		{Key: "budget_pressure", Default: true},
		{Key: "names", Default: true},
	}}
}

func (Plugin) Register(r plugin.Router) {
	r.Get("suggestions", suggestions)
}

// Suggestion is one finding. Kind selects the console's wording; Params
// fill it in. SavingUSD is the measured saving over PeriodDays.
type Suggestion struct {
	ID        string         `json:"id"`
	Kind      string         `json:"kind"`
	Severity  string         `json:"severity"`
	SavingUSD float64        `json:"saving_usd"`
	Params    map[string]any `json:"params"`
	Targets   []string       `json:"targets,omitempty"`
}

// Report is the plugin's answer, with the thresholds it measured by.
type Report struct {
	PeriodDays     int          `json:"period_days"`
	SpendUSD       float64      `json:"spend_usd"`
	TotalSavingUSD float64      `json:"total_saving_usd"`
	Suggestions    []Suggestion `json:"suggestions"`
	MinCacheWrite  int          `json:"min_cache_write"`
	SmallInput     int          `json:"small_input"`
	SmallOutput    int          `json:"small_output"`
}

const (
	periodDays = 30
	// A small request has at most smallInput input tokens, cached ones
	// included, and smallOutput output tokens: a question and a short
	// answer, not a coding agent carrying a whole project.
	smallInput  = 4000
	smallOutput = 1000
	// cacheWritePremium is what a 5-minute cache write costs over the input
	// price on Anthropic models; a 1-hour write costs 2x, so this is the
	// lower bound.
	cacheWritePremium = 1.25
)

func suggestions(c *plugin.Call) (any, error) {
	ctx := c.Context()
	models, err := c.Source.Models(ctx)
	if err != nil {
		return nil, err
	}
	all, err := c.Source.Usage(ctx, source.UsageQuery{Days: periodDays, GroupBy: "model"})
	if err != nil {
		return nil, err
	}
	small, err := c.Source.Usage(ctx, source.UsageQuery{
		Days: periodDays, GroupBy: "model", MaxInput: smallInput, MaxOutput: smallOutput,
	})
	if err != nil {
		return nil, err
	}
	rebuilds, err := c.Source.CacheRebuilds(ctx, periodDays)
	if err != nil {
		return nil, err
	}
	keys, err := c.Source.Keys(ctx, source.KeyQuery{PageQuery: source.PageQuery{PageSize: 100}, Status: "active"})
	if err != nil {
		return nil, err
	}
	departments, err := c.Source.Departments(ctx)
	if err != nil {
		return nil, err
	}

	report := Report{
		PeriodDays: periodDays, SpendUSD: all.Totals.SpendUSD, Suggestions: []Suggestion{},
		MinCacheWrite: source.CacheRebuildMinWrite, SmallInput: smallInput, SmallOutput: smallOutput,
	}
	rates := paidRates(models, all.Rows)
	if s, ok := cacheRebuilds(models, rates, rebuilds); ok && c.Option("cache_rebuilds") {
		report.Suggestions = append(report.Suggestions, s)
	}
	if c.Option("small_on_flagship") {
		report.Suggestions = append(report.Suggestions, smallOnFlagship(models, rates, small.Rows)...)
	}
	if s, ok := idleKeys(keys.Items); ok && c.Option("idle_keys") {
		report.Suggestions = append(report.Suggestions, s)
	}
	if c.Option("budget_pressure") {
		report.Suggestions = append(report.Suggestions, budgetPressure(departments)...)
	}
	for i := range report.Suggestions {
		if !c.Option("names") {
			report.Suggestions[i].Targets = nil
		}
		report.TotalSavingUSD += report.Suggestions[i].SavingUSD
	}
	report.TotalSavingUSD = round2(report.TotalSavingUSD)
	slices.SortStableFunc(report.Suggestions, func(a, b Suggestion) int { return cmp.Compare(b.SavingUSD, a.SavingUSD) })
	return report, nil
}

func priceOf(models []source.Model, id string) (source.Model, bool) {
	i := slices.IndexFunc(models, func(m source.Model) bool { return m.ID == id })
	if i < 0 {
		return source.Model{}, false
	}
	return models[i], true
}

func costAt(m source.Model, t source.UsageTotals) float64 {
	return (float64(t.InputTokens)*m.InputPerMTokUSD +
		float64(t.OutputTokens)*m.OutputPerMTokUSD +
		float64(t.CacheReadTokens)*m.CacheReadPerMTokUSD +
		float64(t.CacheWriteTokens)*m.InputPerMTokUSD*cacheWritePremium) / 1e6
}

// paidRates measures, per model, what the enterprise paid against list
// prices: its spend over the list cost of the same tokens. A model without
// usage or price has no rate.
func paidRates(models []source.Model, rows []source.UsageRow) map[string]float64 {
	rates := map[string]float64{}
	for _, row := range rows {
		m, ok := priceOf(models, row.Key)
		if !ok {
			continue
		}
		if list := costAt(m, row.UsageTotals); list > 0 && row.SpendUSD > 0 {
			rates[m.ID] = row.SpendUSD / list
		}
	}
	return rates
}

// rateOf is a model's paid rate, else the fallback's (a model of the same
// vendor, usually sold on the same groups), else the list price.
func rateOf(rates map[string]float64, id, fallback string) float64 {
	if r, ok := rates[id]; ok {
		return r
	}
	if r, ok := rates[fallback]; ok {
		return r
	}
	return 1
}

// balancedFor returns the index of the vendor's newest balanced model: the
// greatest ID, since model IDs carry their version.
func balancedFor(models []source.Model, flagship source.Model) int {
	best := -1
	for i, o := range models {
		if o.Vendor == flagship.Vendor && o.Tier == "balanced" && (best < 0 || o.ID > models[best].ID) {
			best = i
		}
	}
	return best
}

// cacheRebuilds totals the rebuilds and what they cost over reading the
// same tokens from a warm cache, at the price paid. Targets name the
// members who rebuild most.
func cacheRebuilds(models []source.Model, rates map[string]float64, rows []source.CacheRebuild) (Suggestion, bool) {
	type person struct {
		name     string
		rebuilds int64
		saving   float64
	}
	people := map[string]*person{}
	var order []string
	var count int64
	var saving, spend float64
	for _, row := range rows {
		m, ok := priceOf(models, row.Model)
		if !ok {
			continue
		}
		extra := float64(row.CacheWriteTokens) * (m.InputPerMTokUSD*cacheWritePremium - m.CacheReadPerMTokUSD) / 1e6 *
			rateOf(rates, m.ID, "")
		p := people[row.MemberID]
		if p == nil {
			p = &person{name: row.MemberName}
			people[row.MemberID] = p
			order = append(order, row.MemberID)
		}
		p.rebuilds += row.Rebuilds
		p.saving += extra
		count += row.Rebuilds
		saving += extra
		spend += row.SpendUSD
	}
	if saving < 1 {
		return Suggestion{}, false
	}
	slices.SortStableFunc(order, func(a, b string) int { return cmp.Compare(people[b].saving, people[a].saving) })
	var targets []string
	for _, id := range order {
		targets = append(targets, people[id].name)
	}
	return Suggestion{
		ID:        "cache_rebuilds",
		Kind:      "cache_rebuilds",
		Severity:  severity(saving),
		SavingUSD: round2(saving),
		Params: map[string]any{
			"count": count, "members": len(order), "spend": round2(spend),
			"min_write": source.CacheRebuildMinWrite,
		},
		Targets: targets,
	}, true
}

// smallOnFlagship prices each flagship model's small requests on the same
// vendor's newest balanced model, at the rate paid for it, or for the
// flagship when the enterprise has not used it.
func smallOnFlagship(models []source.Model, rates map[string]float64, rows []source.UsageRow) []Suggestion {
	var out []Suggestion
	for _, row := range rows {
		m, ok := priceOf(models, row.Key)
		if !ok || m.Tier != "flagship" || row.SpendUSD < 1 {
			continue
		}
		alt := balancedFor(models, m)
		if alt < 0 {
			continue
		}
		saving := row.SpendUSD - costAt(models[alt], row.UsageTotals)*rateOf(rates, models[alt].ID, m.ID)
		if saving < 1 {
			continue
		}
		out = append(out, Suggestion{
			ID:        "small_on_flagship:" + m.ID,
			Kind:      "small_on_flagship",
			Severity:  severity(saving),
			SavingUSD: round2(saving),
			Params: map[string]any{
				"model": m.ID, "alternative": models[alt].ID,
				"requests": row.Requests, "spend": round2(row.SpendUSD),
				"max_input": smallInput, "max_output": smallOutput,
			},
		})
	}
	return out
}

// idleKeys lists active keys unused for 30 days: no saving, but each one is
// a credential that can leak.
func idleKeys(keys []source.APIKey) (Suggestion, bool) {
	cutoff := time.Now().AddDate(0, 0, -30)
	var names []string
	for _, k := range keys {
		if k.LastUsedAt == nil && k.CreatedAt.Before(cutoff) || k.LastUsedAt != nil && k.LastUsedAt.Before(cutoff) {
			names = append(names, k.MemberName+" · "+k.Name+" ("+k.Masked+")")
		}
	}
	if len(names) == 0 {
		return Suggestion{}, false
	}
	return Suggestion{
		ID: "idle_keys", Kind: "idle_keys", Severity: "medium",
		Params: map[string]any{"count": len(names), "days": 30}, Targets: names,
	}, true
}

// budgetPressure flags departments that have used 90% of their budget.
func budgetPressure(departments []source.Department) []Suggestion {
	var out []Suggestion
	for _, d := range departments {
		b := d.Budget
		if b.Mode == "unlimited" || b.LimitUSD <= 0 || b.UsedUSD < 0.9*b.LimitUSD {
			continue
		}
		out = append(out, Suggestion{
			ID: "budget_pressure:" + d.ID, Kind: "budget_pressure", Severity: "medium",
			Params: map[string]any{
				"department": d.Name, "used": round2(b.UsedUSD), "limit": round2(b.LimitUSD),
				"percent": int(math.Round(b.UsedUSD / b.LimitUSD * 100)),
			},
		})
	}
	return out
}

func severity(saving float64) string {
	switch {
	case saving >= 300:
		return "high"
	case saving >= 50:
		return "medium"
	default:
		return "low"
	}
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
