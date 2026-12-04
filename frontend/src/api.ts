export interface RepositoriesResponse {
  repositories: string[]
  total: number
}

export interface TagsResponse {
  name: string
  tags: string[]
}

export interface Announcement {
  id: number
  title: string
  body: string
  published: boolean
  pinned: boolean
  date: string
  createdAt: string
  updatedAt: string
}

export interface AnnouncementsResponse {
  announcements: Announcement[]
  total: number
}

export class ApiError extends Error {
  constructor(public code: string, public status: number) {
    super(code)
  }
}

export async function api<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers)
  if (options.body && !(options.body instanceof FormData)) headers.set('Content-Type', 'application/json')
  let response: Response
  try {
    response = await fetch(`/api/v1${path}`, { ...options, headers, credentials: 'same-origin' })
  } catch (error) {
    if ((error as Error).name === 'AbortError') throw error
    throw new ApiError('NETWORK_ERROR', 0)
  }
  const data = await response.json().catch(() => ({ code: 'INVALID_RESPONSE' }))
  if (!response.ok) throw new ApiError(data.code || data.error || 'INTERNAL_ERROR', response.status)
  return data as T
}

export function repositoryPath(name: string) {
  return name.split('/').map(segment => encodeURIComponent(segment)).join('/')
}

export async function checkHealth(): Promise<number> {
  const started = performance.now()
  const controller = new AbortController()
  const timer = window.setTimeout(() => controller.abort(), 8000)
  try {
    const response = await fetch('/api/v1/healthz', {
      cache: 'no-store',
      credentials: 'same-origin',
      signal: controller.signal,
    })
    if (!response.ok) throw new ApiError('HEALTH_CHECK_FAILED', response.status)
    return Math.max(0, Math.round(performance.now() - started))
  } finally {
    window.clearTimeout(timer)
  }
}

export const registryHost = ((import.meta.env.VITE_REGISTRY_HOST as string | undefined) || 'hub.itstudio.club').replace(/\/+$/, '')
export const mainMirrorSite = 'https://mirrors.app.itstudio.club/'
