import { apiBase, request } from './client'
import type {
  Account, AccountPatch, AccountAction, AuditEntry,
  ManagedPhoto,
  ModerationAction,
  ModerationFilter,
  PhotoInput,
  PublicPhoto,
  SeriesDetail,
  SeriesSummary,
  Viewer,
} from './types'

interface Credentials {
  email: string
  password: string
}

interface StarResult {
  stars: number
  starredByMe: boolean
}

interface ReportResult {
  reportedByMe: boolean
}

export const mapEventsUrl = apiBase + '/events'

function isAccount(value: unknown): value is Account {
  if (!value || typeof value !== 'object') return false
  const row = value as Record<string, unknown>
  return typeof row.id === 'string' && typeof row.name === 'string' && typeof row.email === 'string'
    && (row.role === 'user' || row.role === 'moderator' || row.role === 'admin') && typeof row.banned === 'boolean'
}

function isAuditEntry(value: unknown): value is AuditEntry {
  if (!value || typeof value !== 'object') return false
  const row = value as Record<string, unknown>
  return typeof row.id === 'string' && typeof row.actorId === 'string' && typeof row.targetId === 'string'
    && typeof row.action === 'string' && row.action.length > 0
    && typeof row.createdAt === 'number' && Number.isSafeInteger(row.createdAt)
    && Math.abs(row.createdAt) <= 8640000000000
}

function unexpectedFormat(): never {
  throw new Error('Сервер PhotoMap вернул ответ в неожиданном формате.')
}

export const photoMapApi = {
  async listAccounts(query = '', signal?: AbortSignal, limit = 50, offset = 0): Promise<Account[]> {
    const rows = await request<unknown>(`/admin/users?${new URLSearchParams({ q: query, limit: String(limit), offset: String(offset) })}`, { signal })
    if (!Array.isArray(rows) || !rows.every(isAccount)) unexpectedFormat()
    return rows
  },
  async listAudit(signal?: AbortSignal, limit = 50, offset = 0): Promise<AuditEntry[]> {
    const rows = await request<unknown>(`/admin/audit?${new URLSearchParams({ limit: String(limit), offset: String(offset) })}`, { signal })
    if (!Array.isArray(rows) || !rows.every(isAuditEntry)) unexpectedFormat()
    return rows
  },
  async updateAccount(id: string, body: AccountPatch): Promise<Account> {
    const account = await request<unknown>(`/admin/users/${encodeURIComponent(id)}`, { method: 'PATCH', body })
    if (!isAccount(account)) unexpectedFormat()
    return account
  },
  changeAccountState(id: string, action: AccountAction) {
    const path = `/admin/users/${encodeURIComponent(id)}`
    return request<void>(action === 'delete' ? path : `${path}/${action}`, { method: action === 'delete' ? 'DELETE' : 'POST' })
  },
  getViewer(signal?: AbortSignal) {
    return request<Viewer>('/auth/me', { signal })
  },
  login(body: Credentials) {
    return request<Viewer>('/auth/login', { method: 'POST', body })
  },
  register(body: Credentials & { name: string }) {
    return request<Viewer>('/auth/register', { method: 'POST', body })
  },
  logout() {
    return request<void>('/auth/logout', { method: 'POST' })
  },
  listSeries(signal?: AbortSignal) {
    return request<SeriesSummary[]>('/series', { signal })
  },
  getSeries(id: number, signal?: AbortSignal) {
    return request<SeriesDetail>(`/series/${id}`, { signal })
  },
  getPhoto(id: number, signal?: AbortSignal) {
    return request<PublicPhoto>(`/photos/${id}`, { signal })
  },
  setStar(id: number, starred: boolean) {
    return request<StarResult>(`/photos/${id}/star`, { method: starred ? 'PUT' : 'DELETE' })
  },
  report(id: number) {
    return request<ReportResult>(`/photos/${id}/reports`, { method: 'POST' })
  },
  upload(draft: PhotoInput, image: File) {
    const body = new FormData()
    body.set('image', image)

    for (const [key, value] of Object.entries(draft)) {
      if (value !== null) {
        body.set(key, String(value))
      }
    }

    return request<ManagedPhoto>('/photos', { method: 'POST', body })
  },
  listOwnPhotos(signal?: AbortSignal) {
    return request<ManagedPhoto[]>('/me/photos', { signal })
  },
  removeOwnPhoto(id: number) {
    return request<void>(`/me/photos/${id}`, { method: 'DELETE' })
  },
  listModerationPhotos(filter: ModerationFilter, signal?: AbortSignal, search = '') {
    const query = new URLSearchParams({ query: search })
    if (filter !== 'queue') query.set('status', filter)
    return request<ManagedPhoto[]>(`/moderation/photos?${query}`, { signal })
  },
  getModerationPhoto(id: number, signal?: AbortSignal) {
    return request<ManagedPhoto>(`/moderation/photos/${id}`, { signal })
  },
  editPhoto(id: number, body: Partial<PhotoInput>) {
    return request<ManagedPhoto>(`/moderation/photos/${id}`, { method: 'PATCH', body })
  },
  moderatePhoto(id: number, action: ModerationAction) {
    return request<ManagedPhoto>(`/moderation/photos/${id}/decision`, { method: 'POST', body: { action } })
  },
}
