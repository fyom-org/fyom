# fyom — 架构

> **事实来源：**代码。当路由注册（`internal/server/server.go`）、配置结构体
> （`internal/config/config.go` 与 `internal/desktop/config.go`）、领域类型
> （`internal/model/`）与数据库模式（`migrations/`）与本文档（以及 README）
> 不一致时，以代码为准。`docs/history/` 中的历史迁移记录
> （`move-tauri-to-wails.md`、`move-wails-to-mygo.md`、
> `roadmap-2026-12.md` 中的 Production Phases 1–5）描述的是过去的状态，并非
> 当前架构。

## 1. 项目定位

**名称**：fyom（For Your Own Media）
**标语**：轻量、自托管媒体目录——不做服务端转码，不抓取元数据。你带来文件，我们带来
库。

fyom 是一个**媒体目录与资源分发器**，而不是媒体服务器：它导入预先整理好的库
（NFO 边车文件），管理目录/权限/观看状态，并签发有时限的签名 URL，让客户端
直接从源（本地磁盘、S3 或 CDN）串流。服务器从不转码，也从不代理媒体流量。

## 2. 设计原则

1. **不做服务端转码**——播放完全由客户端解码。
2. **不抓取元数据**——假定文件已经由 tinyMediaManager/Kodi 等工具整理并打上
   标签。fyom 是 NFO 元数据的纯*导入器*。
3. **双模式，单一二进制**——`--mode serve`（默认）监听 TCP；
   `--mode desktop` 打开 MyGo 窗口，并通过 `mygo://` 协议在进程内提供同一个
   Chi 路由器。没有边车进程，桌面模式下也没有额外的本地端口。
4. **单二进制部署**——Go 二进制内嵌构建好的 Vue 前端
   （`frontend/embed.go`）；一个二进制，一个 SQLite 文件。
5. **开箱即用，但可拆解**——合理的默认值，最少的配置；库与存储提供方通过管理
   API 在数据库中管理，而不是在 `fyom.yaml` 中。
6. **源文件只读**——fyom 从不修改媒体文件或 NFO 边车文件（至少在 alpha 阶段
   如此）。目录元数据只存在于 fyom 的数据库中；管理员对元数据的修改仅限数据库，
   并会在下一次导入时被覆盖。没有 NFO 回写。

## 3. 运行模式

入口：服务端/桌面为 `cmd/fyom/main.go`，纯客户端移动构建为
`cmd/fyom-mobile/main.go`。仅使用标志：`--mode`（`serve` |
`desktop` | `repair` | `backup`，默认为 `serve`）、`--db-path`、
`--log-level`、`--log-format`、仅修复模式使用的 `--apply` / `--library-id`，
以及仅备份模式使用的 `--backup-path`（必填）。**没有** `serve` 子命令，没有
`--config` 标志，也没有 `--no-ui` 标志。

| 模式 | 命令 | 行为 |
|------|---------|----------|
| 服务器（默认） | `./dist/fyom [--mode serve]` | Chi 路由器 + 内嵌 SPA，监听 `server.host:server.port`（默认 `0.0.0.0:27402`）；库自动刷新调度器；收到 SIGINT/SIGTERM 时优雅关闭 |
| 桌面 | `./dist/fyom --mode desktop` | 默认使用 MyGo 原生 UI 窗口（1280×800，关闭即最小化到托盘，托盘菜单含显示/退出；`internal/desktopui`，包含消费者与管理员页面，通过 `internal/client` 与同一个进程内 Chi 路由器通信；通过内嵌的 libmpv 播放器（`arixbit/mygo-player`）播放，并可回退到外部播放器）。`FYOM_DESKTOP_UI=web` 则选择基于 WebView 内嵌 Vue 的外壳：`internal/desktop.NewHandler` 将 `/api/v1/*` 路由到进程内 Chi 路由器，其余请求路由到内嵌资源；播放通过 Liberika 在页面内运行，并提供由用户操作的外部播放器回退（仅限桌面端） |
| 移动端（Android/iOS） | `task mobile:android` · `task mobile:ios` | 同一网络中 fyom 服务器的客户端：纯客户端入口 `cmd/fyom-mobile` 加 fork 的 libmpv 运行时，通过 `internal/client` 的远程传输访问已保存的多个服务器之一，每个服务器各有会话，本地不建媒体库；不导入内嵌服务器或 Web 前端（见 [mobile-client.md](mobile-client.md)）；安装包为调试签名/未签名的测试产物，不用于应用商店 |
| 修复（一次性） | `./dist/fyom --mode repair [--apply] [--library-id ID] [--db-path …]` | 修复/回填历史遗留的损坏数据（`internal/service.RepairService`），**默认为空运行（dry-run）**；`--apply` 才会写入修复（路径规范化、经文件系统校验的双层嵌套路径纠正、NFO 边车文件回填、合并重复剧集并重新指向剧集及合并用户状态、重新分配孤儿剧集、根据磁盘上的 NFO 刷新标题/唯一 ID）。容器类行的损坏仅报告不修复。可通过 `POST /api/v1/admin/repair` 执行相同操作。幂等；应用之后再次运行会报告零个可修复项 |
| 备份（一次性） | `./dist/fyom --mode backup --backup-path PATH [--db-path …]` | 一致的 SQLite 快照（`VACUUM INTO`，`internal/app/backup.go`），可在服务器运行时安全执行；目标文件不得已存在 |


