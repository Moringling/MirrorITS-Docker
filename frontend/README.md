# MirrorITS Docker WebUI

MirrorITS Docker 镜像站前端，使用 Vue 3、TypeScript 和 Vite 构建，界面样式、图标与 [OUCMirror-WebUI](../OUCMirror-WebUI) 保持一致。

## 功能

- 探索镜像：按 Docker 镜像、Kubernetes 镜像和其他镜像分区展示 Registry 目录。
- 镜像搜索：支持按名称、描述和已加载的标签筛选。
- 标签与拉取命令：展开仓库标签，点击标签或按钮即可复制 `docker pull` 命令。
- 站点状态：检查管理 API 与镜像目录的可用性，并展示镜像分区统计。
- 站点公告：从后端 `/api/v1/announcements` 读取已发布公告并渲染 Markdown。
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
3. 将 `/status`、`/announcements` 等前端路由回退到 `index.html`；
4. 如需直接在本域名拉取镜像，将 `/v2/` 反向代理到 Registry（默认 `127.0.0.1:5000`）。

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
    }

    location /v2/ {
        proxy_pass http://127.0.0.1:5000;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        client_max_body_size 0;
    }

    location / {
        try_files $uri $uri/ /index.html;
    }
}
```

如果前端与 Registry 使用不同域名，请通过 `VITE_REGISTRY_HOST` 指定实际用于镜像拉取的地址，并在对应域名下将 `/v2/` 代理到 Registry。

## 维护公告与镜像分区

公告不再写在前端代码中。后端通过 `/api/v1/announcements` 返回 `announcements` 表中 `published = 1` 的记录，前端只负责展示、空状态和加载失败重试。后续后台管理页面可以直接复用该数据结构发布、修改和下线公告；写接口和权限校验将随后台页面一起实现。

- 公告数据表：`migrations/0002_announcements.sql`。
- 公告读取逻辑：`backend/internal/store/store.go` 的 `ListPublishedAnnouncements`。
- 公开接口：`GET /api/v1/announcements`。
- 镜像分区规则、常见镜像描述：`src/images.ts`。
- 默认镜像拉取地址：`.env` 中的 `VITE_REGISTRY_HOST`，或直接修改 `src/api.ts` 中的默认值。

## 目录结构

```text
frontend/
|-- public/assets/        # 复用 OUC 的图标与品牌资源
|-- src/
|   |-- components/       # 探索镜像、站点状态、公告页面
|   |-- locales/          # 中英文文案
|   |-- api.ts            # Go 管理 API 客户端
|   |-- images.ts         # 镜像分区与描述
|   `-- useCatalog.ts     # Registry 目录加载
|-- index.html
|-- package.json
|-- tsconfig.json
`-- vite.config.ts
```
