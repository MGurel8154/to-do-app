export type Span = { start: number; end: number }
export type Placed<T> = { item: T; column: number; columns: number }

/** Bir günün öğelerini, çakışanlar yan yana duracak biçimde sütunlara dağıtır. */
export function layoutDay<T extends Span>(items: T[]): Placed<T>[] {
  const sorted = [...items].sort((a, b) => a.start - b.start || b.end - a.end)
  const result: Placed<T>[] = []
  let group: Placed<T>[] = []
  let columnEnds: number[] = []

  const closeGroup = () => {
    for (const placed of group) placed.columns = columnEnds.length
    result.push(...group)
    group = []
    columnEnds = []
  }

  for (const item of sorted) {
    if (group.length > 0 && columnEnds.every((end) => end <= item.start)) closeGroup()
    let column = columnEnds.findIndex((end) => end <= item.start)
    if (column === -1) column = columnEnds.length
    columnEnds[column] = item.end
    group.push({ item, column, columns: 1 })
  }
  closeGroup()
  return result
}
