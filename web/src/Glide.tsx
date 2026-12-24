import { Component, createRef, type ReactNode } from 'react'

type Props = {
  children: ReactNode
  /** İzlenen öğeler; her birinin data-glide değeri kimliğidir. */
  select: string
  watch: unknown
  /** Değişince (ör. başka aya geçince) eski yerlerle ilgi kesilir. */
  scope?: unknown
  /** true ise yer değiştirenler kaymaz: elle bırakılan öğe zaten yerindedir. */
  still?: () => boolean
  /** Ayrılanın kopyasını süsler ve gitmeden önce kaç ms bekleyeceğini döndürür. */
  onLeave?: (key: string, clone: HTMLElement) => number
}
type Snapshot = Map<string, { rect: DOMRect; node: HTMLElement; visible: boolean }> | null

const EASE = 'cubic-bezier(0.2, 0.8, 0.2, 1)'

/** Yer değiştiren öğeleri eski yerinden kaydırır, kaybolanları soldurur. */
export class Glide extends Component<Props> {
  root = createRef<HTMLDivElement>()

  nodes() {
    return [...this.root.current!.querySelectorAll<HTMLElement>(this.props.select)]
  }

  getSnapshotBeforeUpdate(before: Props): Snapshot {
    if (before.watch === this.props.watch || before.scope !== this.props.scope) return null
    if (matchMedia('(prefers-reduced-motion: reduce)').matches) return null
    const frame = this.root.current!.parentElement!.getBoundingClientRect()
    return new Map(
      this.nodes().map((node) => {
        const rect = node.getBoundingClientRect()
        const inside = rect.top >= frame.top - 8 && rect.bottom <= frame.bottom + 8
        return [node.dataset.glide!, { rect, node, visible: inside && node.checkVisibility({ visibilityProperty: true }) }]
      }),
    )
  }

  componentDidUpdate(_: Props, __: unknown, before: Snapshot) {
    if (!before) return
    const moved: [HTMLElement, number, number][] = []
    for (const node of this.nodes()) {
      const old = before.get(node.dataset.glide!)
      // Kapalı bölüme geçen öğe, kullanıcı için kaybolmuştur.
      if (!old || !node.checkVisibility({ visibilityProperty: true })) continue
      // Tamamlanıp başka bölüme geçen de eski yerinden uğurlanır, yenisinde belirir.
      if (node !== old.node && node.classList.contains('done') && !old.node.classList.contains('done')) continue
      before.delete(node.dataset.glide!)
      const rect = node.getBoundingClientRect()
      const [x, y] = [old.rect.left - rect.left, old.rect.top - rect.top]
      if (old.visible && Math.hypot(x, y) >= 2) moved.push([node, x, y])
    }

    let hold = 0
    for (const [key, { rect, node, visible }] of before) {
      if (!visible || node.tagName === 'H2') continue
      const clone = node.cloneNode(true) as HTMLElement
      clone.classList.add('leaving')
      clone.inert = true
      clone.ariaHidden = 'true'
      Object.assign(clone.style, { left: `${rect.left}px`, top: `${rect.top}px`, width: `${rect.width}px`, height: `${rect.height}px` })
      document.body.append(clone)
      const wait = this.props.onLeave?.(key, clone) ?? 0
      hold = Math.max(hold, wait)
      clone
        .animate([{ opacity: 1, transform: 'none' }, { opacity: 0, transform: 'translateX(140px)' }], { delay: wait, duration: 380, easing: 'ease-in', fill: 'both' })
        .finished.finally(() => clone.remove())
    }

    if (this.props.still?.()) return
    // Kalanlar, ayrılan gözden kaybolurken boşluğu doldurur; o ana kadar eski yerlerinde bekler.
    const delay = hold && hold + 250
    for (const [node, x, y] of moved) {
      node.animate([{ transform: `translate(${x}px, ${y}px)` }, { transform: 'none' }], { delay, duration: 380, easing: EASE, fill: 'backwards' })
    }
  }

  render() {
    return (
      <div ref={this.root} className="glide">
        {this.props.children}
      </div>
    )
  }
}
