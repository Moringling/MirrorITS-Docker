# MirrorITS Docker WebUI

MirrorITS Docker 镜像站的 Web 前端，基于 Vue 3、TypeScript 和 Vite。项目同时提供公开镜像站和管理后台。

## 功能

### 公开站点

- 镜像浏览：按 Docker、Kubernetes 和其他镜像分区展示 Registry 目录。
- 镜像搜索：按名称、描述和标签筛选。
- 标签与拉取命令：查看仓库标签，复制对应的 `docker pull` 命令。
- 站点状态：检查管理 API 和 Registry 的可用性，展示镜像分区统计。
- 站点公告：从后端 `/api/v1/announcements` 读取已发布公告并渲染 Markdown。

### 管理后台

管理后台位于 `/admin`，支持：

- 管理员登录、退出和会话校验。
- 添加镜像：输入 Docker Hub 镜像名称和标签，后台拉取并缓存。
- 编辑镜像简介、分区、项目地址、README 和首页显示状态。
- 创建、删除镜像标签。
- 手动缓存指定标签，查看缓存进度和结果。
- 删除镜像缓存、元数据和补充文件。
- 上传、下载和删除补充文件。
- 新建、编辑、置顶、发布、转为草稿和删除公告。
- 查看镜像和标签的请求统计。
- 查看登录、公告、镜像、标签、缓存和补充文件等操作记录。

站点支持深色/浅色主题和中英文界面。

## 本地开发

环境要求：

- Node.js `>= 22.18.0`
- 已启动的 `backend` 服务

启动后端：

```bash
cd backend
go run ./cmd/server
```

管理 API 默认监听 `127.0.0.1:8080`。如果端口被占用，可以指定其他地址：

```bash
ADMIN_ADDR=127.0.0.1:18080 go run ./cmd/server
```

同时将 `frontend/.env` 中的 `MIRRORITS_API_ORIGIN` 改为相同地址，开发服务器才能正确代理 API 请求。

启动前端：

```bash
cd frontend
npm ci
cp .env.example .env
npm run dev
```

开发服务器默认运行在 <http://127.0.0.1:5173>，并将 `/api` 代理到 `MIRRORITS_API_ORIGIN`。

## 环境变量

| 变量 | 说明 | 默认值 |
| --- | --- | --- |
| `VITE_REGISTRY_HOST` | 拉取命令中使用的 Registry 域名，构建时写入前端产物 | `hub.itstudio.club` |
| `MIRRORITS_API_ORIGIN` | 开发/预览服务器代理 `/api` 的目标地址 | `http://127.0.0.1:8080` |

`VITE_REGISTRY_HOST` 会在构建时写入静态文件，修改后需要重新执行 `npm run build`。`MIRRORITS_API_ORIGIN` 只用于本地开发和预览，不影响生产构建。

## 构建

```bash
cd frontend
npm ci
npm run build
```

构建产物位于 `frontend/dist/`。

## 部署

`dist/` 是纯静态单页应用。Web 服务器需要：

1. 提供 `dist/` 下的静态文件。
2. 将 `/api/` 反向代理到 Go 管理 API。
3. 将 `/status`、`/announcements`、`/admin` 等前端路由回退到 `index.html`。
4. 如需在当前域名拉取镜像，将 `/v2/` 反向代理到 Registry。
5. 为管理 API 保留 `X-Forwarded-Proto`，确保 HTTPS 下的会话 Cookie 正确设置。

Nginx 示例：

```nginx
server {
    listen 80;
    server_name mirror.example.com;

    root /srv/mirrorits-docker/dist;
    index index.html;

    location /api/ {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Host $http_host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        client_max_body_size 200m;
    }

    location /v2/ {
        proxy_pass http://127.0.0.1:5000;
        proxy_http_version 1.1;
        proxy_set_header Host $http_host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_request_buffering off;
        proxy_buffering off;
        client_max_body_size 0;
    }

    location / {
        try_files $uri $uri/ /index.html;
    }
}
```

如果前端和 Registry 使用不同域名，请通过 `VITE_REGISTRY_HOST` 指定镜像拉取地址，并在该域名下将 `/v2/` 代理到 Registry。

## 管理后台

首次部署时创建管理员账号：

```bash
cd backend
go run ./cmd/server -init-admin admin
```

命令会输出随机密码。也可以直接指定密码：

```bash
go run ./cmd/server -init-admin admin -admin-password 'your-password'
```

账号保存在 SQLite 的 `users` 表中。管理接口使用 HttpOnly 会话 Cookie，写请求还需要携带 `X-CSRF-Token`。服务重启后内存中的会话会失效，需要重新登录。

常用后端环境变量：

| 变量 | 说明 | 默认值 |
| --- | --- | --- |
| `ADMIN_ADDR` | 管理 API 监听地址 | `:8080` |
| `REGISTRY_URL` | 本地 Registry 地址 | `http://127.0.0.1:5000` |
| `DB_PATH` | SQLite 数据库路径 | `mirror.db` |
| `MIGRATIONS_DIR` | 数据库迁移目录 | `../migrations` |
| `UPLOAD_DIR` | 补充文件存储目录 | 数据库同级的 `uploads/` |

## 请求统计

后端定时读取 Nginx 的 JSON 访问日志，统计每个镜像标签的请求次数。日志格式需要在 Nginx 的 `http` 配置块中定义：

```nginx
log_format mirror_json escape=json
    '{"time":"$time_iso8601",'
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
- 按镜像、标签和日期写入数据库。
- digest 请求不计入，避免一次多架构镜像拉取被重复统计。

相关环境变量：

| 变量 | 说明 | 默认值 |
| --- | --- | --- |
| `ACCESS_LOG_PATH` | Nginx 访问日志路径 | `/var/log/nginx/mirror.access.log` |
| `STATS_INTERVAL` | 解析间隔，使用 Go duration 格式 | `24h` |

测试时可以设置为 `1m`：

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
| `GET /api/v1/repositories` | 镜像目录与元数据 |
| `GET /api/v1/repositories/{name}` | 镜像标签、元数据和补充文件 |
| `GET /api/v1/files/{name}?id={id}` | 下载补充文件 |
| `GET /api/v1/announcements` | 已发布公告 |
| `GET /api/v1/healthz` | 健康检查 |

管理接口位于 `/api/v1/admin/`，需要登录；写操作还需要 CSRF Token。常用接口包括：

- `/api/v1/admin/repositories`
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

## 目录结构

```text
frontend/
├── public/assets/        # 站点图标和品牌图片
├── src/
│   ├── components/       # 公开页面和管理后台组件
│   ├── locales/          # 中英文文案
│   ├── api.ts            # API 客户端、会话和 CSRF
│   ├── announcements.ts  # 公告加载
│   ├── images.ts         # 镜像分区和描述
│   ├── useCatalog.ts     # 镜像目录加载
│   ├── useHealth.ts      # 站点状态检查
│   └── style.css
├── .env.example
├── index.html
├── package.json
├── tsconfig.json
└── vite.config.ts
```
