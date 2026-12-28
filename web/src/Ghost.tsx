import { createPortal } from 'react-dom'

/** Sürüklenen öğenin imleci izleyen etiketi. Kayan takvimle birlikte kaymasın diye sayfanın en üstünde çizilir. */
export function Ghost({ x, y, title }: { x: number; y: number; title: string }) {
  return createPortal(
    <div className="ghost" style={{ left: x, top: y, ['--at' as string]: x / innerWidth }}>
      {title}
    </div>,
    document.body,
  )
}
