import { useMutation } from '@tanstack/react-query'
import { Check, Copy } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Dialog, WriteError } from '@/components/dialog'
import { Button } from '@/components/ui'
import { api, useWrite } from '@/lib/api'
import type { ApiKey, CreatedKey, KeyBatchResult } from '@/lib/types'

/** A full key with a copy button. */
export function SecretView({ secret }: { secret: string }) {
  const { t } = useTranslation()
  const [copied, setCopied] = useState(false)
  return (
    <div className="flex items-center gap-2">
      <code className="min-w-0 flex-1 rounded-lg bg-canvas px-3 py-2 font-mono text-xs break-all text-ink">
        {secret}
      </code>
      <Button
        icon={copied ? Check : Copy}
        aria-label={t('forms.copy')}
        onClick={() => void navigator.clipboard.writeText(secret).then(() => setCopied(true))}
      />
    </div>
  )
}

const keyPath = (k: ApiKey, self?: boolean) => `${self ? 'me/keys' : 'keys'}/${encodeURIComponent(k.id)}`

/** Shows a key in full again; Modelflare records each showing. */
export function RevealKeyDialog(props: { apiKey: ApiKey; self?: boolean; onClose: () => void }) {
  const { t } = useTranslation()
  const reveal = useMutation({
    mutationFn: () => api.post<{ secret: string }>(`${keyPath(props.apiKey, props.self)}/reveal`),
  })
  const { mutate } = reveal
  useEffect(() => mutate(), [mutate])
  return (
    <Dialog
      open
      onClose={props.onClose}
      title={t('keySecrets.revealTitle', { name: props.apiKey.name })}
      description={t('keySecrets.revealDescription')}
      footer={
        <Button variant="primary" onClick={props.onClose}>
          {t('common.done')}
        </Button>
      }
    >
      {reveal.data ? (
        <SecretView secret={reveal.data.secret} />
      ) : reveal.error ? (
        <WriteError error={reveal.error} />
      ) : (
        <p className="text-sm text-muted">{t('keySecrets.loading')}</p>
      )}
    </Dialog>
  )
}

/**
 * Replaces a key's secret after confirmation: the old one stops working at
 * once, the key keeps its name, route, limits and spend.
 */
export function RotateKeyDialog(props: { apiKey: ApiKey; self?: boolean; onClose: () => void }) {
  const { t } = useTranslation()
  const rotate = useWrite(() => api.post<CreatedKey>(`${keyPath(props.apiKey, props.self)}/rotate`))
  const [secret, setSecret] = useState('')
  return (
    <Dialog
      open
      onClose={props.onClose}
      title={secret ? t('keySecrets.rotatedTitle') : t('keySecrets.rotateTitle', { name: props.apiKey.name })}
      description={secret ? t('forms.keyCreatedDescription') : t('keySecrets.rotateDescription')}
      footer={
        secret ? (
          <Button variant="primary" onClick={props.onClose}>
            {t('common.done')}
          </Button>
        ) : (
          <>
            <Button onClick={props.onClose}>{t('common.cancel')}</Button>
            <Button
              variant="flare"
              disabled={rotate.isPending}
              onClick={() => rotate.mutate(undefined, { onSuccess: (res) => setSecret(res.secret) })}
            >
              {t('keySecrets.rotate')}
            </Button>
          </>
        )
      }
    >
      {secret ? <SecretView secret={secret} /> : <WriteError error={rotate.error} />}
    </Dialog>
  )
}

/** Copies several keys in full, one "name: key" line each. */
export function useCopyKeys() {
  return useMutation({
    mutationFn: async (keys: ApiKey[]) => {
      const res = await api.post<{ secrets: Record<string, string> }>('keys/reveal', { ids: keys.map((k) => k.id) })
      const lines = keys.filter((k) => res.secrets[k.id]).map((k) => `${k.name}: ${res.secrets[k.id]}`)
      await navigator.clipboard.writeText(lines.join('\n'))
      return lines.length
    },
  })
}

/** Revokes several keys after confirmation and says which could not be. */
export function BatchRevokeDialog(props: { keys: ApiKey[]; onClose: () => void; onDone: () => void }) {
  const { t } = useTranslation()
  const revoke = useWrite(() => api.post<KeyBatchResult>('keys/revoke', { ids: props.keys.map((k) => k.id) }))
  const failed = revoke.data ? Object.keys(revoke.data.failed).length : 0
  return (
    <Dialog
      open
      onClose={props.onClose}
      title={t('keySecrets.batchRevokeTitle', { count: props.keys.length })}
      description={t('forms.revokeDescription')}
      footer={
        revoke.data ? (
          <Button variant="primary" onClick={props.onDone}>
            {t('common.done')}
          </Button>
        ) : (
          <>
            <Button onClick={props.onClose}>{t('common.cancel')}</Button>
            <Button variant="flare" disabled={revoke.isPending} onClick={() => revoke.mutate(undefined)}>
              {t('forms.revoke')}
            </Button>
          </>
        )
      }
    >
      {revoke.data ? (
        <p className="text-sm text-ink-soft">
          {t('keySecrets.batchRevoked', { count: revoke.data.revoked.length })}
          {failed > 0 && ` ${t('keySecrets.batchFailed', { count: failed })}`}
        </p>
      ) : (
        <>
          <ul className="max-h-40 list-disc overflow-y-auto pl-5 text-xs text-ink-soft">
            {props.keys.map((k) => (
              <li key={k.id}>
                {k.name} · <span className="font-mono">{k.masked}</span> · {k.member_name}
              </li>
            ))}
          </ul>
          <WriteError error={revoke.error} />
        </>
      )}
    </Dialog>
  )
}