## 4. 技术层次

| 层次          | 选型                              | 理由                                      |
|----------------|-------------------------------------|------------------------------------------------|
| 语言       | Go 1.27.3                           | 单一二进制，快速，标准库出色              |
| HTTP 框架 | Chi v5                              | 轻量，兼容标准库，可组合     |
| 前端       | Vue 3 + Vite 8 + TypeScript         | 轻量，开发体验优秀，易于内嵌           |
| 桌面外壳  | MyGo v1.0.0-beta.13（纯 Go，无 cgo） | 默认原生 UI（`internal/desktopui`）；当 `FYOM_DESKTOP_UI=web` 时通过系统 WebView + `mygo://` 协议使用 Vue 外壳；窗口/托盘 |
| 页内播放器 | `@aimessoft/liberika-web` | FFmpeg WASM 解封装 + WebCodecs 解码；worker 中的 SoundTouch 变速可在技巧播放速率下保持音高 |
| 数据库       | SQLite，经由 modernc.org/sqlite       | 零配置，基于文件，无 CGO 依赖     |
| 迁移     | 内嵌的 SQL 运行器（`migrations/`） | `0001`–`0029`，无需外部工具   |
| 配置         | Koanf（默认值 < YAML < 环境变量 < 标志） | 多来源，映射到结构体；见 §9           |
| 对象存储 | AWS SDK Go v2（S3）                  | 预签名 URL，CDN 主机替换           |
| 日志        | slog（标准库）                       | 结构化，高性能                         |
| 代码检查        | golangci-lint + ESLint              | 全面，可配置                    |
| 构建          | Taskfile（`task build:backend` 等） | 基于 YAML 的跨平台任务运行器        |

## 5. 项目边界

### fyom **做**什么：

- 通过由上下文驱动的流水线导入预先整理好的媒体库（用户指定一个目录或
  S3 存储桶，fyom 读取 NFO/XML 边车文件）：文件系统快照 → 分类 → 解析 → 协调。
- 为媒体条目（电影、剧集、单集）编目，附带来自边车文件的丰富元数据
  （符合 Jellyfin/Kodi 规范的 NFO，包括评分、唯一 ID、合集、演员/客串演员、
  技术流信息、标志）。
- 签发有时限的签名 URL，用于直接从源串流。`LocalProvider` 通过预签名的
  `/media/{id}/…` 路由提供媒体（支持 Range）；`S3Provider` 返回直接的 S3
  预签名 URL。对于 S3/CDN 源，媒体字节从不被代理。
- 提供 REST API（`/api/v1/`，见 §6）与 Vue 3 Web UI。
- 提供封装同一 UI/路由器的 MyGo 桌面客户端，支持即发即忘的外部播放器播放。
- 用户管理：JWT 认证（bcrypt）、服务端校验的 RBAC（admin/user）、按库的权限、
  观看进度/状态。

### fyom **不做**什么：

