import type { Category, Entry, Kind } from './api.ts'
import { Icon } from './Icon.tsx'
import { Modal } from './Modal.tsx'
import { tr } from './tr.ts'

type Props = {
  categories: Category[]
  /** Açık görevler ve gösterilen dönemdeki etkinlikler sayılır. */
  entries: Entry[]
  hidden: string[]
  onHide: (hidden: string[]) => void
  onManage: () => void
}

/** Bilgisayarda solda duran kategori paneli. */
export function Sidebar(props: Props) {
  return (
    <aside id="sidebar" className="sidebar" aria-label={tr.categories}>
      <h2>
        {tr.categories}
        <button type="button" className="icon-button" aria-label={tr.manage} title={tr.manage} onClick={props.onManage}>
          <Icon name="pencil" size={16} />
        </button>
      </h2>
      <CategoryList {...props} />
    </aside>
  )
}

/** Aynı liste, panelin sığmadığı dar ekranda pencerede açılır. */
export function FilterDialog({ onClose, ...props }: Props & { onClose: () => void }) {
  return (
    <Modal title={tr.shownCategories} className="small filter" onClose={onClose}>
      <CategoryList {...props} />
    </Modal>
  )
}

/** Kategoriler ve takvimde görünüp görünmeyecekleri. Boş kimlik kategorisiz öğelerdir. */
function CategoryList({ categories, entries, hidden, onHide, onManage }: Props) {
  const rows = [...categories, { id: '', name: tr.noCategory, color: 'gray' as const }]
  const known = new Set(categories.map((c) => c.id))
  return (
    <>
      <ul className="category-list">
        {rows.map((c) => {
          const visible = !hidden.includes(c.id)
          // Seriler gün gün sayılmaz.
          const count = (kind: Kind) =>
            new Set(entries.filter((e) => e.kind === kind && !e.done && (known.has(e.categoryId) ? e.categoryId : '') === c.id).map((e) => e.id)).size
          const [tasks, events] = [count('task'), count('event')]
          return (
            <li key={c.id}>
              <label className={`category-toggle ${c.color}`} title={visible ? tr.hideCategory : tr.showCategory}>
                <input
                  type="checkbox"
                  checked={visible}
                  onChange={() => onHide(visible ? [...hidden, c.id] : hidden.filter((id) => id !== c.id))}
                />
                <i>
                  <Icon name="check" size={12} />
                </i>
                <span>{c.name}</span>
                <Count icon="check" n={tasks} label={tr.taskCount(tasks)} />
                <Count icon="calendar" n={events} label={tr.eventCount(events)} />
              </label>
            </li>
          )
        })}
      </ul>
      <button type="button" className="add-category" onClick={onManage}>
        <Icon name="plus" size={16} />
        {tr.categoryAdd}
      </button>
    </>
  )
}

/** Panelde simge ve sayı, yeri olan pencerede "3 görev" diye yazar. Sıfır boş bırakılır, sütun yerinde kalır. */
function Count({ icon, n, label }: { icon: 'check' | 'calendar'; n: number; label: string }) {
  return (
    <small title={n ? label : undefined}>
      {n > 0 && (
        <>
          <Icon name={icon} size={12} />
          <b aria-hidden="true">{n}</b>
          <em>{label}</em>
        </>
      )}
    </small>
  )
}
