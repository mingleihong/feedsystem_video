# feedsystem_video_go

基于 Go + Vue 3 的短视频 Feed 系统，含账号、视频、点赞、评论、关注、Feed 流、私信、通知，支持 Redis 缓存、RabbitMQ 异步 Worker、分片上传、SSE 实时推送、Docker Compose 部署。

## 更完整的视频 Feed 流系统项目

[LeoninCS/GCFeed](https://github.com/LeoninCS/GCFeed) 是更为全面完整的视频 Feed 流系统项目，覆盖更丰富的业务能力与工程实践。

## 功能

| 模块 | 功能 |
|------|------|
| 账号 | 注册、登录、Refresh Token、改名、改密、登出、用户资料查看 |
| 视频 | R2 分片直传（5 MiB）、断点续传、封面上传、发布、作者作品、详情缓存、#话题标签 |
| 点赞 | 点赞、取消点赞、是否已赞、已赞列表、RabbitMQ 异步落库、热度更新、SSE 通知 |
| 评论 | 发布、删除、列表、@username 提及通知、RabbitMQ 异步落库、热度更新 |
| 关注 | 关注、取关、粉丝列表、关注列表、粉丝/关注计数、SSE 通知 |
| Feed | 推荐流、关注流、点赞榜、热榜、冷热分离、游标分页、短视频沉浸播放 |
| 私信 | 发送私信、按对端用户查看最近 50 条会话 |
| 通知 | 点赞、评论、关注和提及通知，支持 SSE 实时推送、未读角标、最近通知和已读标记 |
| 工程 | Docker Compose、`start.sh`、API/Worker 拆分运行、限流、pprof、健康检查 |

## Docker Compose 一键启动

在仓库根目录将 `.env.example` 复制为 `.env`，填写 R2 配置。部署到服务器时，为实际访问前端的域名配置[存储桶 CORS](#r2-视频上传)，并启用 `R2_PUBLIC_URL` 对应的公开访问地址。

```bash
docker compose up -d --build
```

访问：
- 前端：`http://localhost:5173`
- 后端 API：`http://localhost:8080`
- RabbitMQ 管理台：`http://localhost:15672`（`admin` / `password123`）

Docker Compose 会读取 `.env`，缺省使用 `feedsystem-dev-secret-key`。生产环境请修改 `JWT_SECRET`。

如果复用含有 `/static/` 媒体链接的旧库，升级前需将对应文件迁移到 R2，并更新数据库中的媒体 URL。

### RabbitMQ 业务交换机升级

API 和 Worker 在建立 RabbitMQ 连接时声明同一套拓扑。`app.events` 按 routing key 分发点赞、评论、关注、热度和时间线事件。业务队列和通知队列独立消费，`dlx.events` 将死信分发到各队列对应的 `.dlx` 队列。

从上一版升级时，可以直接滚动更新 API 和 Worker。新版会先把现有队列绑定到 `app.events`，再启动消费或发布。旧版本在切换期间仍通过旧交换机向这些队列发布。队列名、routing key 和队列参数沿用上一版，已有积压可以继续消费。

确认旧版本发布者全部下线后，可在 RabbitMQ 管理台的 **Exchanges** 页面删除旧交换机 `like.events`、`comment.events`、`social.events`、`video.popularity.events`、`video.timeline.events`。部分队列与旧交换机同名，清理时请在 **Exchanges** 页面操作。带有旧版 `#` 死信绑定或旧队列参数的部署仍适用下节。

### 迁移旧的 RabbitMQ 死信绑定

使用全新 RabbitMQ 数据卷时，启动过程会直接创建精确绑定，可以跳过本节。已有部署需要在维护窗口重建业务队列，让 RabbitMQ 接受新的队列参数。先构建新镜像，暂停发布入口并让消费者处理完积压。

```bash
docker compose build backend worker
docker compose exec -T rabbitmq rabbitmqctl list_queues -p / \
  name consumers messages_ready messages_unacknowledged
```

确认下面列出的业务队列没有待投递或未确认的消息，再停止 `backend` 和 `worker`，并重跑队列检查。消费者数量也归零后才执行重建。已有 `.dlx` 队列及其消息会保留。

```bash
docker compose stop backend worker
docker compose exec -T rabbitmq rabbitmqctl list_queues -p / \
  name consumers messages_ready messages_unacknowledged
```

```bash
(
  set -e
  for queue in social.events like.events comment.events video.popularity.events \
    notification.social notification.like notification.comment video.timeline.update.queue; do
    docker compose exec -T rabbitmq rabbitmqctl delete_queue -p / \
      "$queue" --if-empty --if-unused
  done
  docker compose up -d --no-deps backend worker
)
```

启动后检查 `dlx.events` 的绑定。确认每个 `.dlx` 队列都已用自己的队列名作为绑定键，再到 RabbitMQ 管理台的 **Exchanges → dlx.events → Bindings**，对旧的 `#` 绑定执行 **Unbind**。解绑完成后即可恢复发布入口。

```bash
docker compose exec -T rabbitmq rabbitmqctl list_bindings -p / \
  source_name destination_name routing_key | awk '$1 == "dlx.events"'
```

## 脚本启动

```bash
./start.sh
```

`start.sh` 默认启动 RabbitMQ、Redis、后端 API、Worker 与前端。常用开关：

```bash
START_FRONTEND=0 ./start.sh       # API + Worker
START_WORKER=0 ./start.sh         # API + 前端
STOP_DOCKER=1 ./start.sh          # 退出时停止脚本拉起的 compose 服务
CONFIG_PATH=configs/config.yaml ./start.sh
```

## 本地开发

```bash
# 启动依赖
docker compose up -d mysql redis rabbitmq

# 后端
cd backend
CONFIG_PATH=configs/config.compose-local.yaml go run ./cmd

# Worker
CONFIG_PATH=configs/config.compose-local.yaml go run ./cmd/worker

# 前端
cd frontend
npm install && npm run dev
```

## CI

GitHub Actions 配置位于 `.github/workflows/ci.yml`，在 Pull Request 以及推送到 `main`、`master` 时运行。

- 后端：Go 1.24.x，执行 `go mod download`、`go vet ./...`、`go test -race -count=1 ./...`
- 前端：Node.js 22，执行 `npm ci`、`npm run build`

## 接口清单

### 账号 `/account`
| 方法 | 路径 | 鉴权 | 说明 |
|------|------|------|------|
| POST | `/register` | 否 | 注册（限流 5次/时/IP） |
| POST | `/login` | 否 | 登录，返回 Access Token（`token`）和 `refresh_token` |
| POST | `/refresh` | 否 | 刷新 access_token（用 refresh_token） |
| POST | `/changePassword` | 否 | 改密码（需旧密码） |
| POST | `/findByID` | 否 | 按 ID 查用户 |
| POST | `/logout` | JWT | 登出（同时失效双 token） |
| POST | `/rename` | JWT | 改名 |

每个账号在 MySQL 的 `accounts` 表中保存一组双 Token。Access Token 有效期为 15 分钟，Refresh Token 有效期为 7 天。鉴权使用 Cache Aside，Redis 的 `v1:auth:access:<account_id>` 只缓存 Access Token 的 SHA-256 摘要，最长保留 30 秒。缓存未命中时查 MySQL 并回填，Redis 不可用时直接查 MySQL。登录、刷新、改名、改密和登出都在 MySQL 提交后删除缓存。

### 视频 `/video`
| 方法 | 路径 | 鉴权 | 说明 |
|------|------|------|------|
| POST | `/publish` | JWT | 发布视频（自动提取 #话题） |
| POST | `/uploadCover` | JWT | 上传封面到 R2，返回公开 URL（JPEG/PNG/WebP，≤10 MiB） |
| POST | `/chunk/init` | JWT | 创建或恢复 R2 分片任务，签发缺失分片的 PUT URL |
| POST | `/chunk/status` | JWT | 通过 R2 ListParts 查询进度，为缺失分片重新签名 |
| POST | `/chunk/complete` | JWT | 校验并合并 R2 分片，返回 `play_url` |
| POST | `/listByAuthorID` | 否 | 按作者查视频 |
| POST | `/getDetail` | 否 | 视频详情缓存 |

### 点赞 `/like`
| 方法 | 路径 | 鉴权 | 说明 |
|------|------|------|------|
| POST | `/like` | JWT | 点赞 |
| POST | `/unlike` | JWT | 取消点赞 |
| POST | `/isLiked` | JWT | 是否已赞 |
| POST | `/listMyLikedVideos` | JWT | 我赞过的视频 |

### 评论 `/comment`
| 方法 | 路径 | 鉴权 | 说明 |
|------|------|------|------|
| POST | `/listAll` | 否 | 评论列表（分页200，按时间升序） |
| POST | `/publish` | JWT | 发布评论（支持 @username 提及） |
| POST | `/delete` | JWT | 删除评论 |

### 关注 `/social`
| 方法 | 路径 | 鉴权 | 说明 |
|------|------|------|------|
| POST | `/follow` | JWT | 关注 |
| POST | `/unfollow` | JWT | 取关 |
| POST | `/getAllFollowers` | JWT | 粉丝列表（含粉丝数） |
| POST | `/getAllVloggers` | JWT | 关注列表（含关注数） |

### Feed `/feed`
| 方法 | 路径 | 鉴权 | 说明 |
|------|------|------|------|
| POST | `/listLatest` | 软鉴权 | 最新视频（游标分页） |
| POST | `/listLikesCount` | 软鉴权 | 点赞排行（复合游标） |
| POST | `/listByPopularity` | 软鉴权 | 热度榜（快照分页） |
| POST | `/listByFollowing` | JWT | 关注流 |

### 通知 `/notification`
| 方法 | 路径 | 鉴权 | 说明 |
|------|------|------|------|
| GET | `/stream?token=<access_token>` | 是 | SSE 实时推送，也支持 `Authorization: Bearer <token>` |
| POST | `/list` | 是 | 最近 50 条通知，包含发送者用户名 |
| POST | `/markRead` | 是 | 传 `id` 标记单条已读，省略 `id` 标记全部已读 |
| POST | `/unreadCount` | 是 | 当前账号的未读通知数 |

### 私信 `/message`
| 方法 | 路径 | 鉴权 | 说明 |
|------|------|------|------|
| POST | `/send` | JWT | 发送私信 |
| POST | `/list` | JWT | 对话列表 |

## 环境变量

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `JWT_SECRET` | `feedsystem-dev-secret-key` | JWT 签名密钥，生产须改 |
| `SERVER_PORT` | `8080` | 后端监听端口 |
| `MYSQL_HOST` / `MYSQL_PORT` | 配置文件值 | MySQL 地址 |
| `MYSQL_USER` / `MYSQL_PASSWORD` | 配置文件值 | MySQL 账号密码 |
| `MYSQL_ROOT_PASSWORD` | `123456` | MySQL root 密码 |
| `MYSQL_DATABASE` | `feedsystem` | MySQL 数据库名 |
| `REDIS_HOST` / `REDIS_PORT` | 配置文件值 | Redis 地址 |
| `REDIS_PASSWORD` | `123456` | Redis 密码 |
| `REDIS_DB` | `0` | Redis DB |
| `RABBITMQ_HOST` / `RABBITMQ_PORT` | 配置文件值 | RabbitMQ 地址 |
| `RABBITMQ_USER` / `RABBITMQ_PASS` | `admin` / `password123` | RabbitMQ 账号 |
| `R2_ACCESS_KEY_ID` / `R2_SECRET_ACCESS_KEY` | — | 对目标存储桶有对象读写权限的 R2 S3 凭据 |
| `R2_BUCKET` / `R2_ENDPOINT` | — | 存储桶名称和账户的 HTTPS S3 API endpoint |
| `R2_PUBLIC_URL` | — | 视频和封面的公开访问地址，支持 HTTPS URL 或主机名 |

将 `.env.example` 复制为与 `docker-compose.yml` 同级的 `.env`。从 `backend/` 本地启动 API 或 Worker 时也读取这份文件。进程已有的环境变量优先于 `.env`，环境变量再覆盖 YAML 配置。

R2 对应 YAML 的 `r2` 节，字段为 `endpoint`、`bucket`、`access_key_id`、`secret_access_key` 和 `public_url`。R2 凭据填写在根目录 `.env` 的 `R2_ACCESS_KEY_ID` 和 `R2_SECRET_ACCESS_KEY` 中。

### R2 图片上传

封面上传使用 multipart 表单的 `file` 字段。后端校验图片类型和大小，将文件写入 R2 存储桶，并返回 `url` 和 `cover_url`，供发布视频时使用。

### R2 视频上传

浏览器按 5 MiB 切分 MP4，最后一片可以更小，总大小上限为 200 MiB。初始化提交 `filename`、`file_size`、整文件的十六进制 MD5（`file_hash`）和有序的分片 MD5（`part_hashes`）。分片编号从 1 开始。浏览器对每个 `pending_parts` 条目的 `url` 直接发起 PUT，并将该条目的 `content_md5` 作为 `Content-MD5` 请求头。签名有效期为 15 分钟。

Redis 保存上传会话 24 小时。同一账号重新选择同一文件可以续传。查询和合并接口接收 `upload_id`。后端从 R2 获取分片大小和 ETag，校验后请求合并，并返回基于 `R2_PUBLIC_URL` 的播放地址。发布接口将播放地址写入 MySQL。

在 R2 存储桶中为实际前端来源配置 CORS，允许 `PUT` 和 `Content-MD5`。下面是本地开发示例，部署时将对应站点的来源添加到 `AllowedOrigins`。播放域名也需要已绑定到存储桶并启用公开读取。 [Cloudflare R2 CORS 文档](https://developers.cloudflare.com/r2/buckets/cors/)

```json
[
  {
    "AllowedOrigins": ["http://localhost:5173", "http://127.0.0.1:5173"],
    "AllowedMethods": ["PUT"],
    "AllowedHeaders": ["Content-MD5"],
    "MaxAgeSeconds": 3600
  }
]
```

## 运维与可观测性

- `GET /healthz` 返回后端健康状态。
- 本地配置默认开启 pprof：API `localhost:6060`，Worker `localhost:6061`。
- 封面和视频存放在同一个 R2 存储桶，公开访问地址由 `R2_PUBLIC_URL` 提供。
- Redis 用于 Token 缓存、视频实体缓存、Feed 时间线、热榜窗口、分片上传会话。
- RabbitMQ 使用业务交换机 `app.events` 和死信交换机 `dlx.events`。`internal/events` 定义事件，`internal/middleware/rabbitmq` 管理连接、拓扑和收发，`internal/worker` 负责处理事件。