- 实时转码（服务器上没有 FFmpeg）。
- 元数据抓取/代理查询（不调用 TMDB/TVDB API）。
- 预告片播放或从 NFO `<trailer>` 建立链接（会解析，但有意不存储、不渲染：
  预告片的值通常是提供方的观看页面而非直接的媒体，并且 fyom 从不抓取或
  盗链远程的图片/媒体引用）。
- 媒体文件探测（没有 ffprobe）。
- 修改磁盘上的媒体文件或 NFO 边车文件（源是只读的，至少在 alpha 阶段
  如此；没有 NFO 回写，也没有分层覆盖）。
- 直播电视/DVR。
- 插件系统。

## 6. API 契约

除非另有说明，所有端点都在 `/api/v1/` 之下。JSON 请求/响应
（`pkg/response` 中的统一信封，带有来自 `pkg/errors` 的稳定 `error_code`）。
路由注册：以 `internal/server/server.go` 为准；下表仅为摘要。

### 公开端点

| 方法 | 路径 | 说明 |
|--------|------|-------------|
| GET | `/api/v1/health`, `/api/v1/version` | 健康检查/构建版本 |
| GET | `/healthz`, `/readyz`, `/version` | 诊断（无前缀） |
| GET | `/api/v1/system/status` | 系统状态（`supported_locales` 等） |
| POST | `/api/v1/system/initialize` | 遗留的首次运行设置端点；不属于正常流程（见下文） |
| POST | `/api/v1/auth/register`, `/api/v1/auth/login` | 注册/登录（JWT） |
| GET | `/api/v1/auth/oidc/config` | OIDC 可用性探测（`enabled`、`display_name`） |
| GET | `/api/v1/auth/oidc/login` | 开始 OIDC 流程（302 重定向到提供方；禁用时返回 404） |
| GET | `/api/v1/auth/oidc/callback` | 提供方回调；带一次性交换码或通用错误标志重定向到登录页 |
| POST | `/api/v1/auth/oidc/exchange` | 用一次性代码兑换会话（载荷与登录相同） |
| POST | `/api/v1/auth/oidc/native/start` | 为环回重定向 URI 开始原生应用流程；返回授权 URL + state（PKCE verifier/nonce 保存在服务端） |
| POST | `/api/v1/auth/oidc/native/finish` | 用 code + state 完成原生流程；返回会话载荷（与登录相同） |

首次运行时**按设计为零用户**——后端不生成任何管理员账户或密码。在尚无用户
时注册是开放的；通过 `/auth/register` 创建的第一个账户成为管理员
（既有的 `Register` 角色规则）。一旦存在任何用户，注册就遵循
`allow_registration` 设置（默认关闭），该设置由 `/system/status` 实际报告
（零用户时 `allow_registration=true`）。没有 `/setup` 路由，也没有桌面端
自动认证会话：桌面模式与浏览器一样进入 `/login`。系统状态 `initialized`
是推导出来的（`userCount > 0` 或遗留设置）；前端将零用户状态视为就绪，
而不是错误。

### 需认证（JWT Bearer；用户记录会对照数据库重新校验）

| 方法 | 路径 | 说明 |
|--------|------|-------------|
| GET | `/api/v1/auth/me` | 当前用户信息 |
| PUT | `/api/v1/auth/me/password` | 修改密码 |
| PUT | `/api/v1/auth/me/preferences` | 语言偏好 |
| GET | `/api/v1/libraries` | 可访问的库 |
| GET | `/api/v1/library` | 列出媒体（分页、可筛选） |
| GET | `/api/v1/library/continue` | 继续观看列表。默认 20 条，按未看完进度的更新时间从新到旧。可选 `limit`（1–100）和 `show_id`（只返回该剧的集）。 |
| GET | `/api/v1/library/by-status` | 按用户状态筛选的媒体 |
| GET | `/api/v1/library/jobs/{id}` | 导入任务状态 |
| GET | `/api/v1/library/{id}/episodes` | 某剧集的各集 |
| GET | `/api/v1/library/{id}` | 单个条目详情 |
| GET/PUT | `/api/v1/media/{id}/progress` | 观看进度（`{position,duration,finished}` 或 `{played:true}`） |
| GET/PUT | `/api/v1/media/{id}/status` | 用户状态（watching/want_to_watch/watched/dropped/none） |
| POST | `/api/v1/library/import` | 触发导入（仅管理员） |
| DELETE | `/api/v1/library/{id}` | 从目录中移除条目（仅管理员） |

