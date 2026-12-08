export interface ImageEntry {
  name: string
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

export function toImageEntry(name: string): ImageEntry {
  const segments = name.split('/').filter(Boolean)
  const shortName = segments[segments.length - 1] || name
  const official = segments.length === 1 || segments[0].toLowerCase() === 'library'
  const normalized = shortName.toLowerCase()
  return {
    name,
    displayName: official ? shortName : name,
    shortName,
    namespace: segments.length > 1 ? segments[0] : 'library',
    official,
    descriptionKey: descriptionKeys[normalized] || 'generic',
    hubUrl: official
      ? `https://hub.docker.com/_/${encodeURIComponent(shortName)}`
      : `https://hub.docker.com/r/${name}`,
  }
}

export function pullReference(name: string, tag?: string) {
  return tag ? `${name}:${tag}` : name
}
