import { registryHost, type RepositoryFile } from './api'

export interface ImageTagState {
  loading: boolean
  error: boolean
  tags: string[]
  readme: string
  files: RepositoryFile[]
}

export const TAG_PAGE = 60

export function pullCommand(name: string, tag?: string) {
  return `docker pull ${registryHost}/${name}${tag ? `:${tag}` : ''}`
}

export function tagCopyKey(name: string, tag: string) {
  return `tag:${name}:${tag}`
}

export function fileUrl(name: string, id: number) {
  return `/api/v1/files/${name.split('/').map(segment => encodeURIComponent(segment)).join('/')}?id=${id}`
}

export function fileSize(bytes: number) {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}
