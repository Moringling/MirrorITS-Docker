import type { RepositoryFile } from './api'
import type { ImageEntry } from './images'

export interface ImageTagState {
  loading: boolean
  error: boolean
  tags: string[]
  readme: string
  files: RepositoryFile[]
}

export const TAG_PAGE = 60

export function pullCommand(entry: Pick<ImageEntry, 'host' | 'pullName'>, tag?: string) {
  return `docker pull ${entry.host}/${entry.pullName}${tag ? `:${tag}` : ''}`
}

export function tagCopyKey(id: string, tag: string) {
  return `tag:${id}:${tag}`
}

export function fileUrl(id: string, fileID: number) {
  return `/api/v1/files/${id.split('/').map(segment => encodeURIComponent(segment)).join('/')}?id=${fileID}`
}

export function fileSize(bytes: number) {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}
