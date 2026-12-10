import { createContext, useContext } from 'react'
import type { Session } from './types'

export const SessionContext = createContext<Session | null>(null)

/** The current session. Only valid inside the app shell. */
export function useSession(): Session {
  const s = useContext(SessionContext)
  if (!s) throw new Error('useSession outside the app shell')
  return s
}
