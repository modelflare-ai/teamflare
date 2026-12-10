import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { RouterProvider } from 'react-router'
import './i18n'
import './styles.css'
import { router } from './app'
import { ApiError } from './lib/api'
import { followHost } from './lib/host'

// A session that ended (signed out elsewhere, expired, or the console was
// disconnected) shows up as one of these codes; reloading the session sends
// the visitor back to the sign-in screen.
function onApiError(error: unknown) {
  if (error instanceof ApiError && ['signin_required', 'connection_revoked'].includes(error.code)) {
    void queryClient.invalidateQueries({ queryKey: ['session'] })
  }
}

const queryClient: QueryClient = new QueryClient({
  queryCache: new QueryCache({ onError: onApiError }),
  mutationCache: new MutationCache({ onError: onApiError }),
  defaultOptions: {
    queries: {
      staleTime: 60_000,
      // Retry only what may pass on a second try: network errors and an
      // unreachable Modelflare, not refusals or features a source lacks.
      retry: (count, error) =>
        count < 1 && (!(error instanceof ApiError) || error.status === 502 || error.status === 503),
      refetchOnWindowFocus: false,
    },
  },
})

followHost(router)

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </StrictMode>,
)
