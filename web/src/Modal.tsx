import { useEffect, useRef, type ReactNode } from 'react'
import { Icon } from './Icon.tsx'
import { tr } from './tr.ts'

/** Tarayıcının kendi dialog'u: odak tuzağı ve Escape davranışı hazır gelir. */
export function Modal({ title, className = '', onClose, children }: { title: string; className?: string; onClose: () => void; children: ReactNode }) {
  const dialog = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const element = dialog.current!
    element.showModal()
    // React'in autoFocus'u pencere açılmadan çalışır; tarayıcı da ilk düğmeyi, yani kapatmayı seçerdi.
    ;(element.querySelector<HTMLElement>('[data-autofocus]') ?? element).focus()
    return () => element.close()
  }, [])
  return (
    <dialog
      ref={dialog}
      tabIndex={-1}
      className={className}
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault()
        e.stopPropagation()
        onClose()
      }}
    >
      <h2>
        {title}
        <button type="button" className="icon-button" aria-label={tr.closeWindow} title={tr.closeWindow} onClick={onClose}>
          <Icon name="close" />
        </button>
      </h2>
      {children}
    </dialog>
  )
}
