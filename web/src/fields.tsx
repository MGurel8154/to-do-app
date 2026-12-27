import { useId, useRef, useState, type ComponentProps } from 'react'
import { ApiError } from './api.ts'
import { Icon } from './Icon.tsx'
import { tr } from './tr.ts'

export const codeOf = (e: unknown) => {
  if (!(e instanceof ApiError)) console.error(e)
  return e instanceof ApiError ? e.code : 'internal'
}

type FieldProps = ComponentProps<'input'> & { label: string; hint?: string; error?: string }

/** Etiketli kutu. Hata kutunun hemen altında çıkar ve ekran okuyucuya bağlanır. */
export function Field({ label, hint, error, type, ...input }: FieldProps) {
  const id = useId()
  const [shown, setShown] = useState(false)
  const secret = type === 'password'
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      <span className="field-box">
        <input id={id} type={secret && shown ? 'text' : type} aria-invalid={Boolean(error)} aria-describedby={error || hint ? `${id}-note` : undefined} {...input} />
        {secret && (
          <button type="button" className="icon-button" aria-label={shown ? tr.hidePassword : tr.showPassword} title={shown ? tr.hidePassword : tr.showPassword} onClick={() => setShown(!shown)}>
            <Icon name={shown ? 'hide' : 'show'} />
          </button>
        )}
      </span>
      {(error || hint) && (
        <p id={`${id}-note`} className={error ? 'late' : 'hint'} role={error ? 'alert' : undefined}>
          {error || hint}
        </p>
      )}
    </div>
  )
}

/** Kopyalanacak kod veya adres: tıklayınca seçilir, düğmeyle kopyalanır. */
export function Secret({ label, value, copy = value, copyLabel = tr.copy }: { label: string; value: string; copy?: string; copyLabel?: string }) {
  const [copied, setCopied] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  return (
    <div className="secret">
      <input ref={input} readOnly value={value} aria-label={label} onFocus={(e) => e.target.select()} />
      <button
        type="button"
        className="primary"
        onClick={() =>
          navigator.clipboard.writeText(copy).then(
            () => setCopied(true),
            () => input.current!.select(), // pano izni yoksa elle kopyalanabilsin
          )
        }
      >
        <Icon name={copied ? 'check' : 'copy'} size={16} />
        {copied ? tr.copiedShort : copyLabel}
      </button>
    </div>
  )
}

