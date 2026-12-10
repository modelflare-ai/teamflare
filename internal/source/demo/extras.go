package demo

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/modelflare-ai/teamflare/internal/source"
)

// demoGroup is a route of the demo company, labelled in both languages.
type demoGroup struct {
	source.Group
	label, labelZh string
	desc, descZh   string
	models         []string
}

// The demo's routes. Ratios are illustrative, not Modelflare's prices.
var demoGroups = []demoGroup{
	{
		Group: source.Group{ID: "openai-stable", Family: "openai", Ratio: 0.06, Default: true, Recommended: true, RPM: 600, Unlocked: true},
		label: "OpenAI stable", labelZh: "OpenAI 稳定线路",
		desc: "Official-grade capacity for GPT models.", descZh: "GPT 系列模型的稳定线路。",
		models: []string{"gpt-6.2-sol", "gpt-6.1-terra"},
	},
	{
		Group: source.Group{ID: "claude-stable", Family: "claude", Ratio: 0.12, Recommended: true, RPM: 300, Unlocked: true},
		label: "Claude stable", labelZh: "Claude 稳定线路",
		desc: "Steady Claude capacity for coding agents.", descZh: "适合编程 Agent 的 Claude 稳定线路。",
		models: []string{"claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"},
	},
	{
		Group: source.Group{ID: "claude-backup", Family: "claude", Ratio: 0.18, RPM: 120, Unlocked: true},
		label: "Claude backup", labelZh: "Claude 备用线路",
		desc: "A second Claude route to fall back to.", descZh: "Claude 的第二条线路，适合作为备用。",
		models: []string{"claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"},
	},
	{
		Group: source.Group{ID: "gemini", Family: "gemini", Ratio: 0.2, RPM: 300, Unlocked: true},
		label: "Gemini", labelZh: "Gemini",
		desc: "Gemini models.", descZh: "Gemini 系列模型。",
		models: []string{"gemini-3.8-flash"},
	},
	{
		Group: source.Group{ID: "cn-models", Family: "cn", Ratio: 0.5, RPM: 300, Unlocked: true},
		label: "DeepSeek & Kimi", labelZh: "DeepSeek 与 Kimi",
		desc: "Models from China-based labs.", descZh: "国产模型线路。",
		models: []string{"deepseek-v4-pro", "kimi-k3.1-pro"},
	},
	{
		Group: source.Group{ID: "claude-first-topup", Family: "claude", Ratio: 0.08, RPM: 30, FallbackRequired: true, UnlockTopupUSD: 20},
		label: "Claude first top-up offer", labelZh: "Claude 首充特惠",
		desc: "Opens after the first top-up; needs a fallback route.", descZh: "首次充值后开放，需要设置备用线路。",
		models: []string{"claude-opus-5-5", "claude-sonnet-5-5"},
	},
}

func (d *dataset) zh() bool { return d.lang == "zh-CN" }

// routeKeys gives the demo's keys the routes a company would pick: smart
// keys for chat apps and keys limited to models across vendors, Claude with
// a fallback for coding agents, the OpenAI route for the rest.
func (d *dataset) routeKeys() {
	for i := range d.keys {
		k := &d.keys[i]
		k.FallbackGroups = []string{}
		switch {
		case len(k.Models) > 0 || i%4 == 0:
			k.Group, k.RoutingStrategy = "auto", "balanced"
		case i%4 == 3:
			k.Group, k.RoutingStrategy = "auto", "low_cost"
		case i%4 == 1:
			k.Group, k.FallbackGroups = "claude-stable", []string{"claude-backup"}
		default:
			k.Group = "openai-stable"
		}
	}
}

func (d *dataset) buildExtras(lc *locale) {
	d.lang = lc.lang
	for _, g := range demoGroups {
		out := g.Group
		out.Label, out.Description = g.label, g.desc
		if d.zh() {
			out.Label, out.Description = g.labelZh, g.descZh
		}
		d.groups = append(d.groups, out)
	}
	d.buildInvitations()
	d.buildCreations()
}

func (d *dataset) buildInvitations() {
	owner := d.members[0].ID
	invite := func(email, role string, budget *float64, daysAgo int) source.PendingInvitation {
		created := d.anchor.AddDate(0, 0, -daysAgo).Add(-2 * time.Hour)
		inv := source.PendingInvitation{
			ID: fmt.Sprintf("inv_%02d", len(d.invitations)+1), Email: email, Role: role,
			BudgetMode: "unlimited", Status: "pending", InvitedBy: owner,
			CreatedAt: created, ExpiresAt: created.AddDate(0, 0, 7),
		}
		if budget != nil {
			inv.BudgetMode, inv.BudgetLimitUSD = "monthly", budget
		}
		if !inv.ExpiresAt.After(d.anchor) {
			inv.Status = "expired"
		}
		return inv
	}
	eighty, fifty := 80.0, 50.0
	d.invitations = []source.PendingInvitation{
		invite("lena.fischer@"+emailDomain, "member", &eighty, 1),
		invite("omar.haddad@"+emailDomain, "admin", nil, 3),
		invite("contractor.ux@example.org", "member", &fifty, 11),
	}
}

// demoCreation is a sample image a member made, drawn as a gradient so the
// demo ships no pictures.
type demoCreation struct {
	member         int
	model          string
	prompt, zh     string
	from, to       string
	daysAgo, hours int
	cost           float64
	video          bool
}

