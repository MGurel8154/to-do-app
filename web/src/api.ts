export type Kind = 'task' | 'event'
export type Scope = 'this' | 'following' | 'all'
export type Subtask = { id: string; title: string; done: boolean }
export type Reminder = { anchor: 'start' | 'deadline' | 'at'; minutes: number; at: string }
export type Recurrence = {
  freq: 'daily' | 'weekly' | 'monthly'
  interval: number
  weekdays: number[] | null
  until: string
  count: number
}

export type Entry = {
  id: string
  occurrence: string
  kind: Kind
  title: string
  note: string
  priority: number
  categoryId: string
  start: string
  duration: number
  allDay: boolean
  deadline: string
  done: boolean
  overdue: boolean
  subtasks: Subtask[]
  recurrence: Recurrence | null
  reminders: Reminder[]
  position: number
  version: number
}

export type Color = 'red' | 'amber' | 'green' | 'blue' | 'violet' | 'rose' | 'gray'
export const colors: Color[] = ['red', 'amber', 'green', 'blue', 'violet', 'rose', 'gray']
export type Category = { id: string; name: string; color: Color; version: number }
/** all yalnızca Tümü listesi açıkken gelir. */
export type View = { entries: Entry[]; today: Entry[]; tomorrow: Entry[]; all: Entry[] | null; categories: Category[]; lastCategoryId: string; lastReminders: Reminder[] }
export type Trashed = { id: string; title: string; start: string; allDay: boolean; repeats: boolean; deletedOn: string }
export type User = { email: string; owner: boolean }
export type AccessKey = { id: number; name: string; createdAt: string; usedAt: string }
/** Takvime bağlanmış uygulama (ör. Claude, ChatGPT). */
export type Connection = { id: number; name: string; host: string; usedAt: string }
/** İzin isteyen uygulama. redirect varsa istek geçersizdir ve uygulamaya geri dönülür. */
export type AppRequest = { name: string; host: string; local: boolean; redirect?: string }
export type Invite = { id: number; createdAt: string; expiresAt: string }
export type Result = { undoId: number; versions: Record<string, number> }

export type Patch = Partial<
  Pick<
    Entry,
    'kind' | 'title' | 'note' | 'priority' | 'categoryId' | 'start' | 'duration' | 'allDay' | 'deadline' | 'subtasks' | 'recurrence' | 'reminders'
  >
>

export type ImportReport = Result & {
  items: { title: string; start: string; allDay: boolean; repeats: boolean }[]
  existing: number
  skipped: { title: string; reason: string }[]
}

export const entryKey = (e: Entry) => `${e.id}/${e.occurrence}`

export class ApiError extends Error {
  code: string
  constructor(code: string) {
    super(code)
    this.code = code
  }
}

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  let response: Response
  try {
    response = await fetch(`/api${path}`, {
      method,
      headers: body instanceof Blob ? {} : { 'Content-Type': 'application/json' },
      body: body instanceof Blob ? body : body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new ApiError('offline')
  }
  if (!response.ok) {
    const data = await response.json().catch(() => null)
    // 502-504: ters vekil ayakta ama uygulama kapalı (ör. güncelleniyor).
    throw new ApiError(data?.error ?? (response.status >= 502 && response.status <= 504 ? 'offline' : 'internal'))
  }
  return response.status === 204 ? (undefined as T) : response.json()
}

type Target = { occurrence: string; scope: Scope; version: number }

export const api = {
  me: () => call<User>('GET', '/me'),
  login: (email: string, password: string) => call<User>('POST', '/login', { email, password }),
  register: (email: string, password: string, invite: string) => call<User>('POST', '/register', { email, password, invite }),
  changePassword: (current: string, next: string) => call<void>('POST', '/password', { current, next }),
  deleteAccount: (password: string) => call<void>('POST', '/account/delete', { password }),
  keys: () => call<AccessKey[]>('GET', '/keys'),
  createKey: (name: string) => call<{ key: string }>('POST', '/keys', { name }),
  deleteKey: (id: number) => call<void>('DELETE', `/keys/${id}`),
  connections: () => call<Connection[]>('GET', '/connections'),
  disconnect: (id: number) => call<void>('DELETE', `/connections/${id}`),
  appRequest: (query: string) => call<AppRequest>('GET', `/authorize${query}`),
  answerApp: (query: string, allow: boolean) => call<{ redirect: string }>('POST', `/authorize${query}`, { allow }),
  invites: () => call<Invite[]>('GET', '/invites'),
  createInvite: () => call<{ code: string }>('POST', '/invites'),
  deleteInvite: (id: number) => call<void>('DELETE', `/invites/${id}`),
  logout: () => call<void>('POST', '/logout'),
  view: (from: string, to: string, all: boolean) => call<View>('GET', `/view?from=${from}&to=${to}${all ? '&all=1' : ''}`),
  create: (fields: Patch) => call<Result & { id: string }>('POST', '/items', fields),
  edit: (id: string, target: Target, changes: Patch) => call<Result>('PATCH', `/items/${id}`, { ...target, changes }),
  remove: (id: string, target: Target) => call<Result>('DELETE', `/items/${id}`, target),
  setDone: (e: Entry, done: boolean) => call<Result>('POST', `/items/${e.id}/done`, { occurrence: e.occurrence, done }),
  setSubtaskDone: (e: Entry, subtask: string, done: boolean) =>
    call<Result>('POST', `/items/${e.id}/subtasks/${subtask}`, { occurrence: e.occurrence, done }),
  move: (id: string, after: string) => call<Result>('POST', `/items/${id}/move`, { after }),
  restore: (id: string) => call<Result>('POST', `/items/${id}/restore`),
  trash: () => call<Trashed[]>('GET', '/trash'),
  search: (query: string) => call<Entry[]>('GET', `/search?q=${encodeURIComponent(query)}`),
  item: (id: string, occurrence: string) => call<Entry>('GET', `/items/${encodeURIComponent(id)}?occurrence=${encodeURIComponent(occurrence)}`),
  undo: (id: number) => call<Result>('POST', `/undo/${id}`),
  createCategory: (name: string, color: Color) => call<Category>('POST', '/categories', { name, color }),
  updateCategory: (id: string, name: string, color: Color) => call<void>('PUT', `/categories/${id}`, { name, color }),
  deleteCategory: (id: string) => call<void>('DELETE', `/categories/${id}`),
  remindedItems: () => call<{ items: number }>('GET', '/reminders'),
  clearReminders: () => call<Result>('DELETE', '/reminders'),
  resetReminders: () => call<void>('POST', '/reminders/reset'),
  pushKey: () => call<{ key: string }>('GET', '/push'),
  subscribe: (subscription: { endpoint: string; p256dh: string; auth: string }) => call<void>('POST', '/push', subscription),
  unsubscribe: (endpoint: string) => call<void>('DELETE', '/push', { endpoint }),
  testPush: (endpoint: string) => call<void>('POST', '/push/test', { endpoint }),
  importFile: (file: File, commit: boolean) => call<ImportReport>('POST', `/import${commit ? '?commit=1' : ''}`, file),
}
