const paths = {
  left: 'M15 18l-6-6 6-6',
  right: 'M9 18l6-6-6-6',
  down: 'M6 9l6 6 6-6',
  undo: 'M9 14L4 9l5-5M4 9h10a6 6 0 0 1 0 12h-3',
  redo: 'M15 14l5-5-5-5M20 9H10a6 6 0 0 0 0 12h3',
  pencil: 'M17 3a2.8 2.8 0 0 1 4 4L7.5 20.5 2 22l1.5-5.5zM15 5l4 4',
  plus: 'M12 5v14M5 12h14',
  close: 'M18 6L6 18M6 6l12 12',
  copy: 'M9 9h11v11H9zM5 15H4V4h11v1',
  paste: 'M9 3h6v4H9zM9 5H5v16h14V5h-4',
  trash: 'M4 7h16M9 7V4h6v3M6 7l1 14h10l1-14M10 11v6M14 11v6',
  check: 'M5 12.5l4.5 4.5L19 7.5',
  calendar: 'M4 6h16v15H4zM4 10h16M8 3v4M16 3v4',
  sidebar: 'M4 5h16v14H4zM9.5 5v14',
  list: 'M9 6h12M9 12h12M9 18h12M4 6h.01M4 12h.01M4 18h.01',
  bell: 'M6 16V11a6 6 0 0 1 12 0v5l2 2H4zM10 21h4',
  show: 'M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12zM12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6z',
  hide: 'M4 4l16 16M9.9 5.2A10 10 0 0 1 12 5c6.5 0 10 7 10 7a17 17 0 0 1-3 3.9M6.2 6.5A17 17 0 0 0 2 12s3.5 7 10 7a10 10 0 0 0 4.5-1M10 10a3 3 0 0 0 4 4',
  invite: 'M10 4a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM3 21a7 7 0 0 1 12-5M19 14v6M16 17h6',
  settings: 'M4 7h9M17 7h3M4 17h3M11 17h9M15 5v4M9 15v4',
  offline: 'M4 4l16 16M8.5 8.6A6 6 0 0 0 6 11a4 4 0 0 0 1 8h11M11 7a6 6 0 0 1 7 4.5 3.8 3.8 0 0 1 2.7 5.5',
  grip: 'M5 9h14M5 15h14',
  filter: 'M4 6h16M7 12h10M10 18h4',
  tag: 'M3 12V3h9l9 9-9 9zM7.5 7.5h.01',
  upload: 'M12 16V4M7 9l5-5 5 5M4 16v4h16v-4',
  exit: 'M10 4H4v16h6M15 8l4 4-4 4M19 12H9',
  search: 'M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14zM20.5 20.5L16 16',
  urgent: 'M6 12l6-6 6 6M6 19l6-6 6 6',
  flag: 'M5 21V4M5 4h13l-3 4.5L18 13H5',
  repeat: 'M17 2l4 4-4 4M3 11V9a3 3 0 0 1 3-3h15M7 22l-4-4 4-4M21 13v2a3 3 0 0 1-3 3H3',
}

/** Süs simgesi: anlamı her zaman yanındaki metin veya düğmenin aria-label'ı verir. */
export function Icon({ name, size = 18 }: { name: keyof typeof paths; size?: number }) {
  return (
    <svg className="icon" width={size} height={size} viewBox="0 0 24 24" aria-hidden="true">
      <path d={paths[name]} />
    </svg>
  )
}