没有 `/auth/refresh` 端点。

单例 `guest` 账户（角色 `guest`，迁移 0025）使管理员在设置中开启后
（`guest_enabled`）即可进行匿名只读浏览。它在启动时通过 `EnsureGuest`
以禁用状态植入，永远不能用密码或 OIDC 登录，并且不计入用户数
（首次运行/管理员语义），也不参与批量库授权。没有 Authorization 头时，
认证中间件会注入访客身份（关闭时返回 401，原因为 `guest_disabled`；
无效的令牌永远不会降级为访客），随后 `GET /auth/me` 返回访客资料供前端
探测。访客的库访问权限通过与任何用户相同的 `library_permissions` 行解析
（在权限页面授予）。所有写操作（进度、状态、偏好、密码、外部播放）
都会被 `RequireNotGuest` 对访客拒绝。通用的 `users.disabled` 标志同样会
阻止普通已禁用账户的登录与令牌使用。

### 管理端点（JWT + `RequireAdmin`，位于 `/api/v1/admin` 之下）

统计、导入任务、设置（GET/PUT）、媒体列表/删除、缺失条目列表/删除、
库的 CRUD + `DELETE /libraries/{id}/items`
+ `POST /libraries/{id}/refresh` + `POST /libraries/{id}/check-missing`、
权限（GET/PUT）、存储提供方 CRUD，以及 `POST /repair`（修复历史遗留的
损坏数据，除非 `dry_run:false` / `--apply`，否则为空运行）。
见 `registerAdminRoutes`。

### 预签名媒体（需要签名 URL，而非 JWT）

`RequireValidPresign`（HMAC-SHA256，与路径绑定）授权：

| 方法 | 路径 | 说明 |
|--------|------|-------------|
| GET | `/api/v1/media/{id}/stream` | 媒体文件（支持 Range） |
| GET | `/api/v1/media/{id}/poster` | 海报/缩略图 |
| GET | `/api/v1/media/{id}/backdrop` | 背景图 |
| GET | `/api/v1/media/{id}/logo` | 标志图片 |

## 7. 数据模型

权威模式：`migrations/0001`–`0029`（内嵌，由
`internal/repository` 应用）；Go 类型位于 `internal/model/models.go`。核心
表：

- `users`——UUID、用户名（唯一）、bcrypt 密码、`role`
  （admin/user）、`preferred_language`。
- `media_items`——电影/剧集/单集目录：标题/年份/评分、
  `file_path`（遗留）加上 `root_path`/`primary_path`/`nfo_path`、
  海报/背景/标志路径、`parent_id`（单集 → 剧集）、
  季/集、`provider_id`、`library_id`、状态、丰富的 NFO
  字段（类型、制片厂、演员、唯一 ID、合集、技术流
  信息，以及 0015 的 Jellyfin 扩展列）。变长字段（类型/演员/唯一 ID/字幕语言等）
  在 SQLite 中以 JSON 字符串存储，并在服务端通过 `json_each()`
  成员查询进行过滤（见 `docs/history/roadmap-2026-12.md` 中的
  “架构说明——JSON 存储与查询债务”）。
  同一文件夹中一部电影的多个版本（Jellyfin 风格命名）
  通过 `version_group_id`/`version_label`/`version_is_default`
  分组（迁移 0023）；列表中只显示默认版本，详情响应携带全部版本以供
  选择来源，进度/状态则统一归到默认版本。
- `libraries` + `library_permissions`——由数据库管理的库与
  按库的访问控制。
- `providers`——存储提供方（植入 `local`；S3 等通过管理 API 添加）。
- `user_media_status`——每用户的意向状态；`watch_progress`——
  每用户的播放位置。
- `import_jobs`——导入跟踪，包括 0017 的汇总字段
  （scanned/imported/updated/skipped/warnings/duration）。
- `system_settings`——键/值设置（注册开关、
  `default_locale`、按库的刷新间隔）。

