import { Check, Copy } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Field, inputClass } from '@/components/dialog'
import { Button } from '@/components/ui'

/** A read-only value with a copy button, such as an address to share. */
export function CopyValue({ label, value }: { label: string; value: string }) {
  const { t } = useTranslation()
  const [copied, setCopied] = useState(false)
  return (
    <Field label={label}>
      {(id) => (
        <div className="flex items-center gap-2">
          <input id={id} readOnly value={value} className={`${inputClass} font-mono text-xs`} />
          <Button
            icon={copied ? Check : Copy}
            aria-label={t('forms.copy')}
            onClick={() => void navigator.clipboard.writeText(value).then(() => setCopied(true))}
          />
        </div>
      )}
    </Field>
  )
}
