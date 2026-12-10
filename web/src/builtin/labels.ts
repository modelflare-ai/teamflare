import type { TFunction } from 'i18next'
import type { Tone } from '@/components/ui'

/** Display names of connectors and clients. Brand names are not translated. */
export function connectorName(t: TFunction, id: string) {
  return t(`connectors.${id}`, { defaultValue: id })
}

export function clientName(t: TFunction, id: string) {
  return t(`clients.${id}`, { defaultValue: id })
}

export function roleTone(role: string): Tone {
  return role === 'owner' ? 'flare' : role === 'admin' ? 'info' : 'neutral'
}

export function statusTone(status: string): Tone {
  switch (status) {
    case 'active':
    case 'ok':
    case 'connected':
    case 'paid':
      return 'ok'
    case 'error':
    case 'blocked':
    case 'revoked':
      return 'bad'
    case 'expired':
    case 'exhausted':
      return 'warn'
    case 'disabled':
      return 'neutral'
    default:
      return 'neutral'
  }
}

export function actionTone(action: string): Tone {
  return action === 'block' ? 'bad' : action === 'warn' ? 'warn' : action === 'off' ? 'neutral' : 'info'
}
