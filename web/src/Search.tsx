import { useEffect, useRef, useState } from 'react'
import { api, ApiError, entryKey, type Category, type Entry } from './api.ts'
import { Icon } from './Icon.tsx'
import { Modal } from './Modal.tsx'
import { clock, formatDay, toDay, toMinutes } from './time.ts'
import { errorText, tr } from './tr.ts'

const DEBOUNCE_MS = 120

const whenLabel = (e: Entry) => {
  const value = e.start || e.deadline
  if (!value) return tr.unscheduled
  const day = formatDay(toDay(value), tr.locale, { day: 'numeric', month: 'short', year: 'numeric', weekday: 'short' })
  const time = e.start ? !e.allDay : value.length > 10
  return `${e.start ? '' : `${tr.deadline} `}${day}${time ? ` ${clock(toMinutes(value))}` : ''}`
}

/** Ctrl+K araması: yazdıkça bulur, seçilen öğenin gününe gider. */
export function SearchDialog({ categories, onPick, onClose }: { categories: Category[]; onPick: (entry: Entry) => void; onClose: () => void }) {
  const [query, setQuery] = useState('')
  const [results, setResults] = useState<Entry[] | null>(null)
  const [error, setError] = useState('')
  const [active, setActive] = useState(0)
  const list = useRef<HTMLUListElement>(null)

  useEffect(() => {
    if (!query.trim()) {
      setResults(null)
      return
    }
    let stale = false // geç gelen eski yanıt yenisini ezmesin
    const timer = setTimeout(() => {
      api.search(query).then(
        (found) => {
          if (stale) return
          setResults(found)
          setActive(0)
          setError('')
        },
        (e: unknown) => !stale && setError(errorText(e instanceof ApiError ? e.code : 'internal')),
      )
    }, DEBOUNCE_MS)
    return () => {
      stale = true
      clearTimeout(timer)
    }
  }, [query])
  useEffect(() => list.current?.children[active]?.scrollIntoView({ block: 'nearest' }), [active])

  return (
    <Modal title={tr.search} className="search" onClose={onClose}>
      <form
        onSubmit={(e) => {
          e.preventDefault()
          if (results?.[active]) onPick(results[active])
        }}
      >
        <label className="search-box">
          <Icon name="search" />
          <input
            data-autofocus
            value={query}
            maxLength={100}
            placeholder={tr.searchPlaceholder}
            aria-label={tr.search}
            role="combobox"
            aria-expanded={Boolean(results?.length)}
            aria-controls="search-results"
            aria-activedescendant={results?.length ? `result-${active}` : undefined}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => {
              const step = e.key === 'ArrowDown' ? 1 : e.key === 'ArrowUp' ? -1 : 0
              if (!step || !results?.length) return
              e.preventDefault()
              setActive((active + step + results.length) % results.length)
            }}
          />
        </label>
      </form>
      {error && (
        <p className="late" role="alert">
          {error}
        </p>
      )}
      <ul id="search-results" role="listbox" aria-label={tr.search} ref={list}>
        {results?.map((e, i) => (
          <li
            key={entryKey(e)}
            id={`result-${i}`}
            role="option"
            aria-selected={i === active}
            className={`${categories.find((c) => c.id === e.categoryId)?.color ?? 'gray'} ${e.done ? 'done' : ''}`}
            onPointerMove={() => i !== active && setActive(i)}
            onClick={() => onPick(e)}
          >
            <i className="dot" />
            <span>{e.title}</span>
            {e.recurrence && <Icon name="repeat" size={14} />}
            <time>{whenLabel(e)}</time>
          </li>
        ))}
      </ul>
      {results?.length === 0 && !error && <p className="hint">{tr.nothingFound}</p>}
      {results === null && !error && <p className="hint">{tr.searchHint}</p>}
    </Modal>
  )
}