## 8. 目录结构

```
fyom/
├── cmd/fyom/            # main.go (--mode dispatch), desktop.go (MyGo shell)
├── cmd/fyom-mobile/     # 纯客户端 Android/iOS 入口（不含服务端与前端）
├── internal/
│   ├── app/             # Runtime orchestration: serve Run, DesktopRuntime
│   ├── config/          # Server config loading (koanf)
│   ├── discovery/       # mDNS advertise/browse, node identity, candidates
│   ├── desktop/         # In-process handler, static serving, fyom-desktop.json config
│   ├── handler/         # HTTP handlers (auth, media, admin, system, health)
│   ├── middleware/      # Auth (DB-backed), RBAC/permissions, presign, error, logging
│   ├── model/           # Domain types (MediaItem, User, ImportJob, NFO)
│   ├── playback/        # Lean external-player invoker (fire-and-forget)
│   ├── client/          # Go API client for the native desktop UI
│   ├── desktopui/       # MyGo native desktop UI (consumer + admin pages, embedded player)
│   ├── provider/        # MediaProvider interface + Registry (Local, S3)
│   ├── repository/      # Database access layer + migration runner
│   ├── service/         # Business logic (auth, importer pipeline, NFO parser)
│   ├── server/          # HTTP wiring, route registration, static embed serving, scheduler
│   └── version/         # Build-time version variables (ldflags)
├── pkg/
│   ├── errors/          # Error taxonomy (51 codes / 7 domains)
│   ├── locale/          # SupportedLocales single source of truth
│   ├── logger/          # slog setup
│   ├── presign/         # HMAC-SHA256 path-bound URL signer
│   └── response/        # Standard API response envelope (error_code + message)
├── frontend/            # Vue 3 frontend (embed.go embeds dist/)
├── migrations/          # Embedded SQL migrations 0001–0029
├── configs/             # fyom.yaml ONLY (see §9)
├── docs/                # This file, i18n, desktop-config, migration records
├── test/integration/    # Integration tests
├── docker/ scripts/ nix/ build/
├── Taskfile.yml         # Build/dev/test/lint/CI tasks
└── go.mod / go.sum
```

## 9. 配置

### 服务器配置——`configs/fyom.yaml`

仓库中唯一提交的配置文件。当 `<cfgPath>` 为空时（两个入口点均如此），
从 `configs/fyom.yaml` 加载，若不存在则回退到 `./fyom.yaml`。键
（结构体：`internal/config/config.go`）：

```yaml
server:   { host: "0.0.0.0", port: 27402, mode: "release" }
database: { db_path: "./data/fyom.db", max_open_conns: 25, max_idle_conns: 5,
            conn_max_lifetime_seconds: 300 }
auth:     { jwt_secret: "",   # empty = resolved at startup, see below
            token_expiry_hours: 24, presign_expiry_hours: 24 }
log:      { level: "info", format: "json" }
discovery: { enabled: true, name: "" }  # 仅 serve 模式；名称为空时使用主机名
```

- 优先级在代码中实现（权威定义见 `config.Load` 的文档注释）：内置默认值
  < 配置文件（`configs/fyom.yaml`，然后是 `./fyom.yaml`——后者按键逐一
  覆盖前者）< `FYOM_*` 环境变量 < 命令行标志（`--db-path`、`--log-level`、
  `--log-format`），由 `app.Run` / `app.NewDesktopRuntime` 在两种模式下
  应用。环境变量名是键路径按下划线拼接
  （  `FYOM_SERVER_PORT`、`FYOM_LOG_LEVEL`、`FYOM_AUTH_JWT_SECRET`、
  `FYOM_AUTH_TOKEN_EXPIRY_HOURS`、`FYOM_AUTH_PRESIGN_EXPIRY_HOURS`、
  `FYOM_DATABASE_DB_PATH` 等，经由
  `envKeyMap`）；`FYOM_DB_PATH` 是数据库路径的文档化别名，
  在两者同时设置时优先于 `FYOM_DATABASE_DB_PATH`。

