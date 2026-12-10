import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Dialog, WriteError } from '@/components/dialog'
import { Button, Switch } from '@/components/ui'
import { api, useApi, useWrite } from '@/lib/api'
import { useSession } from '@/lib/session'
import type { Department, PluginAccess, PluginManifest } from '@/lib/types'

const ACCESS: PluginAccess[] = ['admins', 'everyone', 'departments']

/** One switch with what it does. */
function SwitchRow(props: {
  label: string
  hint?: string
  checked: boolean
  disabled: boolean
  onChange: (on: boolean) => void
}) {
  return (
    <div className="flex items-start justify-between gap-6">
      <div className="min-w-0">
        <div className="text-sm text-ink">{props.label}</div>
        {props.hint && <div className="mt-0.5 text-xs leading-5 text-muted">{props.hint}</div>}
      </div>
      <Switch label={props.label} checked={props.checked} disabled={props.disabled} onChange={props.onChange} />
    </div>
  )
}

/**
 * A plugin's settings: on or off, who besides administrators sees it, and
 * its own options. Nothing is saved until Save; the demo shows it read-only.
 */
export function PluginDialog({ plugin: p, onClose }: { plugin: PluginManifest; onClose: () => void }) {
  const { t } = useTranslation()
  const session = useSession()
  const [enabled, setEnabled] = useState(p.enabled)
  const [access, setAccess] = useState<PluginAccess>(p.access)
  const [departments, setDepartments] = useState<string[]>(p.departments)
  const [values, setValues] = useState<Record<string, boolean>>(p.values)
  const list = useApi<Department[]>('departments')
  const save = useWrite(() =>
    api.put<PluginManifest>(`settings/plugins/${p.id}`, { enabled, access, departments, values }),
  )
  // In the demo the dialog works too; the changes stay in the page.
  const locked = save.isPending
  const options = p.options ?? []

  return (
    <Dialog
      open
      onClose={onClose}
      title={t(`plugins.${p.id}.name`)}
      description={t(`plugins.${p.id}.summary`)}
      footer={
        <>
          {session.mode === 'guest' && <span className="mr-auto text-xs text-muted">{t('demo.localOnly')}</span>}
          <Button variant="secondary" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button
            disabled={locked || (access === 'departments' && departments.length === 0)}
            onClick={() => save.mutate(undefined, { onSuccess: onClose })}
          >
            {t('common.save')}
          </Button>
        </>
      }
    >
      <SwitchRow
        label={t('pluginsPage.dialog.enabled')}
        hint={t('pluginsPage.dialog.enabledHint')}
        checked={enabled}
        disabled={locked}
        onChange={setEnabled}
      />

      <fieldset disabled={locked || !enabled} className="border-t border-line-soft pt-4 disabled:opacity-60">
        <legend className="text-sm text-ink">{t('pluginsPage.dialog.access')}</legend>
        <p className="mt-0.5 text-xs leading-5 text-muted">{t('pluginsPage.dialog.accessHint')}</p>
        <div className="mt-2.5 space-y-1.5">
          {ACCESS.map((a) => (
            <label key={a} className="flex items-center gap-2 text-[13px] text-ink-soft">
              <input
                type="radio"
                name={`access-${p.id}`}
                checked={access === a}
                onChange={() => setAccess(a)}
                className="accent-flare"
              />
              {t(`pluginsPage.access.${a}`)}
            </label>
          ))}
        </div>
        {access === 'departments' && (
          <div className="mt-2.5 ml-6 grid gap-1.5 sm:grid-cols-2">
            {(list.data ?? []).map((d) => (
              <label key={d.id} className="flex items-center gap-2 text-[13px] text-ink-soft">
                <input
                  type="checkbox"
                  checked={departments.includes(d.id)}
                  onChange={(e) =>
                    setDepartments((cur) => (e.target.checked ? [...cur, d.id] : cur.filter((id) => id !== d.id)))
                  }
                  className="accent-flare"
                />
                {d.name}
              </label>
            ))}
          </div>
        )}
        {access !== 'admins' && (
          <p className="mt-2.5 text-xs leading-5 text-muted">{t('pluginsPage.dialog.sharedData')}</p>
        )}
      </fieldset>

      {options.length > 0 && (
        <div className="space-y-3.5 border-t border-line-soft pt-4">
          <div className="text-sm text-ink">{t('pluginsPage.dialog.options')}</div>
          {options.map((o) => (
            <SwitchRow
              key={o.key}
              label={t(`plugins.${p.id}.options.${o.key}.label`)}
              hint={t(`plugins.${p.id}.options.${o.key}.hint`, { defaultValue: '' }) || undefined}
              checked={values[o.key] ?? o.default}
              disabled={locked || !enabled}
              onChange={(on) => setValues((cur) => ({ ...cur, [o.key]: on }))}
            />
          ))}
        </div>
      )}

      {save.error && <WriteError error={save.error} />}
    </Dialog>
  )
}
