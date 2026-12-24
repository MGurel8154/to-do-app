import { useEffect, useRef, useState, type InputHTMLAttributes } from 'react'
import { Icon } from './Icon.tsx'
import { tr } from './tr.ts'
import { addTime, readDate, readTime, showDate } from './when.ts'

type Props = Omit<InputHTMLAttributes<HTMLInputElement>, 'value' | 'onChange' | 'type'> & {
  /** Tarihte yyyy-aa-gg, saatte ss:dd; boş olabilir. */
  value: string
  onChange: (value: string) => void
}

// Telefonun kendi seçicisi hem telefonun dilindedir hem de parmakla daha kolaydır.
const touch = matchMedia('(pointer: coarse)').matches

type TextProps = Props & { read: (text: string) => string | null; show: (value: string) => string; hint: string }

function TextInput({ value, onChange, read, show, hint, ...rest }: TextProps) {
  const input = useRef<HTMLInputElement>(null)
  const [text, setText] = useState(show(value))
  // Dışarıdan gelen yeni değer gösterilir; kullanıcının yarım yazdığı metin ezilmez.
  useEffect(() => {
    setText((t) => ((read(t) ?? '') === value ? t : show(value)))
  }, [value, read, show])
  useEffect(() => {
    input.current!.setCustomValidity(text && read(text) === null ? hint : '')
  }, [text, read, hint])
  return (
    <input
      {...rest}
      ref={input}
      value={text}
      inputMode="numeric"
      autoComplete="off"
      onFocus={(e) => e.target.select()}
      // Tıklamak da hepsini seçer: yeni değer silmeden yazılır. Tek hane düzeltmek için ok tuşları var.
      onMouseDown={(e) => {
        e.preventDefault()
        e.currentTarget.focus()
        e.currentTarget.select()
      }}
      onChange={(e) => {
        let next = e.target.value
        const typing = next.length > text.length
        if (read === readDate && typing && /^(\d{2}|\d{2}\/\d{2})$/.test(next)) next += '/'
        setText(next)
        const parsed = read(next)
        if (parsed !== null || next === '') onChange(parsed ?? '')
      }}
      onBlur={(e) => {
        const parsed = read(text)
        if (parsed !== null) setText(show(parsed))
        rest.onBlur?.(e)
      }}
    />
  )
}

export function DateInput(props: Props) {
  const picker = useRef<HTMLInputElement>(null)
  if (touch) return <input {...props} type="date" onChange={(e) => props.onChange(e.target.value)} />
  return (
    <span className="date-input">
      <TextInput {...props} read={readDate} show={showDate} hint={tr.dateHint} placeholder={tr.datePlaceholder} maxLength={10} />
      <button type="button" className="icon-button" aria-label={tr.pickDate} title={tr.pickDate} onClick={() => picker.current!.showPicker()}>
        <Icon name="calendar" size={16} />
      </button>
      <input ref={picker} type="date" tabIndex={-1} aria-hidden="true" value={props.value} onChange={(e) => e.target.value && props.onChange(e.target.value)} />
    </span>
  )
}

const same = (value: string) => value

export function TimeInput(props: Props) {
  if (touch) return <input {...props} type="time" onChange={(e) => props.onChange(e.target.value)} />
  return (
    <TextInput
      {...props}
      className="time-input"
      read={readTime}
      show={same}
      hint={tr.timeHint}
      placeholder={tr.timePlaceholder}
      title={props.title ?? tr.timeKeys}
      maxLength={5}
      onKeyDown={(e) => {
        const step = e.key === 'ArrowUp' ? 15 : e.key === 'ArrowDown' ? -15 : 0
        if (!step || !props.value) return
        e.preventDefault()
        props.onChange(addTime(props.value, step))
      }}
    />
  )
}
