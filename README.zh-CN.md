<div align="center">

<a href="https://teamflare.dev/zh/">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="landing/public/logo-dark.svg">
    <img src="landing/public/logo.svg" width="96" height="96" alt="Teamflare 标志">
  </picture>
</a>

# Teamflare

**开源的企业 AI 管理后台。**

给每位员工开通 Claude、GPT、Gemini 等模型，每人一个 Key。<br>
按部门设预算，用公司账号登录，API Key 和密码在到达模型之前就被脱敏。

[在线体验](https://teamflare.dev/guest/?lang=zh-CN) · [官网](https://teamflare.dev/zh/) · [托管版控制台](https://teamflare.dev/console/) · [自己部署](#-部署在自己的服务器) · [English](README.md) · [问题反馈](https://github.com/modelflare-ai/teamflare/issues)

[![在线体验](https://img.shields.io/badge/demo-live-ff5a2b)](https://teamflare.dev/guest/?lang=zh-CN)
[![CI](https://github.com/modelflare-ai/teamflare/actions/workflows/ci.yml/badge.svg)](https://github.com/modelflare-ai/teamflare/actions/workflows/ci.yml)
[![GitHub stars](https://img.shields.io/github/stars/modelflare-ai/teamflare?style=flat&color=ff5a2b)](https://github.com/modelflare-ai/teamflare/stargazers)
[![License](https://img.shields.io/badge/license-Apache--2.0%20%2B%20attribution-blue)](LICENSE)
[![Go](https://img.shields.io/github/go-mod/go-version/modelflare-ai/teamflare)](go.mod)
[![Docker](https://img.shields.io/badge/deploy-Docker-2496ed?logo=docker&logoColor=white)](#-部署在自己的服务器)
[![Modelflare](https://img.shields.io/badge/models%20by-Modelflare-ff5a2b)](https://modelflare.dev)

<a href="https://teamflare.dev/guest/?lang=zh-CN">
  <img src="landing/public/og-zh.png" width="820" alt="Teamflare：让全公司都用上 AI，同时管得住">
</a>

<sub>演示是一家虚构的 48 人公司，带着约 9 个月的花费数据。可以切换管理员和员工两种视角，改动不会保存，无需注册。</sub>

</div>

---

工程师在用 Claude Code、Codex、Cursor，销售想要 ChatGPT，客服想要机器人。很快，群里传着共用的 Key，账单说不清是谁花的，生产环境的密码被直接贴进了对话框。

Teamflare 让管理员把这些收回来：**每人一个 Key，每个部门一份预算，用公司账号登录，敏感信息在任何模型看到之前就被脱敏。** 它不是网关。员工的请求直接发往 [Modelflare](https://modelflare.dev)，Claude、GPT、Gemini、DeepSeek、Kimi 等模型共用一个余额，Teamflare 看不到任何一条请求内容。

[功能](#-功能) · [工作原理](#-工作原理) · [开始使用](#-开始使用) · [自己部署](#-部署在自己的服务器) · [插件](#-插件) · [对比](#-和网关类项目的区别) · [路线图](#-路线图)

> [!NOTE]
> **内测中。** [在线演示](https://teamflare.dev/guest/?lang=zh-CN)和源码对所有人开放；托管版控制台和连接你们自己的公司目前只对内测客户开放。Watch 或 Star 本仓库，全面开放时第一时间知道。

> ⭐ 如果 Teamflare 对你们团队有用，点个 Star，能帮更多管理员找到它。

## ✨ 功能

### 🔑 每人一个 Key

每一次请求都能追溯到具体的人。Key 按人创建、限额、吊销；停用一个人，其名下所有 Key 立即失效。员工能看到自己的 Key、预算和各个工具的配置方法。

### 💰 管得住的预算

按部门、按人设月度额度，用到 80% 邮件提醒，用满即停。余额不足、部门快到上限、个人预算用完，都会通知。

### 📊 能直接分摊的用量

按部门、成员、模型、日期看花费，导出 CSV。从 New API、sub2api 或其他平台迁移过来的，可以导入旧平台的历史用量，报表趋势接着往下走；原始日志在浏览器里汇总，不会上传。

### 🏢 公司账号登录和通讯录同步

用 **飞书、Lark、企业微信、钉钉、Okta、Microsoft Entra ID、Google Workspace、SAML 2.0 或任意 OIDC** 登录。入职自动开通、离职自动停用：Okta、Entra ID 和任何 SCIM 2.0 目录实时推送变化；Google Workspace、飞书、Lark、企业微信、钉钉和 LDAP / AD 每小时读取一次。

### 🛡️ 敏感信息脱敏，由管理员管控

API Key、密码、连接串和个人信息在模型看到之前被替换成占位符，回复里再还原，流式输出和工具调用参数也一样。真实值只在这次请求期间留在内存里，不会写到任何地方。管理员为全公司开启或关闭。

### 🔔 通知发到团队常用的地方

预算、余额、请求被拦截和通讯录同步的提醒，可以发到邮件、带签名的 Webhook、Slack、Teams、飞书、Lark、企业微信或钉钉。

### 🧾 只记元数据的请求日志和完整的操作审计

请求日志只记谁、哪个模型、多少 Token、花了多少，不记请求内容。管理员的每一次改动都进审计日志。

### 🔗 已经在用 New API 或 sub2api？

在设置页接进来，就能在同一个控制台里给成员建 Key、设限额、吊销，用量并入报表。新建 Key 默认仍是 Modelflare。

## 🧭 工作原理

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/diagrams/how-it-works-zh-dark.svg">
  <img src="docs/assets/diagrams/how-it-works-zh-light.svg" alt="公司通讯录为 Teamflare 控制台提供登录和同步，管理员通过控制台经 Admin API 管理 Modelflare；员工用自己的 Key 直接请求 Modelflare，再由 Modelflare 调用各家模型。">
</picture>

| 数据 | 存在哪里 |
| --- | --- |
| 成员、部门、Key、预算、用量、账单、审计日志 | Modelflare，通过它的企业 Admin API 读写 |
| 与 Modelflare 的连接、登录和通讯录配置、通知渠道、New API / sub2api 凭据 | 控制台的数据目录，用你们的密钥加密 |
| 请求和回复内容 | 不经过 Teamflare。在 Modelflare 交给模型之前脱敏，真实值只在这次请求期间留在内存里 |

通讯录同步和告警由控制台定时拉取（每小时同步、每 5 分钟查一次告警），部署在防火墙后面的控制台也能正常收到。只有 SCIM 推送需要你们的目录能访问到控制台。

## ⚡ 开始使用

**托管版，不用服务器。** 不用安装，不用运维，升级由我们负责。（内测中，见上方说明。）

1. [在 Modelflare 创建企业](https://modelflare.dev/enterprise-partnership)，你就是企业主。
2. 打开 [teamflare.dev/console](https://teamflare.dev/console/)，用 Modelflare 账号登录。在 modelflare.dev 点「企业控制台」也是同一个控制台。
3. 邀请同事、设好部门预算、发 Key。每个人在 Claude Code、Codex、Cursor、Cherry Studio，或任何支持 OpenAI / Anthropic 兼容接口的应用里用自己的 Key。

**部署在自己的服务器。** 同一套代码，一个 Docker 镜像，不用另外跑数据库。见下一节。

## 🐳 部署在自己的服务器

<a id="部署"></a>

```sh
git clone https://github.com/modelflare-ai/teamflare.git
cd teamflare
docker compose -f deploy/docker-compose.yml up -d --build
```

控制台监听 `127.0.0.1:8080`，请在前面放 HTTPS 反向代理。连接公司之前显示演示工作区，在里面的改动不会保存。

连接公司：打开控制台，点「连接 Modelflare」。控制台会给出一个连接码，企业主或管理员在 modelflare.dev 上批准（还没有企业的可以当场创建）。控制台把访问凭据加密存进数据目录。之后公司里每个人都可以用 Modelflare 账号、或企业主在「集成」里配置的公司账号登录：企业主和管理员看到完整控制台，员工看到自己的 Key 和用量。

> [!IMPORTANT]
> 部署完马上连接，连好之前别把地址发出去：未连接时谁先批准连接码，控制台就绑定到谁的企业。

| 环境变量 | 默认值 | 说明 |
| --- | --- | --- |
| `TEAMFLARE_ADDR` | `:8080` | 监听地址 |
| `TEAMFLARE_PUBLIC_URL` | 按请求推断 | 大家访问控制台用的 https 地址，登录后跳回这里 |
| `TEAMFLARE_INSTANCE_NAME` | `Teamflare` | 批准连接时显示的名字 |
| `TEAMFLARE_DATA_DIR` | `data`（Docker 里是 `/data`） | 加密的连接信息、集成设置和密钥存放位置 |
| `TEAMFLARE_SECRET_KEY` | 首次启动时生成 | 至少 32 个字符，用来加密连接信息、签发登录会话 |
| `TEAMFLARE_MODELFLARE_URL` | `https://modelflare.dev` | 要连接的 Modelflare |
| `TEAMFLARE_DEMO_ONLY` | `false` | 设成 `true` 用于永远不连接的公开演示 |
| `TEAMFLARE_HOSTED` | `false` | Modelflare 自己的部署，不用于自部署：所有 Modelflare 企业的控制台，在 `/console`，并经 Modelflare 网关出现在 modelflare.dev 的 `/org`；演示在 `/guest`。需要 Modelflare 发的托管密钥（`TEAMFLARE_HOSTED_KEY`）、一个「使用 Modelflare 登录」客户端（`TEAMFLARE_OIDC_CLIENT_ID`、`TEAMFLARE_OIDC_CLIENT_SECRET`）和 https 的 `TEAMFLARE_PUBLIC_URL`；拒绝指向内网的 Webhook、元数据和通讯录地址 |

请备份数据目录：密钥存在里面，丢了它，已保存的连接和设置就读不出来了。

## 🔌 插件

内置页面本身也是插件，用的就是你们写插件时用的同一套接口。插件是 `plugins/<id>/` 下的一个源码目录：接口部分是一个 Go 包，页面部分是一个 React 模块。

```go
// plugins/usage-insights/server/plugin.go
func (Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: "usage-insights", Version: "0.2.0", Category: "insights"}
}

func (Plugin) Register(r plugin.Router) {
	r.Get("summary", summary) // 对外地址是 /api/v1/plugins/usage-insights/summary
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

安装：在 `cmd/teamflare/main.go` 和 `web/src/plugins/registry.ts` 各加一行，重新构建即可。演示工作区里，插件的写接口会被自动拒绝。

| 插件 | 做什么 | |
| --- | --- | --- |
| **AI 采用情况** | 每周活跃人数、各部门和各工具的采用情况、闲置席位、AI 被用来做什么。只看用量记录，不读请求内容 | 已内置，免费 |
| **成本优化顾问** | 离开太久又回到长对话导致的缓存重建、旗舰模型处理的小请求、闲置的 Key，按你们自己的实际请求算出能省多少 | 已内置，免费 |

插件默认关闭，管理员在新手引导或「插件」页里自己打开。

## 🆚 和网关类项目的区别

Teamflare 不是网关。如果你们想自己运行代理、接自己开的各家模型账号，LiteLLM 和 New API 在这件事上做得很好。

| | **Teamflare** | **LiteLLM Proxy** | **New API** |
| --- | --- | --- | --- |
| 定位 | 管人员、预算和策略的管理后台 | 自部署的大模型网关 | 自部署的大模型网关 |
| 请求经过你们的服务器 | 不经过，直接发往 Modelflare | 经过 | 经过 |
| 要开通、充值的模型账号 | 一个 Modelflare 余额 | 每家厂商各一个 | 每家厂商各一个 |
| 预算 | 按部门、按人 | 按团队、用户、Key | 按用户和分组的额度 |
| 公司账号登录 | 飞书、Lark、企业微信、钉钉、Okta、Entra ID、Google、SAML、OIDC，免费 | 5 人以内免费，超过需要企业版授权 | OAuth / OIDC |
| 通讯录同步（入职开通、离职停用） | SCIM 2.0、LDAP / AD 和各平台通讯录，免费 | SCIM 需要企业版授权 | 未列出 |
| 敏感信息在到达模型前脱敏 | 内置，回复里还原 | 个人信息需自己部署 Presidio 服务；密钥脱敏是企业版功能 | 未列出 |
| 接任意模型厂商 | 不能：只走 Modelflare，外加你们自建的 New API 或 sub2api | 能 | 能 |
| 协议 | Apache-2.0 + 署名条款 | MIT；企业版功能另有商业授权 | AGPLv3 |

<sub>依据各项目 2026 年 12 月的公开文档整理。发现过时或不准确的地方，欢迎<a href="https://github.com/modelflare-ai/teamflare/issues">提 Issue</a>。</sub>

## 🚧 路线图

- [x] 每人一个 Key、部门和个人预算、用量报表和 CSV 导出
- [x] 公司账号登录（飞书、Lark、企业微信、钉钉、Okta、Entra ID、Google Workspace、SAML、OIDC）和通讯录同步（SCIM 2.0、LDAP / AD）
- [x] 敏感信息脱敏，回复、流式输出和工具调用里还原
- [x] 通知发到邮件、Webhook 和团队聊天工具
- [x] New API、sub2api 作为可选的自建渠道，历史用量导入
- [x] 插件：AI 采用情况、成本优化顾问
- [ ] 一键配置工具：一条命令配好 Claude Code、Codex、Cursor、Cherry Studio 的 Key 和模型
- [ ] 聊天机器人：在飞书、企业微信、钉钉、Slack、Teams 里直接问 AI，计入每个人的预算
- [ ] 异常防护：花费突增或出现陌生 IP 时冻结 Key，并通知管理员
- [ ] 企业 AI 助手：给全员用的私有对话应用，用公司账号登录

## 💻 开发

需要 Go 1.26+、Bun 1.3+。

```sh
cd web && bun install && bun run dev   # 前端在 :5173，/api 代理到 :8080
go run ./cmd/teamflare                 # 接口在 :8080
```

构建单个二进制：先构建前端，再复制到内嵌目录：

```sh
(cd web && bun run build)
cp -r web/dist/. internal/webassets/dist/
go build -o bin/teamflare ./cmd/teamflare
```

```text
cmd/teamflare/   入口：一个二进制同时提供前端和接口
internal/        数据源（Modelflare 和演示）、HTTP 接口、各家登录与通讯录连接器、
                 SCIM 服务端、New API / sub2api 渠道、插件注册表、内嵌前端产物
web/             React 控制台（Vite、React Router、TanStack Query、Tailwind）
plugins/<id>/    插件：server/ 是 Go 包，web/ 是带 locales/ 的 React 模块
landing/         teamflare.dev 官网（Astro）
deploy/          Dockerfile 和 docker-compose
```

所有界面文字都走 i18n，英文和简体中文必须同步（`node web/scripts/check-i18n.mjs`）。

## 🤝 参与贡献

欢迎提 Issue 和 Pull Request，见 [CONTRIBUTING.md](CONTRIBUTING.md)。本仓库从 Modelflare 的主仓库发布，合并的改动会由我们手动移入主仓库，随下一次发布回到这里，并保留你的署名。

## 🔒 安全

发现安全漏洞请私下报告，不要公开提 Issue，见 [SECURITY.md](SECURITY.md)。

## 📄 开源协议

基于 Apache-2.0 的修改版协议（[LICENSE](LICENSE)），只多一条：任何你们运行或分发的控制台，无论是否修改过，都要保留可见的 `Powered by Teamflare · Modelflare` 署名，以及它指向本仓库和 modelflare.dev 的链接。其余一律按 Apache-2.0，包括商用和私有修改。如需去掉署名，请联系 business@modelflare.dev 商谈商业授权。

## 🔗 相关项目

- [Modelflare](https://modelflare.dev/zh)：一个 Key、一个余额，用上 Claude、GPT、Gemini、DeepSeek、Kimi 等模型
- [AnyModelBot](https://github.com/modelflare-ai/AnyModelBot)：开源、本地优先的 AI 机器人，接任意模型，在 App、微信或飞书里用
