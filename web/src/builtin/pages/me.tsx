import { BookOpen, Check, Copy, Eye, KeyRound, RefreshCw, X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Badge,
  Button,
  Card,
  Empty,
  Meter,
  PageHeader,
  Query,
  Segmented,
  Stat,
  Table,
  Td,
  Th,
  WriteButton,
} from '@/components/ui'
import { useApi } from '@/lib/api'
import { useFormat } from '@/lib/format'
import type { ApiKey, Me } from '@/lib/types'
import { CreateKeyDialog, RevokeKeyDialog } from '../forms'
import { KeyNotes, KeySpend } from '../key-limits'
import { RevealKeyDialog, RotateKeyDialog } from '../key-secrets'
import { RouteLabel, useGroups } from '../routes'
import { MemberGuide } from '../member-guide'
import { clientName, statusTone } from '../labels'

const TOOLS = ['claude-code', 'codex', 'openai', 'curl'] as const
type Tool = (typeof TOOLS)[number]

/** The setup for a tool, with the key left as a placeholder. */
function setup(tool: Tool, base: string, models: string[]): string {
  const key = 'YOUR_KEY'
  // A model the snippet can name; chat models first, so it is never an image or video model.
  const gpt = models.find((m) => m.startsWith('gpt-')) ?? 'gpt-5.5'
  const any = models.find((m) => m.startsWith('gpt-') || m.startsWith('claude-')) ?? gpt
  switch (tool) {
    case 'claude-code':
      return `export ANTHROPIC_BASE_URL=${base}\nexport ANTHROPIC_AUTH_TOKEN=${key}\nclaude`
    case 'codex':
      return [
        '# ~/.codex/config.toml',
        `model = "${gpt}"`,
        'model_provider = "modelflare"',
        '',
        '[model_providers.modelflare]',
        'name = "Modelflare"',
        'wire_api = "responses"',
        `base_url = "${base}/v1"`,
        'requires_openai_auth = true',
        '',
        '# ~/.codex/auth.json',
        `{ "OPENAI_API_KEY": "${key}" }`,
      ].join('\n')
    case 'openai':
      return `Base URL: ${base}/v1\nAPI key:  ${key}\nModel:    ${any}`
    case 'curl':
      return [
        `curl ${base}/v1/chat/completions \\`,
        `  -H "Authorization: Bearer ${key}" \\`,
        '  -H "Content-Type: application/json" \\',
        `  -d '{"model":"${any}","messages":[{"role":"user","content":"Hello"}]}'`,
      ].join('\n')
  }
}

function CopyBlock({ text }: { text: string }) {
  const { t } = useTranslation()
  const [copied, setCopied] = useState(false)
  return (
    <div className="relative">
      <pre className="overflow-x-auto rounded-lg bg-canvas p-3 pr-12 font-mono text-xs leading-relaxed text-ink">
        {text}
      </pre>
      <div className="absolute top-2 right-2">
        <Button
          variant="ghost"
          icon={copied ? Check : Copy}
          aria-label={t('forms.copy')}
          onClick={() => void navigator.clipboard.writeText(text).then(() => setCopied(true))}
        />
      </div>
    </div>
  )
}

function SetupCard({ me }: { me: Me }) {
  const { t } = useTranslation()
  const [tool, setTool] = useState<Tool>('claude-code')
  return (
    <Card title={t('me.setupTitle')} description={t('me.setupDescription')}>
      <Segmented
        label={t('me.tool')}
        value={tool}
        onChange={setTool}
        options={TOOLS.map((value) => ({ value, label: t(`me.tools.${value}`) }))}
      />
      <div className="mt-3">
        <CopyBlock text={setup(tool, me.api_base_url, me.models)} />
      </div>
      <p className="mt-2 text-xs text-muted">{t('me.setupHint')}</p>
    </Card>
  )
}

