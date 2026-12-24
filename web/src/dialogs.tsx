import { useCallback, useEffect, useState } from 'react'
import { api, ApiError, colors, type Category, type Color, type ImportReport, type Scope, type Trashed } from './api.ts'
import { Icon } from './Icon.tsx'
import { Modal } from './Modal.tsx'
import { clock, formatDay, toDay, toMinutes } from './time.ts'
import { errorText, tr } from './tr.ts'
import type { Planner } from './usePlanner.ts'

export function ScopeDialog(props: { deleting: boolean; allowThis: boolean; onPick: (scope: Scope) => void; onClose: () => void }) {
  const scopes = (['this', 'following', 'all'] as const).filter((s) => s !== 'this' || props.allowThis)
  return (
    <Modal title={tr.scopeTitle} className="small" onClose={props.onClose}>
      <p>{props.deleting ? tr.scopeDelete : tr.scopeEdit}</p>
      <div className="choices">
        {scopes.map((scope) => (
          <button key={scope} type="button" onClick={() => props.onPick(scope)}>
            {tr.scopes[scope]}
          </button>
        ))}
      </div>
      <footer>
        <button type="button" onClick={props.onClose}>
          {tr.cancel}
        </button>
      </footer>
    </Modal>
  )
}

export function CategoryDialog({ categories, planner, onClose }: { categories: Category[]; planner: Planner; onClose: () => void }) {
  const names = new Set(categories.map((c) => c.name.toLocaleLowerCase(tr.locale)))
  const suggestions = tr.presets.filter((p) => !names.has(p.name.toLocaleLowerCase(tr.locale)))
  const create = (name: string, color: Color) =>
    void planner.run(async () => {
      await api.createCategory(name, color)
    }, tr.done.created)
  return (
    <Modal title={tr.categories} className="small" onClose={onClose}>
      {categories.map((c) => (
        <CategoryRow
          key={`${c.id}-${c.version}`}
          name={c.name}
          color={c.color}
          onSave={(name, color) => planner.run(() => api.updateCategory(c.id, name, color), tr.done.saved)}
          onDelete={() => planner.run(() => api.deleteCategory(c.id), tr.done.removed)}
        />
      ))}
      {suggestions.length > 0 && (
        <div className="suggestions">
          <h3>{tr.suggestions}</h3>
          {suggestions.map((p) => (
            <button key={p.name} type="button" className={`tag ${p.color}`} onClick={() => create(p.name, p.color)}>
              <Icon name="plus" size={14} />
              {p.name}
            </button>
          ))}
        </div>
      )}
      <h3>{tr.categoryAdd}</h3>
      <CategoryRow
        key={categories.length}
        name=""
        color="blue"
        onSave={create}
      />
      <footer>
        <button type="button" onClick={onClose}>
          {tr.close}
        </button>
      </footer>
    </Modal>
  )
}

function CategoryRow(props: { name: string; color: Color; onSave: (name: string, color: Color) => void; onDelete?: () => void }) {
  const [name, setName] = useState(props.name)
  const [color, setColor] = useState(props.color)
  const changed = name.trim() !== '' && (name !== props.name || color !== props.color)
  return (
    <form
      className="row category"
      onSubmit={(e) => {
        e.preventDefault()
        if (changed) props.onSave(name, color)
      }}
    >
      <input value={name} maxLength={80} placeholder={tr.categoryName} aria-label={tr.categoryName} onChange={(e) => setName(e.target.value)} />
      <div className="swatches" role="radiogroup" aria-label={tr.color}>
        {colors.map((c) => (
          <label key={c} className={c} title={tr.colors[c]}>
            <input type="radio" name="color" aria-label={tr.colors[c]} checked={color === c} onChange={() => setColor(c)} />
            <i />
          </label>
        ))}
      </div>
      <button type="submit" disabled={!changed}>
        {props.onDelete ? tr.save : tr.add}
      </button>
      {props.onDelete && (
        <button type="button" className="icon-button danger" aria-label={tr.removeNamed(props.name)} title={tr.remove} onClick={props.onDelete}>
          <Icon name="trash" size={16} />
        </button>
      )}
    </form>
  )
}

