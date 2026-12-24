// Mıknatıs kuralları. Dakikalar gün başından itibaren sayılır.

export type SnapTuning = {
  /** 15 dakikalık çizginin çekim yarıçapı (dakika). Büyüdükçe 5'liklere kalan yer azalır. */
  strongRadius: number
  /** Bu hızın altı "yavaş" sayılır (piksel/saniye). */
  slowSpeed: number
}

export const defaultTuning: SnapTuning = { strongRadius: 3, slowSpeed: 90 }

const STRONG = 15
const WEAK = 5

/** `origin`, sürüklemenin başladığı dakikadır: 10:05'teki kutucuk başka güne taşınırken yerini korur. */
export function snapMinutes(raw: number, fine: boolean, strongRadius: number, origin: number): number {
  let strong = Math.round(raw / STRONG) * STRONG
  if (Math.abs(raw - origin) < Math.abs(raw - strong)) strong = origin
  const distance = Math.abs(raw - strong)
  if (distance <= strongRadius) return strong
  return fine ? Math.round(raw / WEAK) * WEAK : Math.round(raw / STRONG) * STRONG
}

const WINDOW_MS = 120
const SLOW_MS = 200
const SLOW_TRAVEL_PX = 4
const EXIT_RATIO = 1.6

/**
 * İmlecin bilerek yavaş hareket edip etmediğini izler.
 * Durmak tek başına ince modu açmaz; yoksa hızlı bırakılan kutucuk 5'liğe kayardı.
 */
export class SpeedTracker {
  fine = false
  private samples: { t: number; path: number }[] = []
  private last: { t: number; x: number; y: number } | null = null
  private slowSince = 0
  private slowTravel = 0

  move(t: number, x: number, y: number, slowSpeed: number): boolean {
    const last = this.last
    this.last = { t, x, y }
    if (!last) {
      this.slowSince = t
      return this.fine
    }
    if (t - last.t > WINDOW_MS) {
      this.slowSince = t
      this.slowTravel = 0
    }
    this.samples.push({ t, path: Math.hypot(x - last.x, y - last.y) })
    this.samples = this.samples.filter((s) => t - s.t <= WINDOW_MS)
    const speed = (this.samples.reduce((sum, s) => sum + s.path, 0) / WINDOW_MS) * 1000

    if (speed > slowSpeed * (this.fine ? EXIT_RATIO : 1)) {
      this.fine = false
      this.slowSince = t
      this.slowTravel = 0
      return false
    }
    this.slowTravel += Math.abs(y - last.y)
    if (t - this.slowSince >= SLOW_MS && this.slowTravel >= SLOW_TRAVEL_PX) this.fine = true
    return this.fine
  }
}
