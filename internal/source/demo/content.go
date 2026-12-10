package demo

import "github.com/modelflare-ai/teamflare/internal/source"

// The demo company is fictional. Every e-mail address uses the reserved
// .example domain and no key preview is a usable secret.

const emailDomain = "northwind.example"

type person struct {
	name  string
	email string // local part
}

type modelShare struct {
	model string
	share float64
}

// deptBase is the language-independent shape of a demo department.
type deptBase struct {
	id           string
	size         int
	budgetUSD    float64
	memberBudget float64
	reqPerDay    float64
	clients      []string
	mix          []modelShare
	allowed      []string
}

var deptBases = []deptBase{
	{
		id: "dep_eng", size: 18, budgetUSD: 6000, memberBudget: 600, reqPerDay: 140,
		clients: []string{"claude-code", "claude-code", "claude-code", "codex", "cursor"},
		mix: []modelShare{
			{"claude-opus-5-5", 0.36}, {"claude-sonnet-5-5", 0.38},
			{"gpt-6.2-sol", 0.16}, {"claude-haiku-5-5", 0.10},
		},
	},
	{
		id: "dep_product", size: 7, budgetUSD: 600, memberBudget: 150, reqPerDay: 45,
		clients: []string{"cherry-studio", "cherry-studio", "claude-code"},
		mix: []modelShare{
			{"claude-sonnet-5-5", 0.50}, {"gpt-6.1-terra", 0.30}, {"claude-opus-5-5", 0.20},
		},
		allowed: []string{"claude-opus-5-5", "claude-sonnet-5-5", "gpt-6.1-terra", "gemini-3.8-flash"},
	},
	{
		id: "dep_design", size: 5, budgetUSD: 150, memberBudget: 60, reqPerDay: 30,
		clients: []string{"cherry-studio"},
		mix: []modelShare{
			{"claude-sonnet-5-5", 0.40}, {"gemini-3.8-flash", 0.40}, {"gpt-6.1-terra", 0.20},
		},
		allowed: []string{"claude-sonnet-5-5", "gpt-6.1-terra", "gemini-3.8-flash"},
	},
	{
		id: "dep_data", size: 6, budgetUSD: 800, memberBudget: 400, reqPerDay: 60,
		clients: []string{"claude-code", "api"},
		mix: []modelShare{
			{"claude-opus-5-5", 0.30}, {"claude-sonnet-5-5", 0.40}, {"gpt-6.2-sol", 0.30},
		},
	},
	{
		id: "dep_marketing", size: 7, budgetUSD: 300, memberBudget: 80, reqPerDay: 50,
		clients: []string{"cherry-studio"},
		mix: []modelShare{
			{"claude-sonnet-5-5", 0.45}, {"gpt-6.1-terra", 0.25},
			{"deepseek-v4-pro", 0.15}, {"gemini-3.8-flash", 0.15},
		},
		allowed: []string{"claude-sonnet-5-5", "gpt-6.1-terra", "deepseek-v4-pro", "kimi-k3.1-pro", "gemini-3.8-flash"},
	},
	{
		id: "dep_success", size: 5, budgetUSD: 300, memberBudget: 80, reqPerDay: 260,
		clients: []string{"api", "cherry-studio"},
		mix: []modelShare{
			{"claude-haiku-5-5", 0.55}, {"gemini-3.8-flash", 0.30}, {"kimi-k3.1-pro", 0.15},
		},
		allowed: []string{"claude-haiku-5-5", "gemini-3.8-flash", "kimi-k3.1-pro"},
	},
}

// Prices are illustrative demo values, not Modelflare's price list.
var demoModels = []source.Model{
	{ID: "claude-opus-5-5", Vendor: "anthropic", Tier: "flagship", InputPerMTokUSD: 5, OutputPerMTokUSD: 25, CacheReadPerMTokUSD: 0.5},
	{ID: "claude-sonnet-5-5", Vendor: "anthropic", Tier: "balanced", InputPerMTokUSD: 3, OutputPerMTokUSD: 15, CacheReadPerMTokUSD: 0.3},
	{ID: "claude-haiku-5-5", Vendor: "anthropic", Tier: "fast", InputPerMTokUSD: 1, OutputPerMTokUSD: 5, CacheReadPerMTokUSD: 0.1},
	{ID: "gpt-6.2-sol", Vendor: "openai", Tier: "flagship", InputPerMTokUSD: 2.5, OutputPerMTokUSD: 15, CacheReadPerMTokUSD: 0.25},
	{ID: "gpt-6.1-terra", Vendor: "openai", Tier: "balanced", InputPerMTokUSD: 1.25, OutputPerMTokUSD: 10, CacheReadPerMTokUSD: 0.125},
	{ID: "gemini-3.8-flash", Vendor: "google", Tier: "fast", InputPerMTokUSD: 0.3, OutputPerMTokUSD: 2.5, CacheReadPerMTokUSD: 0.03},
	{ID: "deepseek-v4-pro", Vendor: "deepseek", Tier: "balanced", InputPerMTokUSD: 0.6, OutputPerMTokUSD: 2.4, CacheReadPerMTokUSD: 0.06},
	{ID: "kimi-k3.1-pro", Vendor: "moonshot", Tier: "balanced", InputPerMTokUSD: 0.8, OutputPerMTokUSD: 3.2, CacheReadPerMTokUSD: 0.08},
}