- 空的 `database.db_path` ⇒ `<binary-dir>/fyom.db`。
- **JWT 密钥**：没有默认的签名密钥。`resolveJWTSecret`（internal/app）
  在显式配置了密钥时使用它；否则复用持久化在数据库中的随机密钥
  （`system_settings.auth_jwt_secret`），首次使用时生成。过去广为人知的
  默认值（`change-me-in-production`）被视为未配置，因此仍带有它的部署
  在升级时会轮换为持久化的随机密钥（需要重新登录一次；密码不受影响）。
  设置 `FYOM_AUTH_JWT_SECRET` 或 `auth.jwt_secret` 以显式管理/轮换；
  该值永远不会被写入日志。
- 库与存储提供方**不在** YAML 中；它们通过
  `/api/v1/admin/libraries` 与 `/api/v1/admin/providers` 由数据库管理。
- **局域网发现**：`discovery.enabled` 为 true 时，serve 模式会在 TCP
  监听器成功绑定后通过 mDNS 广播 `_fyom._tcp`。TXT 记录包含协议版本、
  持久化的随机节点 ID（迁移 0032）和显示名称（`discovery.name`，为空时
  使用主机名）。桌面运行时在进程内运行，从不广播。设置
  `FYOM_DISCOVERY_ENABLED=false` 可关闭广播；回环和点对点接口会被跳过。
  客户端外壳（`internal/desktopui.LAN`）在服务器页面浏览同一服务。
  手机只使用保存的远程服务器；原生桌面外壳在同一页面内置
  “本机”入口，由内嵌独立运行提供，默认从本机启动并记住上次选择；
  本机与已连接的远程服务器都可以管理。
  `FYOM_DESKTOP_UI=web` 回退仍只运行本地独立壳。扫描只生成候选列表；
  必须由用户添加，并先探测正常的系统状态接口，成功后再保存并连接。
  Android 上由 `internal/discovery/mobileplugin` 使用 `NsdManager`
  浏览，不再走 Go 的原始组播 socket；Android 11+ 无法用它列出网卡。
  iOS 上使用 Network.framework Bonjour
  （`NWBrowser`/`NWConnection`）替代原始组播 socket；应用声明
  `NSLocalNetworkUsageDescription` 与 `_fyom._tcp` Bonjour 服务，
  不需要另外申请组播 entitlement。原生编译与真机 QA 仍受环境限制。


### OIDC 单点登录——`auth.oidc`

可选的单签发方 OIDC 登录：带 PKCE 的授权码流程，ID 令牌通过提供方的
discovery/JWKS 校验（`coreos/go-oidc`）。除非 `enabled` 为 true 且设置了
`issuer`/`client_id`，否则处于禁用状态；禁用时 OIDC 端点表现为 404，
登录页隐藏 SSO 按钮。身份以 `(issuer, sub)` 为键（迁移 0024），登录成功后
签发与密码登录相同的会话 JWT。回调向前端传递一次性交换码，因此会话令牌
绝不会出现在重定向 URL 中。原生桌面 UI 通过一次性环回监听器（RFC 8252）
代理 SSO：`native/start` 将 PKCE verifier、nonce 与重定向 URI 以 state 为键
保存在服务端，并返回供系统浏览器使用的授权 URL；提供方重定向到环回 URI，
`native/finish` 消费只能使用一次的 state，并用代码兑换普通的会话载荷。
只接受纯环回重定向 URI（`127.0.0.1`/`localhost`/`::1`、http，无查询
参数/片段）。

| 键 | 用途 |
|---|---|
| `issuer` | 提供方 discovery 的基础 URL |
| `client_id` / `client_secret` | OAuth 客户端凭据；优先使用环境变量 `FYOM_AUTH_OIDC_CLIENT_SECRET` 而非文件 |
| `redirect_uri` | 在提供方处注册的精确回调 URL（默认：根据请求来源推导，`/api/v1/auth/oidc/callback`） |
| `scopes` | 默认为 `openid`、`profile`、`email` |
| `display_name` | 登录按钮标签后缀（默认 `SSO`） |
| `auto_register` | 首次 OIDC 登录时创建 fyom 用户（默认 true） |
| `link_by_verified_email` | 当已验证的邮箱与现有账户的用户名匹配时进行关联（默认 false） |
| `username_claim` | 首先尝试用作用户名的声明（默认 `preferred_username`；回退链：email、name、由 subject 推导） |
| `admin_claim` / `admin_values` | 在创建用户时授予管理员角色的声明值 |

