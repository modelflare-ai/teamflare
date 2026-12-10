import { useTranslation } from 'react-i18next'
import { createBrowserRouter, Link, useRouteError } from 'react-router'
import { Shell } from '@/components/shell'
import { Empty, ErrorNote } from '@/components/ui'
import { basename } from '@/lib/base'
import { plugins } from '@/plugins/registry'

function NotFound() {
  const { t } = useTranslation()
  return (
    <Empty>
      <span>{t('errors.pageNotFound')}</span>
      <Link to="/" className="text-flare-ink underline">
        {t('nav.overview')}
      </Link>
    </Empty>
  )
}

function RouteError() {
  const error = useRouteError()
  return (
    <div className="mx-auto max-w-lg p-10">
      <ErrorNote error={error} />
    </div>
  )
}

export const router = createBrowserRouter(
  [
    {
      path: '/',
      element: <Shell />,
      errorElement: <RouteError />,
      children: [...plugins.flatMap((p) => p.routes), { path: '*', element: <NotFound /> }],
    },
  ],
  { basename },
)
