# MirrorITS Docker WebUI

爱特 Docker 镜像站的前端与管理服务，由[中国海洋大学爱特工作室](https://www.itouc.cn/)开发部署。使用 Vue 3、TypeScript 和 Go，支持镜像展示、公告、使用帮助、数据统计与管理后台，镜像核心由 [distribution](https://github.com/distribution/distribution) 驱动。

## 功能

- 探索镜像：展示 Registry 目录，支持搜索、标签、README 和补充文件查看。
- 镜像搜索：支持按名称、描述和已加载的标签筛选。
- 标签与拉取命令：展开仓库标签，点击标签或按钮即可复制 `docker pull` 命令。
- 站点状态：检查管理 API 与镜像目录的可用性，并展示镜像数量。
- 站点公告：从后端 `/api/v1/announcements` 读取已发布公告并渲染 Markdown。
- 管理后台：`/admin`，支持登录、镜像信息/README/补充文件管理、标签与缓存操作、镜像删除、公告发布与修改、使用帮助页面编辑、请求统计和操作记录。
- 深色/浅色主题和中英文界面。

## 本地开发

先启动 `backend`（默认管理 API 监听 `127.0.0.1:8080`），然后：

```bash
cd frontend
npm ci
npm run dev
```

开发服务器默认运行在 <http://127.0.0.1:5173>，并将 `/api` 代理到 `http://127.0.0.1:8080`。

如果需要修改代理目标或镜像地址：

```bash
cp .env.example .env
# 编辑 VITE_REGISTRY_HOST / MIRRORITS_API_ORIGIN
```

## 构建

```bash
cd frontend
npm ci
npm run build
```

构建产物位于 `frontend/dist/`。

## 部署

`dist/` 是纯静态单页应用。Web 服务器需要：

1. 提供 `dist/` 下的静态文件；
2. 将 `/api/` 反向代理到 Go 管理 API；
3. 将 `/status`、`/announcements`、`/help/`、`/admin` 等前端路由回退到 `index.html`；
4. 将 apex 的 `/v2/` 代理到 Docker Hub 实例，并为每个上游子域名配置独立的 `server`，代理到各自的 Registry 内部端口；
5. `/api/` 需要允许补充文件上传，示例中设置了 200 MB 请求体上限。

Nginx 示例：

```nginx
server {
    listen 80;
    server_name hub.itstudio.club;

    root /srv/mirrorits-docker/dist;
    index index.html;

    location /api/ {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        client_max_body_size 200m;
    }

    location /v2/ {
        proxy_pass http://127.0.0.1:5001;
        proxy_set_header Host $host;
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

# 其他源站子域名只代理 /v2/，例如 GHCR：
server {
    listen 443 ssl http2;
    server_name ghcr.hub.itstudio.club;
    # ssl_certificate / ssl_certificate_key 使用包含 *.hub.itstudio.club 的证书

    location /v2/ {
        proxy_pass http://127.0.0.1:5002;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_request_buffering off;
        proxy_buffering off;
        client_max_body_size 0;
    }
    location / { return 404; }
}
```

前端不再依赖单一的 `VITE_REGISTRY_HOST` 来生成 pull 命令；每个镜像的源站域名由后端 `/api/v1/repositories` 返回，`VITE_REGISTRY_HOST` 只作为 Docker Hub 的兜底默认值。

## 管理后台

首次部署时创建管理员账号（在 `backend/` 目录执行）：

```bash
go run ./cmd/server -init-admin admin
```

命令会输出随机密码；也可以追加 `-admin-password 'your-password'` 指定密码。账号保存在 SQLite 的 `users` 表中，后台地址为 `/admin`。

后台支持：

- 编辑镜像简介、项目地址、README 和是否在首页显示。
- 创建和删除镜像标签；删除标签会删除对应清单，共享清单的其他标签也会失效。
- 手动触发镜像缓存任务，并查看进度与结果。
- 删除整个镜像缓存、元数据和补充文件。
- 上传、下载和删除补充文件。
- 新建、编辑、置顶、发布、转为草稿和删除站点公告。
- 编辑前台“使用帮助”页面内容，支持 Markdown；默认内容为空。
- 查看镜像/标签请求统计。
- 查看登录、公告、镜像、标签、缓存和补充文件等操作记录，支持分页。

补充文件默认保存在数据库文件同级的 `uploads/` 目录，可通过 `UPLOAD_DIR` 覆盖；迁移目录默认是 `../migrations`，可通过 `MIGRATIONS_DIR` 覆盖。管理 API 默认监听 `:8080`，可通过 `ADMIN_ADDR` 覆盖。各源站的 Registry 内部地址由 `backend/sources.yml` 的 `listen` 配置；旧 `config.yml` 回退模式仍可使用 `REGISTRY_URL`。管理接口使用 HttpOnly 会话 Cookie 和 `X-CSRF-Token` 校验写请求；部署在 HTTPS 反向代理后请保留 `X-Forwarded-Proto` 头。

## 维护公告与镜像信息

公告数据不再写在前端代码中。后端通过 `/api/v1/announcements` 返回 `announcements` 表中 `published = 1` 的记录，前端只负责展示、空状态和加载失败重试。

- 公告数据表：`migrations/0002_announcements.sql`。
- 公告读取逻辑：`backend/internal/store/store.go` 的 `ListPublishedAnnouncements`。
- 公开接口：`GET /api/v1/announcements`；管理接口：`/api/v1/admin/announcements`。
- 镜像元数据与补充文件：`migrations/0003_admin.sql`。
- 镜像请求统计：`migrations/0004_image_request_stats.sql`。
- 操作记录：`migrations/0005_audit.sql`，公开管理接口为 `GET /api/v1/admin/audit?page=1`。
- 使用帮助页面：`migrations/0006_site_pages.sql`；公开接口为 `GET /api/v1/pages/help`，管理接口为 `GET/PUT /api/v1/admin/pages/help`。
- 常见镜像描述：`src/images.ts`。
- Docker Hub 兜底拉取地址：`.env` 中的 `VITE_REGISTRY_HOST`，或直接修改 `src/api.ts` 中的默认值；其他源站地址由后端返回。

## 目录结构

```text
frontend/
|-- public/assets/        # 复用 OUC 的图标与品牌资源
|-- src/
|   |-- components/       # 探索镜像、站点状态、公告、管理后台
|   |-- locales/          # 中英文文案
|   |-- api.ts            # Go 管理 API 客户端与会话 CSRF
|   |-- images.ts         # 镜像描述与展示信息
|   `-- useCatalog.ts     # Registry 目录与镜像元数据加载
|-- index.html
|-- package.json
|-- tsconfig.json
`-- vite.config.ts
```