相同的键可在管理面板（设置页的 OIDC 部分）中管理，以 `oidc_*` 键存储在
`system_settings` 中，并在下次登录时生效，无需重启（提供方 discovery
按 issuer/client/secret 缓存）。优先级从低到高：配置文件、数据库中的面板值，
然后是每次解析时重新读取的 `FYOM_AUTH_OIDC_*` 环境变量，因此环境变量始终
优先于面板。设置 API 说明：`oidc_client_secret` 为只写
（GET 返回 `oidc_client_secret_configured`，空的 PUT 保留已存储的密钥），
issuer/重定向 URI 必须是 http(s) URL，scopes/admin 值在数据库中是字符串
JSON 数组。
### 桌面配置——`fyom-desktop.json`（不在本仓库中）

桌面播放器设置位于仓库之外、`fyom.yaml` 之外。`internal/desktop.LoadConfig("")`
只读取平台用户配置路径（`PlatformConfigPath()`）；当前代码中没有仓库本地的
`configs/fyom-desktop.json` 回退。

- Windows：`%APPDATA%\fyom\fyom-desktop.json`
- macOS：`~/Library/Application Support/fyom/fyom-desktop.json`
- Linux：`${XDG_CONFIG_HOME:-~/.config}/fyom/fyom-desktop.json`

模式（`internal/desktop.Config`）：

```json
{
  "player": {
    "command": "mpv",
    "args": [],
    "allowedRoots": ["/media"]
  }
}
```

文件缺失 ⇒ 使用默认值（不报错）。环境变量覆盖在文件之后应用，且空值
绝不会覆盖文件配置：`FYOM_EXTERNAL_PLAYER`、`FYOM_EXTERNAL_PLAYER_ARGS`
（逗号分隔）、`FYOM_ALLOWED_ROOTS`（使用操作系统路径列表分隔符）。当前
代码中没有对 `FYOM_DESKTOP_CONFIG` 或 `FYOM_MPV_BIN` 的处理。
见 `docs/desktop-config.md`。

## 10. 部署

### 单一二进制（默认）

```bash
task build:backend                 # → dist/fyom (frontend embedded)
./dist/fyom                        # serve mode (default): :27402 + embedded UI
./dist/fyom --mode desktop         # MyGo desktop window, same binary
```

发布包按变体拆分：`fyom-server-...` 压缩包包含服务器二进制 `fyom`
（构建时不带 desktop 标签，直接运行默认为 serve），`fyom-desktop-...`
压缩包包含桌面二进制 `fyom-desktop`（带 desktop 标签；直接运行时通过
`cmd/fyom` 中按可执行文件名分发的方式默认为 desktop，而 `-mode` 可覆盖
任一默认值）。Linux 的 `.deb` 仅限桌面版，macOS 的 `.dmg` 只打包桌面
`.app`。

Go 二进制通过 `frontend/embed.go` 中的 `//go:embed` 内嵌构建好的 Vue
前端。一个二进制，一个 SQLite 文件——无需单独部署前端。没有纯 API/
`--no-ui` 模式：serve 模式总是注册内嵌的静态路由。

### Docker/打包

见 `docker/Dockerfile` 与 `task build:docker`（需要 BuildKit；
缺少 buildx 插件时，Taskfile 会自动从 Nix store 中准备它）。镜像为
**多架构**（`linux/amd64` + `linux/arm64`）：`build-docker` 工作流向
GHCR 推送多架构清单，并在打标签时按架构推送镜像 tarball
（`fyom-<tag>-linux-{amd64,arm64}.tar.gz`）。Dockerfile 从 `$BUILDPLATFORM`
阶段交叉编译（前端与 Go 构建原生运行；只有 Alpine 运行时阶段是目标架构），
服务器构建使用 `-tags server`，而 MyGo 外壳由 `desktop` 构建标签
（`cmd/fyom/desktop.go`）控制启用，从而得到适合 Alpine 运行时的静态链接
二进制。桌面发布产物由 `build-desktop` 工作流构建，并暂存到带标签的
GitHub Releases 中：

