package demo

import (
	"math"
	"strings"
	"time"

	"github.com/modelflare-ai/teamflare/internal/source"
)

// weekly reports the last days days by week, Monday first, oldest first.
// Weeks inside the detailed period count who really used AI; older weeks
// take their spend from the calendar history and their people from when
// each member started and stopped, with a few skipping any given week.
func (d *dataset) weekly(days int) source.UsageReport {
	if days <= 0 || days > source.CalendarDays {
		days = 84
	}
	today, _ := time.Parse(time.DateOnly, d.days[periodDays-1])
	monday := func(t time.Time) time.Time { return t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7)) }
	history := map[string]source.UsageRow{}
	for _, row := range d.history {
		history[row.Key] = row
	}
	perDay := map[string][]usageEntry{}
	for _, e := range d.usage {
		perDay[d.days[e.day]] = append(perDay[d.days[e.day]], e)
	}
	out := source.UsageReport{GroupBy: "week", Rows: []source.UsageRow{}}
	start := monday(today.AddDate(0, 0, -days)).AddDate(0, 0, 7)
	out.From, out.To = start.Format(time.DateOnly), today.Format(time.DateOnly)
	for week, n := start, 0; !week.After(today); week, n = week.AddDate(0, 0, 7), n+1 {
		row := source.UsageRow{Key: week.Format(time.DateOnly), Label: week.Format(time.DateOnly)}
		active := map[int]bool{}
		for i := 0; i < 7; i++ {
			day := week.AddDate(0, 0, i)
			if day.After(today) {
				break
			}
			key := day.Format(time.DateOnly)
			if entries, ok := perDay[key]; ok {
				for _, e := range entries {
					row.Add(e.totals)
					active[e.member] = true
				}
				continue
			}
			h := history[key]
			row.SpendUSD += h.SpendUSD
			row.Requests += h.Requests
			ago := int(today.Sub(day).Hours() / 24)
			for mi := range d.states {
				if d.states[mi].usedOn(ago) && (mi*7919+n*104729)%100 < 92 {
					active[mi] = true
				}
			}
		}
		row.SpendUSD = round2(row.SpendUSD)
		row.ActiveMembers = len(active)
		out.Totals.Add(row.UsageTotals)
		out.Rows = append(out.Rows, row)
	}
	out.Totals.SpendUSD = round2(out.Totals.SpendUSD)
	return out
}

// smallShare is the share of a client's requests that are small: at most
// a few thousand input and one thousand output tokens. Chat apps send many;
// coding agents carry long context in nearly every request.
func smallShare(st memberState) float64 {
	switch {
	case st.lowCache:
		return 0
	case st.client == "api":
		return 0.35
	case st.client == "claude-code" || st.client == "codex" || st.client == "cursor":
		return 0.03
	default:
		return 0.5
	}
}

// smallReport is report over small requests only.
func (d *dataset) smallReport(groupBy string, days int) source.UsageReport {
	return d.reportOf(groupBy, days, func(e usageEntry) source.UsageTotals {
		n := int64(math.Round(float64(e.totals.Requests) * smallShare(d.states[e.member])))
		t := source.UsageTotals{Requests: n, InputTokens: n * 1800, OutputTokens: n * 420, CacheReadTokens: n * 300}
		t.SpendUSD = costOf(e.model, t)
		return t
	})
}

// cacheRebuilds makes up the requests in which coding-agent users came back
// to a long conversation after the prompt cache expired. A few people do it
// often; most now and then. Only Anthropic models charge for cache writes.
func (d *dataset) cacheRebuilds(days int) []source.CacheRebuild {
	if days <= 0 || days > periodDays {
		days = periodDays
	}
	type key struct {
		member int
		model  string
	}
	requests := map[key]int64{}
	var order []key
	for _, e := range d.usage {
		if e.day < periodDays-days || !strings.HasPrefix(e.model, "claude-") {
			continue
		}
		st := d.states[e.member]
		if st.client != "claude-code" && st.client != "cursor" {
			continue
		}
		k := key{e.member, e.model}
		if requests[k] == 0 {
			order = append(order, k)
		}
		requests[k] += e.totals.Requests
	}
	var out []source.CacheRebuild
	for _, k := range order {
		rate := 0.006
		if k.member%7 == 3 {
			rate = 0.035
		}
		n := int64(math.Round(float64(requests[k]) * rate))
		if n == 0 {
			continue
		}
		write := int64(70_000 + (k.member%5)*18_000)
		m := modelByID(k.model)
		spend := float64(n) * (float64(write)*m.InputPerMTokUSD*1.25 + 900*m.OutputPerMTokUSD) / 1e6
		out = append(out, source.CacheRebuild{
			MemberID:         d.members[k.member].ID,
			MemberName:       d.members[k.member].Name,
			Model:            k.model,
			Rebuilds:         n,
			CacheWriteTokens: n * write,
			SpendUSD:         round2(spend),
		})
	}
	return out
}
