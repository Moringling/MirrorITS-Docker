export interface SourceInfo {
  id: string
  name: string
  host: string
  default: boolean
}

export interface RepositoryItem {
  id: string
  source: string
  sourceName: string
  host: string
  name: string
  pullName: string
  description: string
  category: string
  website: string
  visible: boolean
  hasReadme: boolean
  fileCount?: number
}

export interface RepositoryDetailSummary {
  name: string
  description: string
  website: string
  visible: boolean
  hasReadme: boolean
}

export interface RepositoriesResponse {
  items: RepositoryItem[]
  repositories: string[]
  details?: RepositoryDetailSummary[]
  sources?: SourceInfo[]
  errors?: { source: string; error: string }[]
  total: number
}

export interface RepositoryFile {
  id: number
  repository: string
  filename: string
  originalName: string
  contentType: string
  sizeBytes: number
  createdAt: string
}

export interface RepositoryMetadata {
  id: string
  name: string
  source: string
  description: string
  readme: string
  website: string
  visible: boolean
  updatedAt: string
}

export interface TagsResponse {
  id: string
  source: string
  sourceName: string
  host: string
  name: string
  pullName: string
  tags: string[]
  metadata?: RepositoryMetadata
  files?: RepositoryFile[]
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

export interface SitePage {
  slug: string
  content: string
  updatedAt: string
}

export interface AdminSession {
  username: string
  csrf: string
}

export interface AdminRepositorySummary extends RepositoryItem {
  metadata: RepositoryMetadata
  fileCount: number
}

export interface AdminRepositoryDetail {
  id: string
  source: string
  sourceName: string
  host: string
  name: string
  pullName: string
  tags: string[]
  metadata: RepositoryMetadata
  files: RepositoryFile[]
}

export interface CacheJob {
  id: string
  source: string
  name: string
  reference: string
  state: 'queued' | 'running' | 'success' | 'failed'
  message: string
  error: string
  doneBytes: number
  totalBytes: number
  startedAt: number
  finishedAt: number
}

export interface ImageRequestStat {
  repository: string
  source: string
  reference: string
  count: number
  lastRequestedAt: string
}

export interface ImageRequestStatsResponse {
  stats: ImageRequestStat[]
  total: number
  requests: number
  repositories: number
  references: number
  from: string
  to: string
  truncated: boolean
}

export interface AuditEntry {
  id: number
  username: string
  action: string
  target: string
  result: string
  created: number
}

export interface AuditPage {
  items: AuditEntry[]
  page: number
  pageSize: number
  total: number
  totalPages: number
}

export class ApiError extends Error {
  constructor(public code: string, public status: number) {
    super(code)
  }
}

let csrf = ''
export function setSession(value: AdminSession | null) {
  csrf = value?.csrf ?? ''
}
export const jsonBody = (value: unknown) => JSON.stringify(value)

export async function api<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers)
  if (options.body && !(options.body instanceof FormData)) headers.set('Content-Type', 'application/json')
  if (options.method && !['GET', 'HEAD'].includes(options.method) && csrf) headers.set('X-CSRF-Token', csrf)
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
