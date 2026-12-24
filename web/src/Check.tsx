import type { Entry } from './api.ts'
import { tr } from './tr.ts'

export function Check({ entry, onToggle }: { entry: Entry; onToggle: (entry: Entry) => void }) {
  return (
    <button
      type="button"
      role="checkbox"
      aria-checked={entry.done}
      aria-label={`${entry.title}: ${entry.done ? tr.reopen : tr.complete}`}
      className="check"
      onPointerDown={(e) => e.stopPropagation()}
      onDoubleClick={(e) => e.stopPropagation()}
      onClick={(e) => {
        e.stopPropagation()
        onToggle(entry)
      }}
    />
  )
}