var demoCreationPlan = []demoCreation{
	{member: 3, model: "gpt-image-2.5", prompt: "Launch banner for the Q1 analytics release, clean flat style", zh: "一季度数据分析新版本的发布横幅，扁平简洁风格", from: "#ff5a2b", to: "#ffb347", daysAgo: 0, hours: 3, cost: 0.08},
	{member: 22, model: "gpt-image-2.5", prompt: "Product hero shot of a smart thermostat on a wooden shelf", zh: "智能温控器放在木质置物架上的产品主图", from: "#3a7bd5", to: "#00d2ff", daysAgo: 1, hours: 5, cost: 0.08},
	{member: 23, model: "seedance-2.5", prompt: "Six-second product teaser, camera orbits the device", zh: "六秒产品预告片，镜头环绕设备一周", from: "#232526", to: "#414345", daysAgo: 1, hours: 9, cost: 0.62, video: true},
	{member: 22, model: "gpt-image-2.5", prompt: "Social post illustration: team collaborating around a dashboard", zh: "社交媒体配图：团队围着仪表盘协作", from: "#8e2de2", to: "#4a00e0", daysAgo: 2, hours: 2, cost: 0.08},
	{member: 31, model: "flux-3-pro", prompt: "Customer story cover, warm office light, two people talking", zh: "客户案例封面，温暖的办公室灯光，两个人在交谈", from: "#f7971e", to: "#ffd200", daysAgo: 4, hours: 7, cost: 0.05},
	{member: 3, model: "gpt-image-2.5", prompt: "Icon set for onboarding steps, rounded line icons", zh: "新手引导步骤的图标组，圆角线性图标", from: "#11998e", to: "#38ef7d", daysAgo: 6, hours: 4, cost: 0.08},
	{member: 24, model: "flux-3-pro", prompt: "Event poster for the developer meetup, bold typography", zh: "开发者沙龙活动海报，醒目的字体排版", from: "#ee0979", to: "#ff6a00", daysAgo: 9, hours: 6, cost: 0.05},
	{member: 23, model: "gpt-image-2.5", prompt: "Webinar thumbnail with a laptop and charts", zh: "线上讲座缩略图，笔记本电脑与图表", from: "#5433ff", to: "#20bdff", daysAgo: 13, hours: 1, cost: 0.08},
}

// gradientImage is an SVG data URL: a diagonal gradient with a soft mark.
func gradientImage(from, to string) string {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="1024" height="1024" viewBox="0 0 1024 1024">` +
		`<defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="` + from +
		`"/><stop offset="1" stop-color="` + to + `"/></linearGradient></defs>` +
		`<rect width="1024" height="1024" fill="url(#g)"/>` +
		`<circle cx="700" cy="330" r="170" fill="#fff" fill-opacity="0.18"/>` +
		`<rect x="180" y="600" width="520" height="56" rx="28" fill="#fff" fill-opacity="0.22"/>` +
		`<rect x="180" y="690" width="340" height="40" rx="20" fill="#fff" fill-opacity="0.16"/></svg>`
	return "data:image/svg+xml," + strings.ReplaceAll(url.PathEscape(svg), "%2F", "/")
}

func (d *dataset) buildCreations() {
	for i, p := range demoCreationPlan {
		if p.member >= len(d.members) {
			continue
		}
		m := d.members[p.member]
		prompt := p.prompt
		if d.zh() {
			prompt = p.zh
		}
		c := source.Creation{
			ID: fmt.Sprintf("demo_task_%02d", i+1), MemberID: m.ID, MemberName: m.Name, Model: p.model,
			Prompt: prompt, CostUSD: p.cost, Type: "image",
			CreatedAt: d.anchor.AddDate(0, 0, -p.daysAgo).Add(-time.Duration(p.hours) * time.Hour),
		}
		out := source.CreationOutput{ID: fmt.Sprintf("demo_out_%02d", i+1), Type: "image", URL: gradientImage(p.from, p.to), Width: 1024, Height: 1024}
		if p.video {
			// A video the gateway is still storing: the console shows that
			// state instead of a player.
			c.Type = "video"
			out = source.CreationOutput{ID: out.ID, Type: "video", CoverURL: out.URL, Width: 1280, Height: 720, Saving: true}
		}
		c.Outputs = []source.CreationOutput{out}
		d.creations = append(d.creations, c)
	}
}

func (s *Source) Groups(ctx context.Context) ([]source.Group, error) {
	return slices.Clone(s.data(ctx).groups), nil
}

func (s *Source) Invitations(ctx context.Context) ([]source.PendingInvitation, error) {
	return slices.Clone(s.data(ctx).invitations), nil
}

// Creations is one page: the demo has fewer than a page of them.
func (s *Source) Creations(ctx context.Context, q source.CreationQuery) (source.CreationPage, error) {
	out := source.CreationPage{Items: []source.Creation{}}
	if q.Cursor != "" {
		return out, nil
	}
	for _, c := range s.data(ctx).creations {
		if q.MemberID == "" || c.MemberID == q.MemberID {
			out.Items = append(out.Items, c)
		}
	}
	return out, nil
}

// TopupInvoice has no PDF to give: the demo company's payments are made up.
func (s *Source) TopupInvoice(context.Context, string) ([]byte, error) {
	return nil, source.ErrUnavailable
}

// demoModelGroups lists the routes that carry each demo model.
func demoModelGroups(id string) []string {
	var out []string
	for _, g := range demoGroups {
		if slices.Contains(g.models, id) {
			out = append(out, g.ID)
		}
	}
	return out
}
