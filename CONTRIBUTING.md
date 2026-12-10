# Contributing · 参与贡献

[English](#english) | [简体中文](#简体中文)

## English

Thanks for helping make Teamflare better. Bug reports, ideas, translations, plugins and fixes are all welcome.

### How this repository works

Teamflare is developed inside the Modelflare monorepo and published here as a snapshot. When we merge your pull request, we apply the same change in the monorepo by hand; it comes back here with the next release, with you credited as the author (`Co-authored-by`). The pull request is then closed with a link to that release.

### Before you start

- For anything bigger than a small fix, open an issue first so we can agree on the approach.
- Many features fit best as a [plugin](README.md#-plugins). A plugin you keep in your own repository is welcome too; tell us and we may link it.
- Security problems go to [SECURITY.md](SECURITY.md), not to issues.

### Ground rules

- **Keep the attribution.** The `Powered by Teamflare · Modelflare` notice and the license condition stay as they are; see [LICENSE](LICENSE) and [AGENTS.md](AGENTS.md). Pull requests that remove, hide or weaken it are closed.
- **All user-facing text goes through i18n**, with stable dot-path keys (for example `nav.members`), in both `en` and `zh-CN`.
- **Demo data is fictional.** Only `.example` email addresses, no real customers, accounts or key-shaped values.
- **The web app only calls the console's own `/api/v1/*`**, never Modelflare directly.
- **Teamflare is not a gateway.** It does not call models, route requests or keep its own ledger; members, keys, budgets and usage belong to Modelflare. New API and sub2api are only optional channels.
- **New dependencies** must have a permissive license (MIT, BSD, Apache-2.0, ISC).

### Checks

```sh
gofmt -l cmd internal plugins   # prints nothing
go vet ./...
go test ./...
node web/scripts/check-i18n.mjs
(cd web && bun run typecheck)
```

CI runs these and builds the Docker image and the website.

## 简体中文

感谢你帮 Teamflare 变得更好。问题报告、功能建议、翻译、插件和修复都欢迎。

### 这个仓库怎么运作

Teamflare 在 Modelflare 的主仓库里开发，以快照的形式发布到这里。我们合并你的 Pull Request 时，会把同样的改动手动移入主仓库；它会随下一次发布回到这里，作者署你的名字（`Co-authored-by`），原 Pull Request 随后关闭并附上发布链接。

### 开始之前

- 比小修复大的改动，请先开 Issue，商量好做法再动手。
- 很多功能最适合做成[插件](README.zh-CN.md#-插件)。放在你自己仓库里的插件也欢迎，告诉我们，我们可能会加链接。
- 安全问题按 [SECURITY.md](SECURITY.md) 私下报告，不要提 Issue。

### 基本规则

- **保留署名。** `Powered by Teamflare · Modelflare` 署名和协议附加条款保持原样，见 [LICENSE](LICENSE) 和 [AGENTS.md](AGENTS.md)。移除、隐藏或弱化署名的 Pull Request 会被关闭。
- **界面文字都走 i18n**，key 用稳定的 dot path（例如 `nav.members`），`en` 和 `zh-CN` 两份同步。
- **演示数据是虚构的。** 只用 `.example` 邮箱，不出现真实客户、真实账号或像真实 Key 的值。
- **前端只调控制台自己的 `/api/v1/*`**，不直接调 Modelflare。
- **Teamflare 不是网关。** 它不调用模型、不做请求路由、不记第二套账；成员、Key、预算和用量归 Modelflare。New API 和 sub2api 只是可选的自建渠道。
- **新增依赖**必须是宽松许可证（MIT、BSD、Apache-2.0、ISC）。

### 检查

```sh
gofmt -l cmd internal plugins   # 没有输出
go vet ./...
go test ./...
node web/scripts/check-i18n.mjs
(cd web && bun run typecheck)
```

CI 会跑这些检查，并构建 Docker 镜像和官网。
