# MirrorITS Docker

爱特开源软件镜像站 Docker 站的前端与管理服务，由[中国海洋大学爱特工作室](https://www.itouc.cn/)开发部署。使用 Vue 3、TypeScript 和 Go，支持镜像拉取、在线浏览、使用帮助、流量统计与管理后台，镜像功能由 [distribution](https://github.com/distribution/distribution) 驱动。

## 功能

### 镜像站

- 从 Docker Hub、GHCR、Quay、registry.k8s.io、GCR 等多个上游源站拉取镜像并缓存到本地 Registry。
- 每个源站使用独立子域名，例如 `ghcr.hub.itstudio.club`。
- 按 Docker、Kubernetes 和其他镜像分区浏览镜像目录。
- 按名称、描述和标签搜索镜像。
- 查看镜像标签并复制对应的 `docker pull` 命令。
- 查看站点状态、管理 API 和 Registry 可用性。
- 展示已发布公告，支持 Markdown。
- 支持深色/浅色主题和中英文界面。

### 管理后台

管理后台位于 `/admin`，支持：

- 管理员登录、退出和会话校验。
- 添加镜像：选择上游源站，输入镜像名称和标签，后台拉取并缓存。
- 编辑镜像简介、分区、项目地址、README 和首页显示状态。
- 创建、删除镜像标签。
- 手动缓存指定标签，查看缓存进度和结果。
- 删除镜像缓存、元数据和补充文件。
- 上传、下载和删除补充文件。
- 新建、编辑、置顶、发布、转为草稿和删除公告。
- 查看镜像和标签的请求统计。
- 查看登录、公告、镜像、标签、缓存和补充文件等操作记录。

## 项目结构

```text
.
├── backend/              # Go 服务：Registry、管理 API、统计和审计
│   ├── cmd/server/       # 服务入口
│   ├── internal/admin/   # 管理 API 与认证
│   ├── internal/client/  # Registry 客户端
│   ├── internal/source/  # 多源站配置与 distribution 实例
│   ├── internal/stats/   # 访问日志统计
│   ├── internal/store/   # SQLite 数据访问
│   ├── config.example.yml # 兼容旧部署的单源配置
│   ├── sources.example.yml # 多源站配置示例
│   └── go.mod
├── frontend/             # Vue 3 + TypeScript + Vite 前端
│   ├── public/assets/    # 站点图标和品牌图片
│   ├── src/components/   # 公开页面和管理后台组件
│   ├── src/locales/      # 中英文文案
│   ├── src/api.ts        # API 客户端、会话和 CSRF
│   └── vite.config.ts
├── migrations/           # SQLite 数据库迁移
└── README.md
```

## 环境要求

- Go 1.27 或更高版本（`go.mod` 指定 1.27.4，支持自动下载工具链）
- Node.js `>= 22.18.0`
- Nginx（生产环境，可选但推荐）

SQLite 使用纯 Go 驱动，不需要单独安装 SQLite。

## 本地开发

### 1. 启动后端

```bash
cd backend
cp sources.example.yml sources.yml
mkdir -p /var/lib/registry/sources/{docker,ghcr,quay,k8s,gcr}
go run ./cmd/server
```

`sources.yml` 描述每个上游源站、子域名、缓存目录和内部监听端口。默认示例包含 Docker Hub、GHCR、Quay、registry.k8s.io 和 GCR：

- Docker Hub：`hub.itstudio.club` → `127.0.0.1:5001`
- GHCR：`ghcr.hub.itstudio.club` → `127.0.0.1:5002`
- Quay：`quay.hub.itstudio.club` → `127.0.0.1:5003`
- Kubernetes：`k8s.hub.itstudio.club` → `127.0.0.1:5004`
- GCR：`gcr.hub.itstudio.club` → `127.0.0.1:5005`
- 管理 API 监听：`:8080`

如果没有 `sources.yml`，服务会回退到旧的 `config.yml`，只启动 Docker Hub 一个源站。

如果管理 API 端口被占用，可以指定其他地址：

```bash
ADMIN_ADDR=127.0.0.1:18080 go run ./cmd/server
```

部署在 Nginx 后面时，建议把所有源站的 `listen` 都设置为 `127.0.0.1:<端口>`，避免 Registry 直接暴露。

### 2. 初始化管理员

首次运行时创建管理员账号：

```bash
cd backend
go run ./cmd/server -init-admin admin
```

命令会输出随机密码。也可以直接指定密码：

```bash
go run ./cmd/server -init-admin admin -admin-password 'your-password'
```

账号保存在 SQLite 的 `users` 表中。

### 3. 启动前端

```bash
cd frontend
npm ci
cp .env.example .env
npm run dev
```

开发服务器默认运行在 <http://127.0.0.1:5173>，并将 `/api` 代理到 `MIRRORITS_API_ORIGIN`。

如果后端使用 `127.0.0.1:18080`，需要同步修改 `frontend/.env`：

```env
MIRRORITS_API_ORIGIN=http://127.0.0.1:18080
```

## 配置

### 前端环境变量

| 变量 | 说明 | 默认值 |
| --- | --- | --- |
| `VITE_REGISTRY_HOST` | Docker Hub 的兜底域名；其他源站域名由后端 API 返回 | `hub.itstudio.club` |
| `MIRRORITS_API_ORIGIN` | 开发/预览服务器代理 `/api` 的目标地址 | `http://127.0.0.1:8080` |

`VITE_REGISTRY_HOST` 会在构建时写入静态文件，修改后需要重新执行 `npm run build`。`MIRRORITS_API_ORIGIN` 只用于本地开发和预览，不影响生产构建。

### 后端环境变量

| 变量 | 说明 | 默认值 |
| --- | --- | --- |
| `ADMIN_ADDR` | 管理 API 监听地址 | `:8080` |
| `SOURCES_CONFIG` | 多源站配置文件路径 | `sources.yml` |
| `PUBLIC_REGISTRY_HOST` | 旧 `config.yml` 回退模式下 Docker Hub 的公网域名 | `hub.itstudio.club` |
| `REGISTRY_URL` | 旧 `config.yml` 回退模式下默认源的内部地址 | `http://127.0.0.1:5000` |
| `DB_PATH` | SQLite 数据库路径 | `mirror.db` |
| `MIGRATIONS_DIR` | 数据库迁移目录 | `../migrations` |
| `UPLOAD_DIR` | 补充文件存储目录 | 数据库同级的 `uploads/` |
| `ACCESS_LOG_PATH` | Nginx JSON 访问日志路径 | `/var/log/nginx/mirror.access.log` |
| `STATS_INTERVAL` | 访问日志解析间隔，使用 Go duration 格式 | `24h` |

数据库迁移会在后端启动时自动执行。

### 多源站配置

每个源站对应一个独立的 distribution pull-through cache 实例，使用独立存储目录和内部端口。源站配置支持 `${ENV_VAR}` 环境变量替换，建议把凭据放在 systemd 环境变量或单独的 env 文件中。

```yaml
sources:
  - id: ghcr
    name: GitHub Container Registry
    host: ghcr.hub.itstudio.club
    remoteurl: https://ghcr.io
    username: ${GHCR_USERNAME}
    password: ${GHCR_TOKEN}
    ttl: 168h
    storage_root: /var/lib/registry/sources/ghcr
    listen: 127.0.0.1:5002
```

- `id` 是内部唯一标识，只能使用小写字母、数字和短横线。
- `host` 是对外拉取使用的子域名，必须在 Nginx 中配置对应 `server_name`。
- `storage_root` 和 `listen` 每个源站必须唯一。
- `ttl` 默认 `168h`，设置为 `0` 表示永不过期。
- 私有源可使用 `username/password`，或通过 `credential_helper` 调用 `docker-credential-*` 命令。
- `public: false` 只会从公开目录和公开 API 中隐藏该源；如果源站包含私有镜像，仍需在 Nginx/网络层限制对应子域名，或只允许管理员预缓存。
- 源站配置修改后需要重启后端服务。

## 构建与部署

### 构建后端

```bash
cd backend
go build -o /usr/local/bin/mirror-its-server ./cmd/server
```

### 构建前端

```bash
cd frontend
npm ci
npm run build
```

构建产物位于 `frontend/dist/`。

### systemd 示例

```ini
[Unit]
Description=MirrorITS Docker registry mirror
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=/srv/mirrorits-docker/backend
Environment=ADMIN_ADDR=127.0.0.1:18080
Environment=STATS_INTERVAL=24h
ExecStart=/usr/local/bin/mirror-its-server
Restart=on-failure
RestartSec=3
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
```

启用服务：

```bash
systemctl daemon-reload
systemctl enable --now mirror-its
```

### Nginx 示例

```nginx
# /etc/nginx/snippets/mirror-registry.conf
proxy_http_version 1.1;
proxy_set_header Host $host;
proxy_set_header X-Real-IP $remote_addr;
proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
proxy_set_header X-Forwarded-Proto $scheme;
proxy_request_buffering off;
proxy_buffering off;
client_max_body_size 0;
```

```nginx
server {
    listen 443 ssl http2;
    server_name hub.itstudio.club;

    ssl_certificate     /etc/letsencrypt/live/hub.itstudio.club/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/hub.itstudio.club/privkey.pem;

    root /srv/mirrorits-docker/dist;
    index index.html;

    location /api/ {
        proxy_pass http://127.0.0.1:18080;
        proxy_http_version 1.1;
        proxy_set_header Host $http_host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        client_max_body_size 200m;
    }

    location /v2/ {
        proxy_pass http://127.0.0.1:5001;
        include snippets/mirror-registry.conf;
    }

    location / {
        try_files $uri $uri/ /index.html;
    }
}

# 其余源站只开放 /v2/，管理 API 留在 apex。
server {
    listen 443 ssl http2;
    server_name ghcr.hub.itstudio.club;
    ssl_certificate     /etc/letsencrypt/live/hub.itstudio.club/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/hub.itstudio.club/privkey.pem;

    location /v2/ {
        proxy_pass http://127.0.0.1:5002;
        include snippets/mirror-registry.conf;
    }
    location / { return 404; }
}
```

Quay、Kubernetes、GCR 的 `server` block 与 GHCR 相同，只需替换 `server_name` 和内部端口（`5003`、`5004`、`5005`），并把 `server_name` 加入证书的 SAN 或使用 `*.hub.itstudio.club` 通配符证书。

部署要点：

- 将 `frontend/dist/` 复制到 Web 根目录。
- 将 `/api/` 代理到管理 API。
- apex 的 `/v2/` 代理到 Docker Hub 实例，其他子域名代理到各自的 distribution 实例。
- 将 `/status`、`/announcements`、`/admin` 等前端路由回退到 `index.html`。
- 为管理 API 保留 `X-Forwarded-Proto`，确保 HTTPS 下的会话 Cookie 正确设置。
- 为 Registry 关闭请求缓冲，避免大镜像层传输受影响。
- 证书需要覆盖 `hub.itstudio.club` 和 `*.hub.itstudio.club`；通配符不覆盖 apex，建议使用包含两者的 SAN 证书。

### 更新部署

```bash
cd /srv/mirrorits-docker
git pull

cd backend
go build -o /usr/local/bin/mirror-its-server ./cmd/server
systemctl restart mirror-its

cd ../frontend
npm ci
npm run build
rm -rf /srv/mirrorits-docker/dist
cp -a dist /srv/mirrorits-docker/dist
chmod -R a+rX /srv/mirrorits-docker

# 修改 sources.yml 或凭据环境变量后需要重启后端
systemctl restart mirror-its

nginx -t
systemctl reload nginx
```

## 请求统计

后端定时读取 Nginx 的 JSON 访问日志，统计每个镜像标签的请求次数。日志格式需要在 Nginx 的 `http` 配置块中定义：

```nginx
log_format mirror_json escape=json
    '{"time":"$time_iso8601",'
    '"host":"$host",'
    '"remote_addr":"$remote_addr",'
    '"method":"$request_method",'
    '"uri":"$uri",'
    '"status":$status,'
    '"bytes":$body_bytes_sent,'
    '"request_time":$request_time,'
    '"user_agent":"$http_user_agent"}';
```

在站点配置中启用：

```nginx
access_log /var/log/nginx/mirror.access.log mirror_json;
```

统计规则：

- 统计状态码为 2xx 的 `GET` 和 `HEAD /v2/<镜像>/manifests/<标签>` 请求。
- 通过日志中的 `host` 字段区分源站；没有 `host` 的旧日志按默认 Docker Hub 处理。
- 按源站、镜像、标签和日期写入数据库。
- digest 请求不计入，避免一次多架构镜像拉取被重复统计。

测试时可以将解析间隔设为 1 分钟：

```bash
STATS_INTERVAL=1m go run ./cmd/server
```

管理接口：

```text
GET /api/v1/admin/stats?days=7&q=nginx
```

## 数据与接口

公开接口：

| 接口 | 说明 |
| --- | --- |
| `GET /api/v1/sources` | 已启用的上游源站和公网域名 |
| `GET /api/v1/repositories` | 镜像目录与元数据，包含源站和 pull 域名 |
| `GET /api/v1/repositories/{id}` | 镜像标签、元数据和补充文件；`id` 形如 `ghcr~owner/image` |
| `GET /api/v1/files/{name}?id={id}` | 下载补充文件 |
| `GET /api/v1/announcements` | 已发布公告 |
| `GET /api/v1/healthz` | 健康检查 |

管理接口位于 `/api/v1/admin/`，需要登录；写操作还需要 CSRF Token。常用接口包括：

- `/api/v1/admin/repositories`
- `/api/v1/admin/sources`
- `/api/v1/admin/announcements`
- `/api/v1/admin/stats`
- `/api/v1/admin/audit?page=1`

数据库迁移：

| 文件 | 内容 |
| --- | --- |
| `0001_init.sql` | 基础表 |
| `0002_announcements.sql` | 公告 |
| `0003_admin.sql` | 镜像元数据和补充文件 |
| `0004_image_request_stats.sql` | 请求统计和日志游标 |
| `0005_audit.sql` | 操作记录 |
| `0006_site_pages.sql` | 站点页面 |
| `0007_source_keys.sql` | 旧数据迁移到多源站内部键 |
