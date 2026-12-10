import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createContext, useContext, useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import i18n from '@/i18n'
import { appUrl } from './base'
import { demoWrite, patchDemo, useDemoChanges } from './demo'

export class ApiError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

export type Params = Record<string, string | number | undefined>

function url(path: string, params?: Params): string {
  const u = new URL(appUrl('api/v1/' + path.replace(/^\//, '')), window.location.origin)
  u.searchParams.set('lang', i18n.language)
  for (const [k, v] of Object.entries(params ?? {})) {
    if (v !== undefined && v !== '') u.searchParams.set(k, String(v))
  }
  return u.pathname + u.search
}

async function request<T>(method: string, path: string, params?: Params, body?: unknown): Promise<T> {
  const local = demoWrite(method, path, body)
  if (local) return local as Promise<T>
  const res = await fetch(url(path, params), {
    method,
    headers: { Accept: 'application/json', ...(body === undefined ? {} : { 'Content-Type': 'application/json' }) },
    body: body === undefined ? undefined : JSON.stringify(body),
    credentials: 'same-origin',
  })
  const data = await res.json().catch(() => null)
  if (!res.ok) {
    const err = data?.error
    throw new ApiError(res.status, err?.code ?? 'http_error', err?.message ?? res.statusText)
  }
  return data as T
}

/** Saves the file a GET endpoint answers with, such as a PDF invoice. */
async function download(path: string, fallbackName: string): Promise<void> {
  const res = await fetch(url(path), { credentials: 'same-origin' })
  if (!res.ok) {
    const data = await res.json().catch(() => null)
    const err = data?.error
    throw new ApiError(res.status, err?.code ?? 'http_error', err?.message ?? res.statusText)
  }
  const blob = await res.blob()
  const named = /filename="?([^";]+)"?/.exec(res.headers.get('Content-Disposition') ?? '')
  const href = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = href
  a.download = named?.[1] ?? fallbackName
  document.body.append(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(href), 10_000)
}

export const api = {
  download,
  get: <T>(path: string, params?: Params) => request<T>('GET', path, params),
  post: <T>(path: string, body?: unknown) => request<T>('POST', path, undefined, body),
  patch: <T>(path: string, body?: unknown) => request<T>('PATCH', path, undefined, body),
  put: <T>(path: string, body?: unknown) => request<T>('PUT', path, undefined, body),
  del: <T>(path: string) => request<T>('DELETE', path),
}

/** A change to the workspace. On success every query is refetched. */
export function useWrite<TVars, TResult = unknown>(fn: (vars: TVars) => Promise<TResult>) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: fn,
    onSuccess: () => client.invalidateQueries(),
  })
}

/**
 * In the demo, the member a guest looks at the console as; the server answers
 * the pages about "me" for them.
 */
export const ViewerContext = createContext<string | undefined>(undefined)

/** Fetches a GET endpoint; refetches when the language or demo viewer changes. */
export function useApi<T>(path: string, params?: Params, enabled = true) {
  const { i18n: inst } = useTranslation()
  const viewer = useContext(ViewerContext)
  const all = viewer ? { ...params, viewer } : params
  const query = useQuery({
    queryKey: [path, all ?? {}, inst.language],
    queryFn: () => api.get<T>(path, all),
    enabled,
  })
  // In the demo, a guest's changes show through; filters decide which rows.
  const demo = useDemoChanges()
  const filters = JSON.stringify(params ?? {})
  const data = useMemo(
    () => patchDemo(path, query.data, demo, JSON.parse(filters) as Params) as T | undefined,
    [path, query.data, demo, filters],
  )
  return data === query.data ? query : ({ ...query, data } as typeof query)
}
