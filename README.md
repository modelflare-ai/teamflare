<div align="center">

<a href="https://teamflare.dev">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="landing/public/logo-dark.svg">
    <img src="landing/public/logo.svg" width="96" height="96" alt="Teamflare logo">
  </picture>
</a>

# Teamflare

**The open-source AI admin console for companies.**

Give every employee Claude, GPT, Gemini and more, each with their own key.<br>
Set department budgets, sign people in with the company account, and mask API keys and passwords before they reach a model.

[Live demo](https://teamflare.dev/guest/) · [Website](https://teamflare.dev) · [Hosted console](https://teamflare.dev/console/) · [Self-host](#-run-it-yourself) · [简体中文](README.zh-CN.md) · [Issues](https://github.com/modelflare-ai/teamflare/issues)

[![Live demo](https://img.shields.io/badge/demo-live-ff5a2b)](https://teamflare.dev/guest/)
[![CI](https://github.com/modelflare-ai/teamflare/actions/workflows/ci.yml/badge.svg)](https://github.com/modelflare-ai/teamflare/actions/workflows/ci.yml)
[![GitHub stars](https://img.shields.io/github/stars/modelflare-ai/teamflare?style=flat&color=ff5a2b)](https://github.com/modelflare-ai/teamflare/stargazers)
[![License](https://img.shields.io/badge/license-Apache--2.0%20%2B%20attribution-blue)](LICENSE)
[![Go](https://img.shields.io/github/go-mod/go-version/modelflare-ai/teamflare)](go.mod)
[![Docker](https://img.shields.io/badge/deploy-Docker-2496ed?logo=docker&logoColor=white)](#-run-it-yourself)
[![Modelflare](https://img.shields.io/badge/models%20by-Modelflare-ff5a2b)](https://modelflare.dev)

<a href="https://teamflare.dev/guest/">
  <img src="landing/public/og.png" width="820" alt="Teamflare: give your whole company AI and keep it under control">
</a>

<sub>The demo is a fictional 48-person company with 9 months of spend. Switch between the admin and employee views; nothing you change is saved. No sign-up.</sub>

</div>

---

Your engineers use Claude Code, Codex and Cursor. Sales wants ChatGPT, support wants a bot. Soon there are shared keys in Slack, a bill no one can explain, and production passwords pasted into prompts.

Teamflare is where admins take that back: **a key for every person, a budget for every department, sign-in with your company account, and secrets masked before any model sees them.** It is not a gateway. Employees' requests go straight to [Modelflare](https://modelflare.dev), which serves Claude, GPT, Gemini, DeepSeek, Kimi and more on one balance, so Teamflare never sees a prompt.

[Features](#-what-you-get) · [How it works](#-how-it-works) · [Get started](#-get-started) · [Self-host](#-run-it-yourself) · [Plugins](#-plugins) · [Compare](#-how-it-compares) · [Roadmap](#-roadmap)

> [!NOTE]
> **Private preview.** The [live demo](https://teamflare.dev/guest/) and the source are open to everyone. The hosted console and connecting your own company are open to preview customers for now; watch or star this repository to hear when they open to all.

> ⭐ If Teamflare is useful to your team, a star helps other admins find it.

## ✨ What you get

### 🔑 A key for every person

Every request traces back to someone. Keys are made, limited and revoked per person; disable a person and all of their keys stop. Employees see their own keys, budget and how to set up each tool.

### 💰 Budgets that stop spend

Monthly limits per department and per person, with an email at 80% and a hard stop at 100%. Low balance, departments near their limit and people who used up theirs are all alerted.

### 📊 Usage you can bill back

Spend by department, person, model or day, exported as CSV. Moving from New API, sub2api or another platform? Import its usage history and the reports continue where it left off; the raw logs are summed in your browser and never uploaded.

### 🏢 Company sign-in and directory sync

Sign in with **Okta, Microsoft Entra ID, Google Workspace, Feishu, Lark, WeCom, DingTalk, SAML 2.0 or any OIDC provider**. New hires get access and leavers lose it automatically: Okta, Entra ID and any SCIM 2.0 directory push changes; Google Workspace, Feishu, Lark, WeCom, DingTalk and LDAP / AD are read every hour.

### 🛡️ Secret masking, under admin control

API keys, passwords, connection strings and personal data are replaced with placeholders before the model sees them and restored in the reply, including streamed text and tool calls. The real values live in memory for that one request and are written nowhere. Admins turn it on or off for the whole company.

### 🔔 Alerts where your team works

Budget, balance, blocked-request and directory alerts go to email, a signed webhook, Slack, Teams, Feishu, Lark, WeCom or DingTalk.

### 🧾 Logs without content, and a full audit trail

Request logs keep who, which model, tokens and cost, never the prompt. Every admin change is in the audit log.

### 🔗 Already running New API or sub2api?

Connect it in Settings and make, limit and revoke people's keys on it from the same console; its usage joins the reports. Modelflare stays the default for every new key.

## 🧭 How it works

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/diagrams/how-it-works-dark.svg">
  <img src="docs/assets/diagrams/how-it-works-light.svg" alt="The company directory signs people in to the Teamflare console, which admins use to manage Modelflare through its Admin API. Employees call Modelflare directly with their own key, and Modelflare calls the model providers.">
</picture>

| What | Where it lives |
| --- | --- |
| Members, departments, keys, budgets, usage, billing, audit log | Modelflare, through its Enterprise Admin API |
| The connection to Modelflare, sign-in and directory settings, alert channels, New API / sub2api credentials | The console's data directory, encrypted with your secret key |
| Prompts and replies | Never reach Teamflare. Masked at Modelflare before the model; real values kept only in memory for that request |

Directory sync and alerts are pulled by the console on a schedule (hourly sync, alert checks every 5 minutes), so a self-hosted console behind your firewall still gets them. Only SCIM push needs your directory to reach the console.

## ⚡ Get started

**Hosted, no server.** Nothing to install or upgrade. (In private preview; see the note above.)

1. [Create an enterprise on Modelflare](https://modelflare.dev/enterprise-partnership). You are its owner.
2. Open [teamflare.dev/console](https://teamflare.dev/console/) and sign in with your Modelflare account. The **Enterprise console** on modelflare.dev is the same console.
3. Invite colleagues, set department budgets, and hand out keys. Each person uses their own key in Claude Code, Codex, Cursor, Cherry Studio or any OpenAI- or Anthropic-compatible app.

**On your own server.** Same code, one Docker image, no database. See below.

## 🐳 Run it yourself

<a id="run-it"></a>

```sh
git clone https://github.com/modelflare-ai/teamflare.git
cd teamflare
docker compose -f deploy/docker-compose.yml up -d --build
```

The console listens on `127.0.0.1:8080`. Put your HTTPS reverse proxy in front of it. Until you connect a company it shows the demo workspace, where nothing you change is saved.

To connect your company, open the console and click **Connect Modelflare**. The console shows a code; an owner or admin approves it on modelflare.dev (or creates the company there first). The console stores its access, encrypted, in the data directory. After that everyone in the company signs in with their Modelflare account, or with the company sign-in the owner sets up under **Integrations**: owners and admins get the whole console, employees their own keys and usage.

> [!IMPORTANT]
> Connect right after you deploy, before you share the address: until it is connected, whoever approves a code first binds the console to their company.

| Variable | Default | Meaning |
| --- | --- | --- |
| `TEAMFLARE_ADDR` | `:8080` | Listen address |
| `TEAMFLARE_PUBLIC_URL` | from the request | The https address people open; sign-in returns there |
| `TEAMFLARE_INSTANCE_NAME` | `Teamflare` | Name shown when the connection is approved |
| `TEAMFLARE_DATA_DIR` | `data` (`/data` in Docker) | Where the encrypted connection, integration settings and the secret key live |
| `TEAMFLARE_SECRET_KEY` | generated on first start | At least 32 characters; encrypts the connection and signs sessions |
| `TEAMFLARE_MODELFLARE_URL` | `https://modelflare.dev` | The Modelflare to connect to |
| `TEAMFLARE_DEMO_ONLY` | `false` | `true` for a public demo that must never be connected |
| `TEAMFLARE_HOSTED` | `false` | Modelflare's own deployment, not for self-hosting: every Modelflare enterprise's console at `/console` and, through the Modelflare gateway, at modelflare.dev `/org`, with the demo at `/guest`. Needs the hosted key Modelflare issues (`TEAMFLARE_HOSTED_KEY`), a "Sign in with Modelflare" client (`TEAMFLARE_OIDC_CLIENT_ID`, `TEAMFLARE_OIDC_CLIENT_SECRET`) and an https `TEAMFLARE_PUBLIC_URL`; refuses webhook, metadata and directory addresses on private networks |

Back up the data directory: it holds the secret key, and without it the stored connection and settings cannot be read.

## 🔌 Plugins

The built-in pages are plugins too, on the same interface yours will use. A plugin is a folder of source code under `plugins/<id>/`: a Go package for the API and a React module for the pages.

```go
// plugins/usage-insights/server/plugin.go
func (Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: "usage-insights", Version: "0.2.0", Category: "insights"}
}

func (Plugin) Register(r plugin.Router) {
	r.Get("summary", summary) // served at /api/v1/plugins/usage-insights/summary
}
```

```tsx
// plugins/usage-insights/web/index.tsx
const plugin: WebPlugin = {
  id: 'usage-insights',
  nav: [{ to: '/insights/usage', label: 'plugins.usage-insights.nav', icon: Users, section: 'insights' }],
  routes: [{ path: 'insights/usage', element: <UsageInsightsPage /> }],
  locales: { en, 'zh-CN': zh },
}
```

Install it by adding one line to `cmd/teamflare/main.go` and one to `web/src/plugins/registry.ts`, then rebuild. Write routes are refused in the demo workspace automatically.

| Plugin | What it does | |
| --- | --- | --- |
| **AI adoption** | Weekly active people, uptake by department and tool, idle seats, what AI is used for. Reads usage records, never prompts | Included, free |
| **Cost advisor** | Cache rebuilds from coming back to long chats, small requests on flagship models, idle keys, priced from your own requests | Included, free |

Plugins are off until an admin turns them on, in the first-run guide or under **Plugins**.

## 🆚 How it compares

Teamflare is not a gateway. If you want to run your own proxy across your own provider accounts, LiteLLM and New API are good at that.

| | **Teamflare** | **LiteLLM Proxy** | **New API** |
| --- | --- | --- | --- |
| What it is | Admin console for people, budgets and policies | Self-hosted LLM gateway | Self-hosted LLM gateway |
| Requests pass through your server | No, straight to Modelflare | Yes | Yes |
| Provider accounts to open and top up | One Modelflare balance | One per provider | One per provider |
| Budgets | Per department and per person | Per team, user and key | Quota per user and group |
| Company sign-in | Okta, Entra ID, Google, Feishu, Lark, WeCom, DingTalk, SAML, OIDC; free | Free up to 5 users, then an Enterprise license | OAuth / OIDC |
| Directory sync (joiners and leavers) | SCIM 2.0, LDAP / AD and platform directories; free | SCIM with an Enterprise license | Not listed |
| Secrets masked before the model | Built in, restored in replies | PII through a Presidio service you run; secret redaction is Enterprise | Not listed |
| Bring any provider | No: Modelflare, plus your own New API or sub2api | Yes | Yes |
| License | Apache-2.0 + attribution | MIT; Enterprise features under a commercial license | AGPLv3 |

<sub>Compared from each project's public documentation in December 2026. Spotted something out of date? <a href="https://github.com/modelflare-ai/teamflare/issues">Open an issue</a>.</sub>

## 🚧 Roadmap

- [x] Per-person keys, department and personal budgets, usage reports and CSV export
- [x] Company sign-in (Okta, Entra ID, Google Workspace, Feishu, Lark, WeCom, DingTalk, SAML, OIDC) and directory sync (SCIM 2.0, LDAP / AD)
- [x] Secret masking with restore in replies, streams and tool calls
- [x] Alerts to email, webhooks and team chat
- [x] New API and sub2api as optional channels, usage history import
- [x] Plugins: AI adoption, Cost advisor
- [ ] One-command tool setup: Claude Code, Codex, Cursor and Cherry Studio with the right key and models
- [ ] Chat bots: ask AI inside Feishu, WeCom, DingTalk, Slack or Teams, counted against each person's budget
- [ ] Anomaly guard: freeze a key on sudden spend spikes or unfamiliar IPs, and tell an admin
- [ ] Company AI assistant: a private chat app for everyone, signed in with the company account

## 💻 Develop

Requirements: Go 1.26+, Bun 1.3+.

```sh
cd web && bun install && bun run dev   # web app on :5173, proxies /api to :8080
go run ./cmd/teamflare                 # API on :8080
```

To build the single binary, build the web app and copy it next to the embed:

```sh
(cd web && bun run build)
cp -r web/dist/. internal/webassets/dist/
go build -o bin/teamflare ./cmd/teamflare
```

```text
cmd/teamflare/   entry point: one binary serves the web app and the API
internal/        data sources (Modelflare + demo), HTTP API, sign-in and directory connectors,
                 SCIM server, New API / sub2api channels, plugin registry, embedded web assets
web/             React console (Vite, React Router, TanStack Query, Tailwind)
plugins/<id>/    plugins: server/ is a Go package, web/ is a React module with locales/
landing/         teamflare.dev (Astro)
deploy/          Dockerfile and docker-compose
```

All user-facing text goes through i18n, English and Simplified Chinese kept in sync (`node web/scripts/check-i18n.mjs`).

## 🤝 Contributing

Issues and pull requests are welcome; see [CONTRIBUTING.md](CONTRIBUTING.md). This repository is published from the Modelflare monorepo, so merged changes are applied there by hand and come back with the next release, credited to you.

## 🔒 Security

Please report vulnerabilities privately, not in a public issue. See [SECURITY.md](SECURITY.md).

## 📄 License

A modified Apache-2.0 license ([LICENSE](LICENSE)). It adds one condition: any console you run or ship, modified or not, keeps the notice `Powered by Teamflare · Modelflare` visible, with its links to this repository and to modelflare.dev. Everything else follows Apache-2.0, including commercial use and private changes. To remove the notice, contact business@modelflare.dev about a commercial license.

## 🔗 Related

- [Modelflare](https://modelflare.dev): Claude, GPT, Gemini, DeepSeek, Kimi and more through one key and one balance
- [AnyModelBot](https://github.com/modelflare-ai/AnyModelBot): open-source, local-first AI bots on any model, in the app, WeChat or Feishu
