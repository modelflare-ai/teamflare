import type { Dict } from './en'

export const zh: Dict = {
  lang: 'zh',
  htmlLang: 'zh-CN',
  ogLocale: 'zh_CN',
  path: '/zh/',
  ogImage: '/og-zh.png',
  ogImageAlt: 'Teamflare：让全公司都用上 AI，同时管得住。每人一个 Key、部门预算、公司账号登录、敏感信息脱敏。',
  modelflare: {
    home: 'https://modelflare.dev/zh',
    enterprise: 'https://modelflare.dev/zh/enterprise',
  },
  setupGuide: '/blob/main/README.zh-CN.md#-部署在自己的服务器',
  meta: {
    title: 'Teamflare — 开源企业 AI 管理后台：员工 Key、部门预算、公司账号登录',
    description:
      '开源的企业 AI 管理后台：每位员工一个 Key、部门预算、飞书 / 企业微信 / 钉钉 / Okta 登录与通讯录同步、敏感信息自动脱敏，管好 Claude、GPT、Gemini 的用量。可自部署，在线体验无需注册。',
  },
  nav: {
    features: '功能',
    masking: '敏感信息脱敏',
    plugins: '插件',
    faq: '常见问题',
    github: 'GitHub',
    demo: '在线体验',
    signin: '登录',
    theme: '切换浅色或深色',
    language: '切换语言',
  },
  hero: {
    eyebrow: '开源的企业 AI 管理后台',
    title: '让全公司都用上 AI，',
    titleAccent: '同时管得住。',
    subtitle:
      'Teamflare 是企业 AI 的管理后台：每位员工一个 Key，每个部门一份预算，用公司账号登录；API Key 和密码在到达模型之前就被脱敏。',
    primary: '在线体验',
    apply: '创建企业',
    secondary: '查看 GitHub',
    note: '无需注册。演示用的是一家虚构公司的数据，改动不会保存。',
  },
  tools: {
    label: '员工继续用自己顺手的工具',
    models: 'Claude、GPT、Gemini、DeepSeek、Kimi 等模型，共用一个余额。',
  },
  mock: {
    company: '北风科技',
    demo: '演示',
    nav: ['概览', '成员', '部门', 'API Key', '用量报表', '敏感信息脱敏'],
    balance: '余额',
    spend: '近 30 天花费',
    active: '活跃成员',
    nearLimit: '预算快用完',
    daily: '每日花费',
    masked: '已脱敏',
    events: [
      ['陈伟', '连接串', '脱敏'],
      ['林晓', 'API Key', '脱敏'],
      ['王磊', '私钥', '拦截'],
    ],
  },
  features: {
    eyebrow: '管理员需要的都在这里',
    title: '全公司的 AI，在一个地方管好',
    subtitle: '专为被老板问“上周谁在 AI 上花了 3 万块”的那个人设计。',
    items: [
      {
        icon: 'key',
        title: '每人一个 Key',
        body: '每一次请求都能追溯到具体的人。停用一个人，其名下的所有 Key 立即失效。',
      },
      {
        icon: 'wallet',
        title: '真正管得住的预算',
        body: '按部门、按人设月度额度，用到 80% 邮件提醒，用满即停。',
      },
      {
        icon: 'chart',
        title: '能直接分摊的用量',
        body: '按部门、成员、模型、日期看花费，任意视图导出 CSV 做成本分摊。',
      },
      {
        icon: 'users',
        title: '用公司账号登录',
        body: '飞书、企业微信、钉钉、Okta、Microsoft Entra ID、Google Workspace、SAML、OIDC。通讯录同步：入职自动开通，离职立即失效。',
      },
      {
        icon: 'file',
        title: '只记账，不记内容',
        body: '谁发的、用了哪个模型、花了多少、耗时多久。请求和回复内容一律不保存。',
      },
      {
        icon: 'history',
        title: '每次改动都有审计',
        body: '改预算、加管理员、作废 Key，谁在什么时候做的，一清二楚。',
      },
    ],
  },
  masking: {
    eyebrow: '内置，由管理员管控',
    title: '敏感信息到不了模型',
    body: '工程师每天都在把 .env、日志和报错堆栈贴给 AI。Teamflare 在请求到达模型之前，把 API Key、密码、连接串和个人信息替换成占位符，回复里再换回真实值。员工电脑上什么都不用装，只要用公司的 Key，所有工具都在保护范围内。',
    sendLabel: '员工发出的内容',
    seeLabel: '模型看到的内容',
    sendCode: [
      '为什么连不上数据库？',
      'DATABASE_URL=postgres://app:§Sup3r-S3cret§@db.internal/prod',
      'STRIPE_KEY=§sk_live_51Hx…Q9§',
    ],
    seeCode: [
      '为什么连不上数据库？',
      'DATABASE_URL=§{{CONNECTION_STRING_k3v9x2mq}}§',
      'STRIPE_KEY=§{{API_KEY_p7d2a9rs}}§',
    ],
    points: [
      '同一个值始终对应同一个占位符，提示缓存照样命中。',
      '流式回复和工具调用参数里也会还原，编程 Agent 照常工作。',
      '管理员决定全公司开不开，按类别选择脱敏、提醒或拦截，还能加公司自己的规则。',
      '真实值只在内存里，不写磁盘，也不进日志。',
      '脱敏无法执行时直接拒绝请求，绝不把原文发出去。',
    ],
  },
  steps: {
    eyebrow: '上手方式',
    title: '两种用法，一个上午就能用起来',
    subtitle:
      '托管版和开源版是同一份代码、同一套功能。不想管服务器，就直接用托管版；要放在公司内网，或者想改代码，就部署在自己的服务器上。',
    paths: [
      {
        name: '直接用托管版',
        badge: '推荐',
        body: '不用服务器，不用运维，升级由我们负责。',
        steps: [
          {
            title: '创建企业',
            body: '在 Modelflare 填一份简短的资料就开通，不用审核，你就是企业主。',
            code: null,
            link: { label: '去创建', to: 'apply' },
          },
          {
            title: '打开控制台',
            body: '在 teamflare.dev/console 用 Modelflare 账号登录；在 modelflare.dev 点「企业控制台」也是同一个控制台。',
            code: null,
            link: { label: '打开控制台', to: 'console' },
          },
          {
            title: '邀请同事、发 Key',
            body: '设好部门预算，员工在 Claude Code、Codex、Cursor 或任何应用里用自己的 Key，请求直接发往 Modelflare。',
            code: null,
            link: null,
          },
        ],
      },
      {
        name: '部署在自己的服务器',
        badge: null,
        body: '一个 Docker 镜像，不用另外跑数据库；可以按公司的需要改代码、写插件。',
        steps: [
          {
            title: '部署',
            body: '在自己的服务器上启动 Teamflare。',
            code: 'docker compose up -d',
            link: { label: '查看部署说明', to: 'guide' },
          },
          {
            title: '连接 Modelflare',
            body: '企业主登录 Modelflare 并授权，大约一分钟，不用找销售。还没有企业的话，先创建一个，一分钟就好。',
            code: null,
            link: { label: '创建企业', to: 'apply' },
          },
          {
            title: '发 Key',
            body: '员工用自己的 Key 直接请求 Modelflare，请求不经过你们的 Teamflare 服务器。',
            code: null,
            link: null,
          },
        ],
      },
    ],
  },
  plugins: {
    eyebrow: '插件',
    title: '一切皆插件',
    body: '内置页面和你写的插件用的是同一套接口。插件就是一个源码目录：接口部分是一个 Go 包，页面部分是一个 React 模块。克隆下来，想怎么改就怎么改。',
    included: '已内置',
    soon: '即将推出',
    free: '免费',
    items: [
      {
        name: 'AI 采用情况',
        body: '每周多少人在用、哪些部门落后、大家用什么工具、谁有席位却没用、AI 被用来做什么。只看用量记录，不读请求内容。',
        status: 'included',
      },
      {
        name: '成本优化顾问',
        body: '离开太久又回到长对话导致的缓存重建、旗舰模型处理的小请求、闲置的 Key，按你们自己的实际请求算出能省多少。',
        status: 'included',
      },
      {
        name: '企业 AI 助手',
        body: '给全员用的私有对话应用，不只是工程师，用公司账号登录。',
        status: 'soon',
      },
      {
        name: '一键配置开发工具',
        body: '一条命令配好 Claude Code、Codex、Cursor 和 Cherry Studio 的 Key 和模型。',
        status: 'soon',
      },
      {
        name: '聊天机器人',
        body: '在飞书、企业微信、钉钉、Slack 或 Teams 里直接问 AI，用量计入每个人自己的预算。',
        status: 'soon',
      },
      {
        name: '异常防护',
        body: '花费突增或出现陌生 IP 时自动冻结 Key，并通知管理员。',
        status: 'soon',
      },
    ],
    codeLabel: 'plugins/usage-insights/server/plugin.go',
  },
  open: {
    eyebrow: '开源',
    title: '自己部署，自己改。',
    body: '基于 Apache-2.0 的开源协议，只要求控制台保留 Powered by 署名。托管版和开源仓库是同一份代码，没有藏起来的部分。可以部署在自己的服务器上，也可以按公司的流程二次开发：审批流、报表、内部结算都行。',
    points: ['单个程序或 Docker 镜像，不用另外跑数据库', '内置中文和英文', '国内外都能用'],
    cta: '查看源码',
  },
  faq: {
    title: '常见问题',
    items: [
      {
        q: 'Teamflare 收费吗？',
        a: '不收费。Teamflare 以基于 Apache-2.0 的协议开源（只要求控制台保留 Powered by 署名），本页列出的插件也都免费。你们只需要为团队实际用掉的 AI 向 Modelflare 付费。',
      },
      {
        q: '员工的请求会经过 Teamflare 吗？',
        a: '不会。员工用自己的 Key 直接请求 Modelflare。Teamflare 只负责管理人员、预算和策略，看不到任何一条请求内容。',
      },
      {
        q: '脱敏在哪里进行？',
        a: '在 Modelflare 收到请求、交给模型之前完成。真实值只在这次请求期间保存在内存里，不会写到任何地方。',
      },
      {
        q: '为什么只对接 Modelflare？',
        a: 'Key、计费和脱敏都在同一处完成，Teamflare 才能保持小巧、好改。通过 Modelflare，团队可以用 Claude、GPT、Gemini、DeepSeek、Kimi 等模型，共用一个余额。',
        link: '了解 Modelflare',
      },
      {
        q: '现在能用吗？',
        a: '能。在 Modelflare 创建企业后，到 teamflare.dev/console 打开控制台；也可以部署在自己的服务器上，大约一分钟连上 Modelflare。想先看看，演示里用一家示例公司展示了全部页面。',
      },
      {
        q: 'Teamflare 和 LiteLLM、New API 有什么区别？',
        a: '它们是网关：代理由你们自己运行，每个请求都经过你们的服务器，各家模型厂商的账号也要自己开、自己管。Teamflare 不是网关，它管人员、预算和策略，员工的请求直接发往 Modelflare，Claude、GPT、Gemini 等模型共用一个余额。已经在用 New API 或 sub2api？在设置里接入，就能在同一个控制台里给成员建 Key、管 Key。',
      },
      {
        q: '能配合 Claude Code、Codex、Cursor 使用吗？',
        a: '能。每个人拿到自己的 Key，可以用在 Claude Code、Codex、Cursor、Cherry Studio，以及任何支持 OpenAI 或 Anthropic 兼容接口的应用里，用量记在本人和所在部门名下。',
      },
      {
        q: '支持哪些公司账号登录？',
        a: '飞书、Lark、企业微信、钉钉、Okta、Microsoft Entra ID、Google Workspace，以及任何 SAML 2.0 或 OIDC 身份源。Okta、Entra ID 等 SCIM 2.0 目录会主动推送变更；Google Workspace、飞书、Lark、企业微信、钉钉和 LDAP / AD 每小时同步一次，新员工自动开通，离职自动停用。',
      },
      {
        q: '可以二次开发吗？',
        a: '这正是它的设计初衷。克隆下来，想改什么就改什么。大多数改动用插件就能完成，以后升级新版本也不费事。',
      },
    ],
  },
  cta: {
    title: '先用一家示例公司体验',
    body: '示例公司有 48 名员工、6 个部门，带着约 9 个月的花费数据。可以切换管理员和员工两种视角；在设置里改的东西只留在当前页面，刷新就恢复。',
    button: '打开演示',
  },
  footer: {
    tagline: '开源的企业 AI 管理后台。',
    product: '产品',
    resources: '资源',
    demo: '在线体验',
    github: 'GitHub',
    license: '开源协议',
    modelflare: 'Modelflare',
    enterprise: '企业账号',
    copyright: '© 2026 Modelflare',
  },
  notFound: {
    title: '页面不存在',
    body: '你访问的页面不存在。',
    home: '返回首页',
  },
}
