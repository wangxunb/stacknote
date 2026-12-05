import type {
  AdminSession,
  AdminStats,
  AdminUser,
  Attachment,
  Bootstrap,
  Category,
  CommentItem,
  ImageUpload,
  ListFilter,
  Paged,
  Tag,
  TutorialDetail,
  TutorialPayload,
  TutorialSummary,
} from './api'

const API_BASE = (import.meta.env.VITE_API_BASE as string | undefined)?.replace(/\/$/, '') ?? ''
let csrfToken = ''

export class ApiError extends Error {
  status: number
  code: string

  constructor(status: number, message: string, code = 'request_failed') {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

async function request<T>(path: string, init: RequestInit = {}, admin = false, signal?: AbortSignal): Promise<T> {
  const headers = new Headers(init.headers)
  if (init.body && !(init.body instanceof FormData) && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }
  if (admin && init.method && init.method !== 'GET' && init.method !== 'HEAD' && csrfToken) {
    headers.set('X-CSRF-Token', csrfToken)
  }
  const response = await fetch(`${API_BASE}${path}`, {
    ...init,
    headers,
    credentials: 'include',
    signal,
  })
  const contentType = response.headers.get('Content-Type') ?? ''
  let payload: any = null
  if (contentType.includes('application/json')) {
    payload = await response.json().catch(() => null)
  }
  if (!response.ok) {
    const message = payload?.error?.message ?? `请求失败（${response.status}）`
    const code = payload?.error?.code ?? 'request_failed'
    if (response.status === 401 && admin) {
      csrfToken = ''
    }
    throw new ApiError(response.status, message, code)
  }
  return (payload?.data ?? payload) as T
}

function queryString(filter: ListFilter): string {
  const params = new URLSearchParams()
  if (filter.category) params.set('category', filter.category)
  if (filter.tag) params.set('tag', filter.tag)
  if (filter.q) params.set('q', filter.q)
  if (filter.sort) params.set('sort', filter.sort)
  if (filter.page) params.set('page', String(filter.page))
  if (filter.page_size) params.set('page_size', String(filter.page_size))
  if (filter.status) params.set('status', filter.status)
  const value = params.toString()
  return value ? `?${value}` : ''
}

function jsonBody(value: unknown): string {
  return JSON.stringify(value)
}

export const publicApi = {
  bootstrap: (signal?: AbortSignal) => request<Bootstrap>('/api/bootstrap', {}, false, signal),
  tutorials: (filter: ListFilter = {}, signal?: AbortSignal) => request<Paged<TutorialSummary>>(`/api/tutorials${queryString(filter)}`, {}, false, signal),
  tutorial: (id: number | string, signal?: AbortSignal) => request<TutorialDetail>(`/api/tutorials/${encodeURIComponent(String(id))}`, {}, false, signal),
  toggleLike: (id: number) => request<{ liked: boolean; likes: number }>(`/api/tutorials/${id}/like`, { method: 'POST' }),
  comments: (id: number, page = 1, perPage = 10, signal?: AbortSignal) => {
    const params = new URLSearchParams({ page: String(page), per_page: String(perPage) })
    return request<{ items: CommentItem[]; total: number; parent_total: number }>(`/api/tutorials/${id}/comments?${params.toString()}`, {}, false, signal)
  },
  createComment: (id: number, payload: { content: string; nickname: string; qq: string; parent_id: number | null; website: string }) => request<{ status: string }>(`/api/tutorials/${id}/comments`, {
    method: 'POST',
    body: jsonBody(payload),
  }),
  attachmentURL: (id: number) => `${API_BASE}/api/attachments/${id}/download`,
}

export const adminApi = {
  async session(): Promise<AdminSession> {
    const session = await request<AdminSession>('/api/admin/session', {}, true)
    csrfToken = session.admin.csrf_token
    return session
  },
  async login(username: string, password: string): Promise<AdminSession> {
    const session = await request<AdminSession>('/api/admin/login', {
      method: 'POST',
      body: jsonBody({ username, password }),
    })
    csrfToken = session.admin.csrf_token
    return session
  },
  async logout(): Promise<void> {
    await request<{ status: string }>('/api/admin/logout', { method: 'POST' }, true)
    csrfToken = ''
  },
  async updateCredentials(payload: { current_password: string; username: string; new_password: string }): Promise<{ admin: AdminUser; password_set: boolean }> {
    const result = await request<{ admin: AdminUser; password_set: boolean }>('/api/admin/credentials', {
      method: 'PUT',
      body: jsonBody(payload),
    }, true)
    csrfToken = result.admin.csrf_token
    return result
  },
  stats: (signal?: AbortSignal) => request<AdminStats>('/api/admin/stats', {}, true, signal),
  tutorials: (filter: ListFilter = {}, signal?: AbortSignal) => request<Paged<TutorialSummary>>(`/api/admin/tutorials${queryString(filter)}`, {}, true, signal),
  tutorial: (id: number, signal?: AbortSignal) => request<TutorialDetail>(`/api/admin/tutorials/${id}`, {}, true, signal),
  createTutorial: (payload: TutorialPayload) => request<TutorialDetail>('/api/admin/tutorials', { method: 'POST', body: jsonBody(payload) }, true),
  updateTutorial: (id: number, payload: TutorialPayload) => request<TutorialDetail>(`/api/admin/tutorials/${id}`, { method: 'PUT', body: jsonBody(payload) }, true),
  deleteTutorial: (id: number) => request<{ status: string }>(`/api/admin/tutorials/${id}`, { method: 'DELETE' }, true),
  categories: (signal?: AbortSignal) => request<Category[]>('/api/admin/categories', {}, true, signal),
  createCategory: (payload: { name: string; description: string; sort_order: number }) => request<Category>('/api/admin/categories', { method: 'POST', body: jsonBody(payload) }, true),
  updateCategory: (id: number, payload: { name: string; description: string; sort_order: number }) => request<{ status: string }>(`/api/admin/categories/${id}`, { method: 'PUT', body: jsonBody(payload) }, true),
  deleteCategory: (id: number) => request<{ status: string }>(`/api/admin/categories/${id}`, { method: 'DELETE' }, true),
  tags: (signal?: AbortSignal) => request<Tag[]>('/api/admin/tags', {}, true, signal),
  createTag: (name: string) => request<Tag>('/api/admin/tags', { method: 'POST', body: jsonBody({ name }) }, true),
  updateTag: (id: number, name: string) => request<{ status: string }>(`/api/admin/tags/${id}`, { method: 'PUT', body: jsonBody({ name }) }, true),
  deleteTag: (id: number) => request<{ status: string }>(`/api/admin/tags/${id}`, { method: 'DELETE' }, true),
  comments: (status: 'pending' | 'published' | 'rejected' | '', page = 1, pageSize = 30, signal?: AbortSignal) => {
    const params = new URLSearchParams({ page: String(page), page_size: String(pageSize) })
    if (status) params.set('status', status)
    return request<Paged<CommentItem>>(`/api/admin/comments?${params.toString()}`, {}, true, signal)
  },
  moderateComment: (id: number, status: 1 | 2) => request<{ status: string }>(`/api/admin/comments/${id}/status`, { method: 'PATCH', body: jsonBody({ status }) }, true),
  replyComment: (id: number, content: string) => request<{ status: string }>(`/api/admin/comments/${id}/reply`, { method: 'POST', body: jsonBody({ content }) }, true),
  deleteComment: (id: number) => request<{ status: string }>(`/api/admin/comments/${id}`, { method: 'DELETE' }, true),
  attachments: (signal?: AbortSignal) => request<Attachment[]>('/api/admin/attachments', {}, true, signal),
  uploadAttachment: (tutorialId: number, file: File) => {
    const form = new FormData()
    form.append('tutorial_id', String(tutorialId))
    form.append('file', file)
    return request<Attachment>('/api/admin/attachments', { method: 'POST', body: form }, true)
  },
  deleteAttachment: (id: number) => request<{ status: string }>(`/api/admin/attachments/${id}`, { method: 'DELETE' }, true),
  attachmentURL: (id: number) => `${API_BASE}/api/admin/attachments/${id}/download`,
  uploadImage: (file: File) => {
    const form = new FormData()
    form.append('image', file)
    return request<ImageUpload>('/api/admin/uploads/images', { method: 'POST', body: form }, true)
  },
}
