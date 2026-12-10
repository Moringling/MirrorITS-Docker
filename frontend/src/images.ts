import type { RepositoryItem } from './api'

export interface ImageEntry {
  id: string
  name: string
  pullName: string
  source: string
  sourceName: string
  host: string
  displayName: string
  shortName: string
  namespace: string
  official: boolean
  descriptionKey: string
  customDescription?: string
  hubUrl: string
}

const descriptionKeys: Record<string, string> = {
  'nginx': 'nginx',
  'httpd': 'httpd',
  'redis': 'redis',
  'mysql': 'mysql',
  'mariadb': 'mariadb',
  'postgres': 'postgres',
  'mongo': 'mongo',
  'mongodb': 'mongo',
  'memcached': 'memcached',
  'rabbitmq': 'rabbitmq',
  'elasticsearch': 'elasticsearch',
  'grafana': 'grafana',
  'prometheus': 'prometheus',
  'node': 'node',
  'python': 'python',
  'golang': 'golang',
  'rust': 'rust',
  'openjdk': 'openjdk',
  'eclipse-temurin': 'eclipseTemurin',
  'php': 'php',
  'ruby': 'ruby',
  'alpine': 'alpine',
  'ubuntu': 'ubuntu',
  'debian': 'debian',
  'busybox': 'busybox',
  'hello-world': 'helloWorld',
  'registry': 'registry',
  'jenkins': 'jenkins',
  'gitea': 'gitea',
  'gitlab': 'gitlab',
  'nextcloud': 'nextcloud',
  'wordpress': 'wordpress',
  'traefik': 'traefik',
  'kube-apiserver': 'kubeApiserver',
  'kube-controller-manager': 'kubeControllerManager',
  'kube-scheduler': 'kubeScheduler',
  'kube-proxy': 'kubeProxy',
  'kubelet': 'kubelet',
  'etcd': 'etcd',
  'coredns': 'coredns',
  'pause': 'pause',
  'metrics-server': 'metricsServer',
  'ingress-nginx': 'ingressNginx',
  'calico': 'calico',
  'flannel': 'flannel',
  'cilium': 'cilium',
  'kube-state-metrics': 'kubeStateMetrics',
}

function sourceUrl(item: RepositoryItem): string {
  if (item.website) return item.website
  const name = item.name
  switch (item.source) {
    case 'docker':
      return item.name.startsWith('library/') || !item.name.includes('/')
        ? `https://hub.docker.com/_/${encodeURIComponent(item.name.split('/').pop() || item.name)}`
        : `https://hub.docker.com/r/${name}`
    case 'ghcr':
      return `https://github.com/${name}`
    case 'quay':
      return `https://quay.io/repository/${name}`
    case 'gcr':
      return `https://console.cloud.google.com/gcr/images/${name.split('/')[0]}/GLOBAL/${name.split('/').slice(1).join('/')}`
    case 'k8s':
      return 'https://kubernetes.io/docs/concepts/containers/images/'
    default:
      return item.website || `https://${item.host}/${name}`
  }
}

export function toImageEntry(item: RepositoryItem): ImageEntry {
  const segments = item.name.split('/').filter(Boolean)
  const shortName = segments[segments.length - 1] || item.name
  const official = item.source === 'docker' && (segments.length === 1 || segments[0].toLowerCase() === 'library')
  const normalized = shortName.toLowerCase()
  return {
    id: item.id,
    name: item.name,
    pullName: item.pullName,
    source: item.source,
    sourceName: item.sourceName,
    host: item.host,
    displayName: official ? shortName : item.name,
    shortName,
    namespace: segments.length > 1 ? segments[0] : 'library',
    official,
    descriptionKey: descriptionKeys[normalized] || 'generic',
    customDescription: item.description || undefined,
    hubUrl: sourceUrl(item),
  }
}

export function pullReference(name: string, tag?: string) {
  return tag ? `${name}:${tag}` : name
}