// locale is everything about the demo company that changes with language.
type locale struct {
	lang         string
	company      string
	deptNames    map[string]string
	people       []person
	directory    string // the directory connector members were synced from
	notify       string // the chat connector used for alerts
	keyNames     map[string]string
	topupMethods []string
	customRules  []source.RedactionRule
}

var locales = map[string]*locale{
	"en": {
		lang:    "en",
		company: "Northwind Labs",
		deptNames: map[string]string{
			"dep_eng": "Engineering", "dep_product": "Product", "dep_design": "Design",
			"dep_data": "Data", "dep_marketing": "Marketing", "dep_success": "Customer Success",
		},
		directory: "okta",
		notify:    "slack",
		keyNames: map[string]string{
			"claude-code": "Claude Code", "codex": "Codex", "cursor": "Cursor",
			"cherry-studio": "Cherry Studio", "api": "Scripts", "chat": "Chat",
		},
		topupMethods: []string{"card", "card", "crypto"},
		customRules: []source.RedactionRule{
			{Kind: "custom", Action: "mask", Label: "Customer codes", Pattern: `NW-CUST-\d{6}`},
			{Kind: "custom", Action: "block", Label: "Project codename", Pattern: `Project Aurora`},
		},
		people: []person{
			{"Ava Thompson", "ava.thompson"}, {"Liam Chen", "liam.chen"}, {"Maya Patel", "maya.patel"},
			{"Noah Williams", "noah.williams"}, {"Sofia Garcia", "sofia.garcia"}, {"Ethan Brooks", "ethan.brooks"},
			{"Isla Novak", "isla.novak"}, {"Lucas Moreau", "lucas.moreau"}, {"Chloe Kim", "chloe.kim"},
			{"Mason Reed", "mason.reed"}, {"Zoe Fischer", "zoe.fischer"}, {"Leo Rossi", "leo.rossi"},
			{"Harper Lin", "harper.lin"}, {"Owen Murphy", "owen.murphy"}, {"Aria Shah", "aria.shah"},
			{"Caleb Wright", "caleb.wright"}, {"Nora Jensen", "nora.jensen"}, {"Elijah Park", "elijah.park"},
			{"Lily Adams", "lily.adams"}, {"Julian Silva", "julian.silva"}, {"Grace Okafor", "grace.okafor"},
			{"Henry Walsh", "henry.walsh"}, {"Mila Ivanova", "mila.ivanova"}, {"Samuel Ortiz", "samuel.ortiz"},
			{"Ella Bennett", "ella.bennett"}, {"Daniel Kowalski", "daniel.kowalski"}, {"Ruby Nakamura", "ruby.nakamura"},
			{"Jack Sullivan", "jack.sullivan"}, {"Hazel Duarte", "hazel.duarte"}, {"Theo Becker", "theo.becker"},
			{"Ivy Collins", "ivy.collins"}, {"Adrian Lopez", "adrian.lopez"}, {"Stella Grant", "stella.grant"},
			{"Felix Wagner", "felix.wagner"}, {"Luna Ahmed", "luna.ahmed"}, {"Miles Foster", "miles.foster"},
			{"Clara Dubois", "clara.dubois"}, {"Ezra Hughes", "ezra.hughes"}, {"Violet Tanaka", "violet.tanaka"},
			{"Oscar Lindqvist", "oscar.lindqvist"}, {"Naomi Clarke", "naomi.clarke"}, {"Hugo Martins", "hugo.martins"},
			{"Alice Brennan", "alice.brennan"}, {"Rafael Costa", "rafael.costa"}, {"June Harper", "june.harper"},
			{"Simon Weiss", "simon.weiss"}, {"Elena Petrova", "elena.petrova"}, {"Arthur Quinn", "arthur.quinn"},
		},
	},
	"zh-CN": {
		lang:    "zh-CN",
		company: "北风科技",
		deptNames: map[string]string{
			"dep_eng": "研发部", "dep_product": "产品部", "dep_design": "设计部",
			"dep_data": "数据部", "dep_marketing": "市场部", "dep_success": "客户成功部",
		},
		directory: "feishu",
		notify:    "feishu",
		keyNames: map[string]string{
			"claude-code": "Claude Code", "codex": "Codex", "cursor": "Cursor",
			"cherry-studio": "Cherry Studio", "api": "内部脚本", "chat": "日常对话",
		},
		topupMethods: []string{"alipay", "wechat", "card"},
		customRules: []source.RedactionRule{
			{Kind: "custom", Action: "mask", Label: "客户编号", Pattern: `NW-CUST-\d{6}`},
			{Kind: "custom", Action: "block", Label: "项目代号", Pattern: `极光计划`},
		},
		people: []person{
			{"陈思远", "siyuan.chen"}, {"林晓雯", "xiaowen.lin"}, {"王浩然", "haoran.wang"},
			{"刘佳琪", "jiaqi.liu"}, {"赵子轩", "zixuan.zhao"}, {"黄雨桐", "yutong.huang"},
			{"周明哲", "mingzhe.zhou"}, {"吴欣怡", "xinyi.wu"}, {"徐志强", "zhiqiang.xu"},
			{"孙语嫣", "yuyan.sun"}, {"胡俊杰", "junjie.hu"}, {"朱梦洁", "mengjie.zhu"},
			{"高宇航", "yuhang.gao"}, {"何静怡", "jingyi.he"}, {"郭文博", "wenbo.guo"},
			{"马诗涵", "shihan.ma"}, {"罗嘉豪", "jiahao.luo"}, {"梁思琪", "siqi.liang"},
			{"宋天佑", "tianyou.song"}, {"郑可馨", "kexin.zheng"}, {"谢承泽", "chengze.xie"},
			{"韩雪莹", "xueying.han"}, {"唐一凡", "yifan.tang"}, {"冯若曦", "ruoxi.feng"},
			{"于博文", "bowen.yu"}, {"董佳怡", "jiayi.dong"}, {"萧景行", "jingxing.xiao"},
			{"程雨萱", "yuxuan.cheng"}, {"曹子墨", "zimo.cao"}, {"袁梓涵", "zihan.yuan"},
			{"邓立恒", "liheng.deng"}, {"许安然", "anran.xu"}, {"傅星辰", "xingchen.fu"},
			{"沈清禾", "qinghe.shen"}, {"曾凯文", "kaiwen.zeng"}, {"彭书瑶", "shuyao.peng"},
			{"吕晨阳", "chenyang.lv"}, {"苏沐晴", "muqing.su"}, {"卢嘉树", "jiashu.lu"},
			{"蒋亦舒", "yishu.jiang"}, {"蔡明远", "mingyuan.cai"}, {"贾若琳", "ruolin.jia"},
			{"丁浩宇", "haoyu.ding"}, {"魏梓萱", "zixuan.wei"}, {"薛泽宇", "zeyu.xue"},
			{"叶知秋", "zhiqiu.ye"}, {"阎子健", "zijian.yan"}, {"潘安琪", "anqi.pan"},
		},
	},
}

