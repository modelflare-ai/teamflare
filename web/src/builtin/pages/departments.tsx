import { FolderPlus, Pencil } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { Badge, Card, Meter, PageHeader, Query, WriteButton } from '@/components/ui'
import { useApi } from '@/lib/api'
import { useFormat } from '@/lib/format'
import type { Department } from '@/lib/types'
import { DepartmentDialog } from '../forms'

export function DepartmentsPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const departments = useApi<Department[]>('departments')
  const [editing, setEditing] = useState<Department | 'new' | null>(null)
  return (
    <>
      <PageHeader
        title={t('departments.title')}
        description={t('departments.description')}
        actions={
          <WriteButton variant="primary" icon={FolderPlus} onClick={() => setEditing('new')}>
            {t('departments.create')}
          </WriteButton>
        }
      />
      <Query query={departments} rows={6}>
        {(list) => (
          <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
            {list.map((d) => (
              <Card
                key={d.id}
                title={d.name}
                description={t('departments.manager', { name: d.manager, count: d.member_count })}
                actions={
                  <WriteButton
                    variant="ghost"
                    icon={Pencil}
                    aria-label={t('departments.edit')}
                    onClick={() => setEditing(d)}
                  />
                }
              >
                <div className="flex items-baseline justify-between text-xs text-muted">
                  <span>{t('departments.monthlyBudget')}</span>
                  <span className="text-ink tabular-nums">
                    {f.usd0(d.budget.used_usd)} / {f.usd0(d.budget.limit_usd)}
                  </span>
                </div>
                <Meter used={d.budget.used_usd} limit={d.budget.limit_usd} className="mt-1.5" />
                <div className="mt-4 text-xs text-muted">{t('departments.models')}</div>
                <div className="mt-1.5 flex flex-wrap gap-1.5">
                  {d.allowed_models.length === 0 ? (
                    <Badge tone="ok">{t('departments.allModels')}</Badge>
                  ) : (
                    d.allowed_models.map((m) => (
                      <Badge key={m} className="font-mono">
                        {m}
                      </Badge>
                    ))
                  )}
                </div>
                <Link
                  to={`/members?department=${d.id}`}
                  className="mt-4 inline-block text-xs text-muted underline-offset-2 hover:text-ink hover:underline"
                >
                  {t('departments.viewMembers')}
                </Link>
              </Card>
            ))}
          </div>
        )}
      </Query>
      {editing && (
        <DepartmentDialog department={editing === 'new' ? undefined : editing} open onClose={() => setEditing(null)} />
      )}
    </>
  )
}