/** An employee's own page: their keys, budget, recent requests and tool setup. */
export function MePage() {
  const { t } = useTranslation()
  const f = useFormat()
  const me = useApi<Me>('me')
  const [creating, setCreating] = useState(false)
  const [revoking, setRevoking] = useState<ApiKey | null>(null)
  const [revealing, setRevealing] = useState<ApiKey | null>(null)
  const [rotating, setRotating] = useState<ApiKey | null>(null)
  const [guide, setGuide] = useState(false)
  const groups = useGroups(true, true)
  return (
    <>
      <PageHeader
        title={t('me.title')}
        description={t('me.description')}
        actions={
          <>
            <Button icon={BookOpen} onClick={() => setGuide(true)}>
              {t('memberGuide.open')}
            </Button>
            {/* Hidden where administrators hand out the keys. */}
            {me.data?.can_create_keys && (
              <WriteButton variant="primary" icon={KeyRound} onClick={() => setCreating(true)}>
                {t('keys.create')}
              </WriteButton>
            )}
          </>
        }
      />
      {guide && <MemberGuide onClose={() => setGuide(false)} />}
      <Query query={me} rows={8}>
        {(d) => {
          const m = d.member
          return (
            <div className="space-y-5">
              <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
                <Stat label={t('members.spend')} value={f.usd(m.spend_usd)} />
                <Stat label={t('members.requests')} value={f.num(m.requests)} />
                <Stat
                  label={t('members.budget')}
                  value={m.budget.mode === 'unlimited' ? t('budget.unlimited') : f.usd0(m.budget.limit_usd)}
                  hint={m.budget.mode === 'monthly' ? t('budget.monthly') : undefined}
                >
                  {m.budget.mode !== 'unlimited' && (
                    <Meter used={m.budget.used_usd} limit={m.budget.limit_usd} className="mt-2" />
                  )}
                </Stat>
                <Stat label={t('me.department')} value={d.department || t('forms.noDepartment')} />
              </div>
              <Card title={t('me.keys')} description={d.can_create_keys ? undefined : t('me.keysFromAdmins')} flush>
                {d.keys.length === 0 ? (
                  <Empty>{t(d.can_create_keys ? 'me.noKeys' : 'me.noKeysAskAdmin')}</Empty>
                ) : (
                  <Table>
                    <thead>
                      <tr>
                        <Th>{t('keys.name')}</Th>
                        <Th>{t('keys.key')}</Th>
                        <Th>{t('routes.column')}</Th>
                        <Th>{t('keys.status')}</Th>
                        <Th align="right">{t('keys.spend')}</Th>
                        <Th align="right">{t('keys.lastUsed')}</Th>
                        <Th />
                      </tr>
                    </thead>
                    <tbody>
                      {d.keys.map((k) => (
                        <tr key={k.id}>
                          <Td className="font-medium">
                            {k.name}
                            <KeyNotes k={k} />
                          </Td>
                          <Td className="font-mono text-xs text-ink-soft">{k.masked}</Td>
                          <Td className="text-xs text-ink-soft">
                            <RouteLabel k={k} groups={groups.data} />
                          </Td>
                          <Td>
                            <Badge tone={statusTone(k.status)}>{t(`status.${k.status}`)}</Badge>
                          </Td>
                          <Td align="right">
                            <KeySpend k={k} />
                          </Td>
                          <Td align="right" className="text-xs text-muted">
                            {f.relative(k.last_used_at)}
                          </Td>
                          <Td align="right" className="whitespace-nowrap">
                            {k.status !== 'revoked' && (
                              <>
                                <WriteButton
                                  variant="ghost"
                                  icon={Eye}
                                  aria-label={t('keySecrets.reveal')}
                                  title={t('keySecrets.reveal')}
                                  onClick={() => setRevealing(k)}
                                />
                                <WriteButton
                                  variant="ghost"
                                  icon={RefreshCw}
                                  aria-label={t('keySecrets.rotate')}
                                  title={t('keySecrets.rotate')}
                                  onClick={() => setRotating(k)}
                                />
                                <WriteButton
                                  variant="ghost"
                                  icon={X}
                                  aria-label={t('forms.revoke')}
                                  title={t('forms.revoke')}
                                  onClick={() => setRevoking(k)}
                                />
                              </>
                            )}
                          </Td>
                        </tr>
                      ))}
                    </tbody>
                  </Table>
                )}
              </Card>
              <SetupCard me={d} />
              <Card title={t('members.recentRequests')} description={t('logs.privacy')} flush>
                {d.logs.length === 0 ? (
                  <Empty />
                ) : (
                  <Table>
                    <thead>
                      <tr>
                        <Th>{t('logs.time')}</Th>
                        <Th>{t('logs.model')}</Th>
                        <Th>{t('logs.client')}</Th>
                        <Th align="right">{t('logs.tokens')}</Th>
                        <Th align="right">{t('logs.cost')}</Th>
                        <Th>{t('logs.status')}</Th>
                      </tr>
                    </thead>
                    <tbody>
                      {d.logs.map((l) => (
                        <tr key={l.id}>
                          <Td className="text-xs whitespace-nowrap text-muted">{f.dateTime(l.time)}</Td>
                          <Td className="font-mono text-xs">{l.model}</Td>
                          <Td className="text-xs text-ink-soft">{clientName(t, l.client)}</Td>
                          <Td align="right" className="text-xs">
                            {f.compact(l.input_tokens + l.cache_read_tokens)} / {f.compact(l.output_tokens)}
                          </Td>
                          <Td align="right">{f.usdPrecise(l.cost_usd)}</Td>
                          <Td>
                            <Badge tone={statusTone(l.status)}>{t(`logs.statuses.${l.status}`)}</Badge>
                          </Td>
                        </tr>
                      ))}
                    </tbody>
                  </Table>
                )}
              </Card>
            </div>
          )
        }}
      </Query>
      {creating && <CreateKeyDialog self open models={me.data?.models} onClose={() => setCreating(false)} />}
      {revoking && (
        <RevokeKeyDialog self keyId={revoking.id} name={revoking.name} open onClose={() => setRevoking(null)} />
      )}
      {revealing && <RevealKeyDialog self apiKey={revealing} onClose={() => setRevealing(null)} />}
      {rotating && <RotateKeyDialog self apiKey={rotating} onClose={() => setRotating(null)} />}
    </>
  )
}
