# Security Policy · 安全策略

[English](#english) | [简体中文](#简体中文)

## English

### Reporting a vulnerability

Please **do not** open a public issue, discussion or pull request for a security problem.

Report it privately in one of these ways:

1. **GitHub private vulnerability reporting (preferred):** the repository's **Security** tab → **Report a vulnerability**.
2. **Email:** [support@modelflare.dev](mailto:support@modelflare.dev), with "Teamflare security" in the subject line.

Please include:

- Where you found it: the hosted console (teamflare.dev/console or modelflare.dev/org), a self-hosted console (with the image tag or commit), or the demo
- What the problem is and what an attacker could do with it
- Steps to reproduce or a proof of concept
- Any logs that help, with keys, tokens, passwords and personal data removed

Only test against the demo, your own self-hosted console or your own company. Do not access other companies' data, and stop as soon as you have shown the problem.

### What happens next

1. We confirm we have received your report.
2. We investigate and keep you updated on our assessment.
3. We agree with you on a fix and a disclosure timeline, then ship the fix to the hosted console and this repository.
4. With your permission, we credit you in the release notes.

### Supported versions

Security fixes go into the latest commit on `main` and the hosted console. Please check that the problem still exists on `main` before reporting.

### Scope

In scope: the Teamflare console in this repository (server, web app, plugins, Docker image built from it), the hosted console at teamflare.dev/console and modelflare.dev/org, and the teamflare.dev website.

Out of scope here: Modelflare's own services, including its API, gateway, billing and secret masking. Report those through the [Modelflare Trust Center](https://modelflare.dev/trust). Problems in sign-in providers (Okta, Entra ID, Google, Feishu, Lark, WeCom, DingTalk) or in New API and sub2api go to their maintainers. If you are unsure, email us and we will route it.

## 简体中文

### 报告漏洞

安全问题请**不要**公开提 Issue、发起讨论或 Pull Request。

请通过以下任一方式私下报告：

1. **GitHub 私密漏洞报告（推荐）：** 仓库的 **Security** 页 → **Report a vulnerability**。
2. **邮件：** [support@modelflare.dev](mailto:support@modelflare.dev)，邮件标题写明“Teamflare security”。

请附上：

- 在哪里发现的：托管版控制台（teamflare.dev/console 或 modelflare.dev/org）、自己部署的控制台（附镜像标签或提交号），还是演示
- 问题是什么，攻击者能借此做什么
- 复现步骤或概念验证
- 有帮助的日志，先去掉 Key、Token、密码和个人信息

只在演示、你们自己部署的控制台或你们自己的企业里测试。不要访问其他企业的数据，证明问题存在后立即停止。

### 接下来会发生什么

1. 我们确认收到你的报告。
2. 我们开始调查，并告诉你我们的评估进展。
3. 和你商定修复方案与公开时间，然后把修复发布到托管版和本仓库。
4. 经你同意，我们会在发布说明中致谢。

### 支持的版本

安全修复进入 `main` 的最新提交和托管版。报告前请先确认问题在 `main` 上仍然存在。

### 范围

范围内：本仓库里的 Teamflare 控制台（服务端、前端、插件，以及由本仓库构建的 Docker 镜像）、teamflare.dev/console 和 modelflare.dev/org 上的托管版控制台，以及 teamflare.dev 官网。

不在这里处理：Modelflare 自己的服务，包括接口、网关、计费和脱敏，请通过 [Modelflare 信任中心](https://modelflare.dev/zh/trust) 报告。各家登录服务（Okta、Entra ID、Google、飞书、Lark、企业微信、钉钉）和 New API、sub2api 的问题，请报告给对应的维护方。拿不准的话，发邮件给我们，我们来转。