// Builtin redaction kinds and their default action, in display order.
var builtinRedaction = []source.RedactionRule{
	{Kind: "api_key", Action: "mask", Builtin: true},
	{Kind: "private_key", Action: "block", Builtin: true},
	{Kind: "jwt", Action: "mask", Builtin: true},
	{Kind: "password", Action: "mask", Builtin: true},
	{Kind: "connection_string", Action: "mask", Builtin: true},
	{Kind: "email", Action: "mask", Builtin: true},
	{Kind: "phone", Action: "mask", Builtin: true},
	{Kind: "id_number", Action: "mask", Builtin: true},
	{Kind: "bank_card", Action: "mask", Builtin: true},
}

// Masked previews per kind. None of them is a usable value.
var redactionPreviews = map[string][]string{
	"api_key": {
		"sk-ant-api03-…k9Qe", "sk-proj-…Y8mQ", "AKIA…7XQ2", "ghp_…Fh2a",
		"LTAI…w3Rk", "AIza…0dLs", "xoxb-…9mZq",
	},
	"private_key":       {"-----BEGIN OPENSSH PRIVATE KEY-----…", "-----BEGIN RSA PRIVATE KEY-----…"},
	"jwt":               {"eyJhbGciOiJIUzI1…"},
	"password":          {"DB_PASSWORD=••••••", "REDIS_PASSWORD=••••••", "password: ••••••"},
	"connection_string": {"postgres://app:••••@db.internal…", "mongodb+srv://svc:••••@cluster0…"},
	"email":             {"j•••@acme.example", "m•••@globex.example", "s•••@initech.example"},
	"phone":             {"138••••5521", "+1 415•••0199"},
	"id_number":         {"1101••••••••1234"},
	"bank_card":         {"6222 •••• •••• 4821"},
	"custom":            {"NW-CUST-••••12"},
}

// Relative frequency of each kind in demo redaction events.
var redactionWeights = []struct {
	kind   string
	weight float64
}{
	{"api_key", 0.42}, {"email", 0.18}, {"password", 0.11}, {"connection_string", 0.08},
	{"jwt", 0.07}, {"private_key", 0.04}, {"phone", 0.04}, {"custom", 0.03},
	{"id_number", 0.02}, {"bank_card", 0.01},
}
