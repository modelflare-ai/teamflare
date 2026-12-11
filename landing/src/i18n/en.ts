export const en = {
  lang: 'en',
  htmlLang: 'en',
  ogLocale: 'en_US',
  path: '/',
  // The share image and its description for this language.
  ogImage: '/og.png',
  ogImageAlt:
    'Teamflare: give your whole company AI and keep it under control. Per-person keys, department budgets, SSO and secret masking.',
  // Modelflare pages in this language; creating an enterprise has one URL.
  modelflare: {
    home: 'https://modelflare.dev/',
    enterprise: 'https://modelflare.dev/enterprise',
  },
  // The setup section of the README, after the repository URL.
  setupGuide: '#-run-it-yourself',
  meta: {
    title: 'Teamflare — Open-source AI admin console for companies',
    description:
      'Open-source AI admin console: per-employee keys, department budgets, SSO and directory sync, and secret masking for Claude, GPT and Gemini. Live demo, no sign-up.',
  },
  nav: {
    features: 'Features',
    masking: 'Secret masking',
    plugins: 'Plugins',
    faq: 'FAQ',
    github: 'GitHub',
    demo: 'Try the demo',
    signin: 'Sign in',
    theme: 'Switch light or dark',
    language: 'Change language',
  },
  hero: {
    eyebrow: 'The open-source AI admin console',
    title: 'Give your whole company AI.',
    titleAccent: 'Keep it under control.',
    subtitle:
      'Teamflare is the admin console for AI at work: a key for every employee, a budget for every department, sign-in with your company account — and API keys and passwords masked before they ever reach a model.',
    primary: 'Try the live demo',
    apply: 'Create an enterprise',
    secondary: 'View on GitHub',
    note: 'No sign-up. The demo uses a fictional company, and nothing you change is saved.',
  },
  tools: {
    label: 'Your team keeps the tools they like',
    models: 'Claude, GPT, Gemini, DeepSeek, Kimi and more — one balance for all of them.',
  },
  mock: {
    company: 'Northwind Labs',
    demo: 'Demo',
    nav: ['Overview', 'Members', 'Departments', 'API keys', 'Usage reports', 'Secret masking'],
    balance: 'Balance',
    spend: 'Spend, 30 days',
    active: 'Active members',
    nearLimit: 'Near budget limit',
    daily: 'Daily spend',
    masked: 'Secrets masked',
    events: [
      ['Wei Chen', 'Connection string', 'Mask'],
      ['Priya Nair', 'API key', 'Mask'],
      ['Tom Becker', 'Private key', 'Block'],
    ],
  },
  features: {
    eyebrow: 'Everything an admin needs',
    title: 'One place to run AI for the whole company',
    subtitle: 'Built for the people who get asked "who spent $4,000 on AI last week?"',
    items: [
      {
        icon: 'key',
        title: 'A key for every person',
        body: 'Every request traces back to someone. Disable a person and all of their keys stop at once.',
      },
      {
        icon: 'wallet',
        title: 'Budgets that actually stop spend',
        body: 'Monthly limits per department and per person. An email at 80%, a hard stop at 100%.',
      },
      {
        icon: 'chart',
        title: 'Usage you can bill back',
        body: 'Spend by department, person, model or day. Export any view as CSV for cost allocation.',
      },
      {
        icon: 'users',
        title: 'Sign in with your company account',
        body: 'Okta, Microsoft Entra ID, Google Workspace, Feishu, WeCom, DingTalk, SAML and OIDC. New hires get access automatically; leavers lose it the moment they leave.',
      },
      {
        icon: 'file',
        title: 'Logs without the content',
        body: 'Who sent it, which model answered, what it cost and how long it took. Requests and replies are never stored.',
      },
      {
        icon: 'history',
        title: 'An audit trail for every change',
        body: 'Budget changes, new admins, revoked keys — who did what, and when.',
      },
    ],
  },
  masking: {
    eyebrow: 'Built in, under admin control',
    title: 'Secrets never reach the model',
    body: 'Engineers paste .env files, logs and stack traces into AI tools every day. Teamflare swaps API keys, passwords, connection strings and personal data for placeholders before a request reaches the model, then puts the real values back in the reply. Nothing to install on laptops: every tool that uses a company key is covered.',
    sendLabel: 'What the employee sends',
    seeLabel: 'What the model sees',
    sendCode: [
      'Why does this fail to connect?',
      'DATABASE_URL=postgres://app:§Sup3r-S3cret§@db.internal/prod',
      'STRIPE_KEY=§sk_live_51Hx…Q9§',
    ],
    seeCode: [
      'Why does this fail to connect?',
      'DATABASE_URL=§{{CONNECTION_STRING_k3v9x2mq}}§',
      'STRIPE_KEY=§{{API_KEY_p7d2a9rs}}§',
    ],
    points: [
      'The same value always gets the same placeholder, so prompt caching keeps working.',
      'Real values are restored in streamed replies and tool calls, so coding agents keep working.',
      'Admins turn it on or off for the company, and choose mask, warn or block for each kind of secret, plus your own rules.',
      'Real values live in memory only, never on disk or in logs.',
      'If masking can’t run, the request is refused — never sent as is.',
    ],
  },
  // Two ways in. A step's link.to names where it goes: apply (creating an
  // enterprise on Modelflare), console (the hosted console) or guide (setup docs).
  steps: {
    eyebrow: 'Getting started',
    title: 'Two ways to start, both ready before lunch',
    subtitle:
      'The hosted console and the open-source release are the same code with the same features. Use the hosted console if you would rather not run a server; run it yourself if it has to live on your network or you want to change the code.',
    paths: [
      {
        name: 'Use the hosted console',
        badge: 'Recommended',
        body: 'No server to run and nothing to upgrade — we take care of it.',
        steps: [
          {
            title: 'Create your enterprise',
            body: 'Fill in a short form on Modelflare and it opens at once, with no review. You are its owner.',
            code: null,
            link: { label: 'Create now', to: 'apply' },
          },
          {
            title: 'Open the console',
            body: 'Sign in at teamflare.dev/console with your Modelflare account. “Enterprise console” on modelflare.dev opens the same console.',
            code: null,
            link: { label: 'Open the console', to: 'console' },
          },
          {
            title: 'Invite people and hand out keys',
            body: 'Set department budgets. Employees use their own key in Claude Code, Codex, Cursor or any app, and requests go straight to Modelflare.',
            code: null,
            link: null,
          },
        ],
      },
      {
        name: 'Run it on your own server',
        badge: null,
        body: 'One Docker image, no database to run. Change the code or write plugins to fit how your company works.',
        steps: [
          {
            title: 'Deploy it',
            body: 'Start Teamflare on your own server.',
            code: 'docker compose up -d',
            link: { label: 'Read the setup guide', to: 'guide' },
          },
          {
            title: 'Connect to Modelflare',
            body: 'The owner signs in to Modelflare and approves. It takes about a minute and needs no sales call. No enterprise yet? Create one first; it takes a minute.',
            code: null,
            link: { label: 'Create an enterprise', to: 'apply' },
          },
          {
            title: 'Hand out keys',
            body: 'Employees send requests straight to Modelflare with their own key — they never pass through your Teamflare server.',
            code: null,
            link: null,
          },
        ],
      },
    ],
  },
  plugins: {
    eyebrow: 'Plugins',
    title: 'Everything is a plugin',
    body: 'The built-in pages use the same plugin interface yours will. A plugin is a folder of source code — a Go package for the API and a React module for the pages. Fork it, change it, ship it.',
    included: 'Included',
    soon: 'Coming soon',
    free: 'Free',
    items: [
      {
        name: 'AI adoption',
        body: 'How many people use AI each week, which teams lag, which tools they use, who has a seat but no usage, and what AI is used for — without reading a prompt.',
        status: 'included',
      },
      {
        name: 'Cost advisor',
        body: 'Cache rebuilds from coming back to long chats, small requests on flagship models, idle keys — priced from your own requests.',
        status: 'included',
      },
      {
        name: 'Company AI assistant',
        body: 'A private chat app for everyone, not just engineers, signed in with the company account.',
        status: 'soon',
      },
      {
        name: 'One-command tool setup',
        body: 'Claude Code, Codex, Cursor and Cherry Studio set up with the right key and models in one command.',
        status: 'soon',
      },
      {
        name: 'Chat bots',
        body: 'Ask AI inside Feishu, WeCom, DingTalk, Slack or Teams, counted against each person’s budget.',
        status: 'soon',
      },
      {
        name: 'Anomaly guard',
        body: 'Freezes a key on sudden spend spikes or unfamiliar IPs, and tells an admin.',
        status: 'soon',
      },
    ],
    codeLabel: 'plugins/usage-insights/server/plugin.go',
  },
  open: {
    eyebrow: 'Open source',
    title: 'Yours to run. Yours to change.',
    body: 'Open source under a modified Apache-2.0 license that only asks the console to keep its “Powered by” notice. The hosted console and the open-source repository are the same code, so nothing is held back. Run it on your own servers, or reshape it around the way your company works — approval flows, reports, internal billing.',
    points: [
      'Single binary or Docker image, no database to run',
      'English and Chinese built in',
      'Works in China and worldwide',
    ],
    cta: 'Read the code',
  },
  faq: {
    title: 'Questions',
    items: [
      {
        q: 'Is Teamflare free?',
        a: 'Yes. Teamflare is open source under a modified Apache-2.0 license (the console keeps its “Powered by” notice), and the plugins on this page are free. You only pay Modelflare for the AI your team uses.',
      },
      {
        q: 'Do our prompts pass through Teamflare?',
        a: 'No. Employees send requests straight to Modelflare with their own key. Teamflare is where you manage people, budgets and policies; it never sees a prompt.',
      },
      {
        q: 'Where does secret masking happen?',
        a: 'In Modelflare, as each request comes in and before any model sees it. The real values are held in memory for the length of the request and never written anywhere.',
      },
      {
        q: 'Why is it built for Modelflare?',
        a: 'Keys, billing and masking all live in one place, which keeps Teamflare small and easy to change. Through Modelflare your team gets Claude, GPT, Gemini, DeepSeek, Kimi and more under one balance.',
        link: 'Learn about Modelflare',
      },
      {
        q: 'Can I use it today?',
        a: 'Yes. Create an enterprise on Modelflare and open the console at teamflare.dev/console, or deploy it on your own server and connect it in about a minute. The demo shows every page with a sample company first.',
      },
      {
        q: 'How is Teamflare different from LiteLLM or New API?',
        a: 'Those are gateways: you run the proxy, every request passes through your server, and you open and manage an account with each model provider yourself. Teamflare is not a gateway. It manages people, budgets and policies, and employees’ requests go straight to Modelflare, which already serves Claude, GPT, Gemini and more on one balance. Already running New API or sub2api? Connect it in Settings and manage its keys from the same console.',
      },
      {
        q: 'Does it work with Claude Code, Codex and Cursor?',
        a: 'Yes. Each person gets their own key for Claude Code, Codex, Cursor, Cherry Studio or any app that takes an OpenAI- or Anthropic-compatible API, and their usage shows up under their name and department.',
      },
      {
        q: 'Which company accounts can people sign in with?',
        a: 'Okta, Microsoft Entra ID, Google Workspace, Feishu, Lark, WeCom, DingTalk, and any SAML 2.0 or OIDC provider. Okta, Entra ID and other SCIM 2.0 directories push changes; Google Workspace, Feishu, Lark, WeCom, DingTalk and LDAP / AD are read every hour, so new hires get access and leavers lose it.',
      },
      {
        q: 'Can we customize it?',
        a: 'That is the point. Fork it and change anything. Most changes fit in a plugin, so upgrading to new versions stays easy.',
      },
    ],
  },
  cta: {
    title: 'Try it with a sample company',
    body: 'The sample company has 48 employees in 6 departments and about nine months of spend. Switch between the admin and employee views; changes you make in settings stay on the page and reset when you reload.',
    button: 'Open the demo',
  },
  footer: {
    tagline: 'The open-source AI admin console for companies.',
    product: 'Product',
    resources: 'Resources',
    demo: 'Live demo',
    github: 'GitHub',
    license: 'License',
    modelflare: 'Modelflare',
    enterprise: 'Enterprise accounts',
    copyright: '© 2026 Modelflare',
  },
  notFound: {
    title: 'Page not found',
    body: 'This page doesn’t exist.',
    home: 'Back to the home page',
  },
}

export type Dict = typeof en