const PREVIEW_ROWS = 50

export function ImportDialog({ planner, onClose }: { planner: Planner; onClose: () => void }) {
  const [file, setFile] = useState<File | null>(null)
  const [report, setReport] = useState<ImportReport | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function choose(next: File | null) {
    setFile(next)
    setReport(null)
    setError('')
    if (!next) return
    try {
      setReport(await api.importFile(next, false))
    } catch (e) {
      setError(errorText(e instanceof ApiError ? e.code : 'internal'))
    }
  }

  return (
    <Modal title={tr.importTitle} className="small" onClose={onClose}>
      <p>{tr.importHelp}</p>
      <input type="file" accept=".ics,text/calendar" aria-label={tr.importTitle} onChange={(e) => void choose(e.target.files?.[0] ?? null)} />
      {error && (
        <p className="late" role="alert">
          {error}
        </p>
      )}
      {report && (
        <div className="report">
          <h3>{tr.importNew(report.items.length)}</h3>
          <ul>
            {report.items.slice(0, PREVIEW_ROWS).map((item, i) => (
              <li key={i}>
                <span>{item.title}</span>
                <time>
                  {formatDay(toDay(item.start), tr.locale, { day: 'numeric', month: 'short', year: 'numeric' })}
                  {!item.allDay && ` ${clock(toMinutes(item.start))}`}
                  {item.repeats && ` · ${tr.repeat}`}
                </time>
              </li>
            ))}
          </ul>
          {report.items.length > PREVIEW_ROWS && <p>{tr.importMore(report.items.length - PREVIEW_ROWS)}</p>}
          {report.existing > 0 && <p>{tr.importExisting(report.existing)}</p>}
          {report.skipped.length > 0 && (
            <>
              <h3 className="late">{tr.importSkipped(report.skipped.length)}</h3>
              <ul>
                {report.skipped.map((s, i) => (
                  <li key={i}>
                    <span>{s.title}</span>
                    <time>{tr.importReasons[s.reason]}</time>
                  </li>
                ))}
              </ul>
            </>
          )}
        </div>
      )}
      <footer>
        <button type="button" onClick={onClose}>
          {tr.cancel}
        </button>
        <button
          type="button"
          className="primary"
          disabled={!report?.items.length || busy}
          onClick={async () => {
            setBusy(true)
            if (await planner.run(() => api.importFile(file!, true), tr.done.imported)) onClose()
            else setBusy(false)
          }}
        >
          {tr.importCommit(report?.items.length ?? 0)}
        </button>
      </footer>
    </Modal>
  )
}

export function TrashDialog({ planner, onClose }: { planner: Planner; onClose: () => void }) {
  const [items, setItems] = useState<Trashed[] | null>(null)
  const [error, setError] = useState('')
  const load = useCallback(
    () => api.trash().then(setItems, (e: unknown) => setError(errorText(e instanceof ApiError ? e.code : 'internal'))),
    [],
  )
  useEffect(() => void load(), [load])
  const when = (value: string, time: boolean) =>
    `${formatDay(toDay(value), tr.locale, { day: 'numeric', month: 'short' })}${time ? ` ${clock(toMinutes(value))}` : ''}`

  return (
    <Modal title={tr.trash} className="small trash" onClose={onClose}>
      <p className="hint">{items?.length === 0 ? tr.trashEmpty : tr.trashNote}</p>
      {error && (
        <p className="late" role="alert">
          {error}
        </p>
      )}
      <ul>
        {items?.map((item) => (
          <li key={item.id}>
            <div>
              <strong>{item.title}</strong>
              <small>
                {item.start && `${when(item.start, !item.allDay)}${item.repeats ? ` · ${tr.repeat}` : ''} · `}
                {tr.deletedOn(when(item.deletedOn, true))}
              </small>
            </div>
            <button type="button" aria-label={`${item.title}: ${tr.restore}`} onClick={() => void planner.run(() => api.restore(item.id), tr.done.restored).then(load)}>
              <Icon name="undo" size={16} />
              {tr.restore}
            </button>
          </li>
        ))}
      </ul>
    </Modal>
  )
}
