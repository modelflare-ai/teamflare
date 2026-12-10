package httpapi

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/modelflare-ai/teamflare/internal/connector"
	"github.com/modelflare-ai/teamflare/internal/dirsync"
	"github.com/modelflare-ai/teamflare/internal/modelflare"
	"github.com/modelflare-ai/teamflare/internal/store"
)

// Alerts are written in English and Simplified Chinese; each channel picks
// one with its language setting.

func link(conn *store.Connection, path string) string { return conn.InstanceURL + path }

func usd(v float64) string { return "$" + strconv.FormatFloat(v, 'f', 2, 64) }

func testMessage(conn *store.Connection) connector.Message {
	return connector.Message{
		Event: "test",
		Title: map[string]string{"en": "Teamflare test alert", "zh-CN": "Teamflare 测试通知"},
		Text: map[string]string{
			"en":    fmt.Sprintf("This channel is connected. %s alerts will arrive here.", conn.EnterpriseName),
			"zh-CN": fmt.Sprintf("通知渠道已接通，%s 的告警会发到这里。", conn.EnterpriseName),
		},
		Link: link(conn, "/integrations"),
	}
}

func balanceMessage(conn *store.Connection, w modelflare.Wallet) connector.Message {
	return connector.Message{
		Event: "balance_low",
		Title: map[string]string{"en": "Balance is running low", "zh-CN": "余额不足"},
		Text: map[string]string{
			"en": fmt.Sprintf("%s has %s left, below the %s alert line. Requests stop when the balance runs out.",
				conn.EnterpriseName, usd(w.BalanceUSD), usd(w.AlertBelowUSD)),
			"zh-CN": fmt.Sprintf("%s 余额剩 %s，低于提醒线 %s。余额用完后员工请求会停止。",
				conn.EnterpriseName, usd(w.BalanceUSD), usd(w.AlertBelowUSD)),
		},
		Link: link(conn, "/billing"),
		Data: map[string]any{"balance_usd": w.BalanceUSD, "alert_below_usd": w.AlertBelowUSD},
	}
}

func departmentBudgetMessage(conn *store.Connection, d modelflare.Department, level int) connector.Message {
	m := connector.Message{
		Event: "department_budget",
		Link:  link(conn, "/departments"),
		Data: map[string]any{
			"department_id": d.ID, "department": d.Name, "level": level,
			"used_usd": d.Budget.UsedUSD, "limit_usd": d.Budget.LimitUSD,
		},
	}
	if level >= 100 {
		m.Title = map[string]string{"en": "Department budget used up", "zh-CN": "部门预算已用完"}
		m.Text = map[string]string{
			"en": fmt.Sprintf("%s has used %s of its %s budget. Its members' requests stop until the budget is raised or renews.",
				d.Name, usd(d.Budget.UsedUSD), usd(d.Budget.LimitUSD)),
			"zh-CN": fmt.Sprintf("%s 已用 %s，预算 %s 已用完。在调高预算或下个周期开始前，该部门成员的请求会被拒绝。",
				d.Name, usd(d.Budget.UsedUSD), usd(d.Budget.LimitUSD)),
		}
		return m
	}
	m.Title = map[string]string{"en": "Department at 80% of budget", "zh-CN": "部门预算已用 80%"}
	m.Text = map[string]string{
		"en":    fmt.Sprintf("%s has used %s of its %s budget.", d.Name, usd(d.Budget.UsedUSD), usd(d.Budget.LimitUSD)),
		"zh-CN": fmt.Sprintf("%s 已用 %s，预算 %s。", d.Name, usd(d.Budget.UsedUSD), usd(d.Budget.LimitUSD)),
	}
	return m
}

func memberBudgetMessage(conn *store.Connection, m modelflare.Member) connector.Message {
	return connector.Message{
		Event: "member_budget",
		Title: map[string]string{"en": "A member used up their budget", "zh-CN": "成员预算已用完"},
		Text: map[string]string{
			"en": fmt.Sprintf("%s has used %s of their %s budget; their requests stop until it is raised or renews.",
				m.Name, usd(m.Budget.UsedUSD), usd(m.Budget.LimitUSD)),
			"zh-CN": fmt.Sprintf("%s 已用 %s，个人预算 %s 已用完，调高预算或下个周期开始前请求会被拒绝。",
				m.Name, usd(m.Budget.UsedUSD), usd(m.Budget.LimitUSD)),
		},
		Link: link(conn, "/members/"+strconv.Itoa(m.ID)),
		Data: map[string]any{"member_id": m.ID, "member": m.Name, "used_usd": m.Budget.UsedUSD, "limit_usd": m.Budget.LimitUSD},
	}
}

func blockedMessage(conn *store.Connection, page modelflare.Page[modelflare.RedactionEvent]) connector.Message {
	kinds := map[string]int{}
	var order []string
	for _, e := range page.Items {
		label := firstNonEmpty(e.Label, e.Kind)
		if kinds[label] == 0 {
			order = append(order, label)
		}
		kinds[label]++
	}
	var parts []string
	for _, k := range order {
		parts = append(parts, fmt.Sprintf("%s × %d", k, kinds[k]))
	}
	detail := strings.Join(parts, ", ")
	return connector.Message{
		Event: "redaction_block",
		Title: map[string]string{"en": "Requests blocked for sensitive data", "zh-CN": "有请求因敏感信息被拦截"},
		Text: map[string]string{
			"en":    fmt.Sprintf("%d requests were blocked in the last few minutes because they carried sensitive data (%s).", page.Total, detail),
			"zh-CN": fmt.Sprintf("最近几分钟有 %d 个请求因带有敏感信息被拦截（%s）。", page.Total, detail),
		},
		Link: link(conn, "/redaction"),
		Data: map[string]any{"blocked": page.Total, "kinds": kinds},
	}
}

// syncMessage tells admins when a directory sync failed or disabled
// people. Routine syncs that only add or update people stay quiet.
func syncMessage(conn *store.Connection, typ string, run dirsync.Run) (connector.Message, bool) {
	m := connector.Message{
		Link: link(conn, "/integrations"),
		Data: map[string]any{
			"directory": typ, "people": run.People, "created": run.Created, "updated": run.Updated,
			"disabled": run.Disabled, "problems": run.Problems, "error": run.Error,
		},
	}
	switch {
	case run.Error != "":
		m.Event = "sync_failed"
		m.Title = map[string]string{"en": "Directory sync failed", "zh-CN": "通讯录同步失败"}
		m.Text = map[string]string{
			"en":    fmt.Sprintf("Syncing %s changed nothing: %s", typ, run.Error),
			"zh-CN": fmt.Sprintf("%s 同步未做任何改动：%s", typ, run.Error),
		}
	case run.Disabled > 0 || len(run.Problems) > 0:
		m.Event = "sync_changed"
		m.Title = map[string]string{"en": "Directory sync disabled members", "zh-CN": "通讯录同步停用了成员"}
		if run.Disabled == 0 {
			m.Title = map[string]string{"en": "Directory sync had problems", "zh-CN": "通讯录同步部分失败"}
		}
		m.Text = map[string]string{
			"en": fmt.Sprintf("Syncing %s: %d added, %d updated, %d disabled, %d problems.",
				typ, run.Created, run.Updated, run.Disabled, len(run.Problems)),
			"zh-CN": fmt.Sprintf("%s 同步：新增 %d 人，更新 %d 人，停用 %d 人，%d 处失败。",
				typ, run.Created, run.Updated, run.Disabled, len(run.Problems)),
		}
	default:
		return m, false
	}
	return m, true
}