| 产物 | 任务 | 产出者 |
|---|---|---|
| Linux 服务器 tarball（`fyom-server-VERSION-linux-ARCH.tar.gz`，二进制 `fyom`；ARCH 为 amd64/arm64） | `FYOM_VARIANT=server task build:tarball` | nix CI 任务（交叉编译，关闭 CGO） |
| Linux 桌面 tarball（`fyom-desktop-VERSION-linux-ARCH.tar.gz`，`fyom-desktop` + 桌面入口 + 图标） | `FYOM_VARIANT=desktop task build:tarball` | nix CI 任务（交叉编译，关闭 CGO） |
| Linux 桌面 `.deb`（`fyom-desktop-VERSION-linux-ARCH.deb`，`/usr/bin/fyom-desktop` + 桌面入口 + 图标） | `task package:linux:deb`（需要 `dpkg-deb`，位于 Nix shell 中） | nix CI 任务（交叉编译，关闭 CGO） |
| macOS 服务器 zip（`fyom-server-VERSION-macos-ARCH.zip`，裸 `fyom` 二进制） | `task package:macos:server` | Linux CI 任务（交叉编译，关闭 CGO） |
| macOS 桌面 zip + dmg（`fyom-desktop-VERSION-macos-ARCH.zip/.dmg`，`fyom.app` 捆绑包） | `task package:macos:app` | Linux CI 任务（交叉编译，关闭 CGO；有打包工具时才生成 dmg） |
| Windows zip（`fyom-server-VERSION-windows-ARCH.zip` / `fyom-desktop-VERSION-windows-ARCH.zip`，各含一个二进制；ARCH 为 x64/arm64） | `FYOM_VARIANT=... task package:windows:zip` | Windows CI 任务（x64 原生构建，arm64 交叉编译，关闭 CGO） |

产物文件名中内嵌 `VERSION`（Taskfile 变量，CI 中来自 git 标签；`.deb`
版本号被规范化为以数字开头）。捆绑包目前**未签名**（没有代码签名/公证——
预计会出现 Gatekeeper/SmartScreen 警告；在 [ROADMAP](ROADMAP.md) 的
“Desktop”条目下跟踪）。

### 安全部署预期

fyom 不内置 TLS，也没有令牌吊销列表；部署加固由运维者负责。

- **暴露面**：桌面应用不绑定任何 TCP 端口（进程内处理器），因此其信任边界是
  本地操作系统用户。serve 模式绑定配置的主机与端口（默认来自 `configs/fyom.yaml` 的
  0.0.0.0:27402）：应将局域网暴露视为仅限可信网络，且绝不要将明文 HTTP 实例
  暴露到公共互联网。serve 模式默认还会通过 mDNS 广播名称和端口；发现到的节点
  只是候选地址，不是可信身份，客户端仍要执行正常的可达性检查和登录。
- **TLS 与反向代理**：在 serve 模式前方的反向代理（例如 Caddy 或 nginx）处终止
  HTTPS。这对页内播放同样是必需的，因为后者需要安全上下文（localhost 或
  HTTPS）。保留 Authorization 头，禁用 `/api/` 的代理缓存，并允许 Range 请求
  与较长的超时，这样通过 fyom 的本地提供方串流才能持续工作。
- **认证边界**：浏览器会话是无状态的 JWT（访问令牌默认 24 小时），每次请求都
  对照数据库重新校验，因此删除用户与角色变更立即生效；修改密码不会吊销现有
  令牌。轮换 `FYOM_AUTH_JWT_SECRET` 会使所有会话立即失效。桌面运行时信任本地
  操作系统用户，而外部播放仅限桌面端（服务器主机绝不会应客户端请求启动
  播放器）。
- **数据安全**：使用 `./dist/fyom --mode backup --backup-path PATH` 备份（一致的
  `VACUUM INTO` 快照，可在服务器运行时安全执行；目标文件不得已存在）。保护
  数据库文件与 `configs/fyom.yaml` 的读取权限：数据库包含密码哈希，以及
  未配置密钥时持久化的 JWT 密钥。
