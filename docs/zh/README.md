<div align="center">
<br />

# fyom - *For Your Own Media*

**轻量、自托管的媒体目录 —— 不转码、不刮削、不折腾。**

[![License](https://img.shields.io/badge/LICENSE-GPL--3.0--only-blue.svg)](LICENSE)
[![Status](https://img.shields.io/badge/Status-Stable-green.svg)]()
[![Go](https://img.shields.io/badge/Go-v1.27+-00add8.svg?logo=go)](https://go.dev)
[![Vue](https://img.shields.io/badge/Vue-v3-42b883.svg?logo=vuedotjs)](https://vuejs.org)
[![MyGo](https://img.shields.io/badge/MyGo-blue)](https://github.com/egoist/mygo)

</div>

---

> ✅ **当前版本**
>
> fyom `v26.12.26` 已于 2026-12-26 发布，是当前最新版本。
> 首个正式版本为 `v26.12.24`（2026-12-24）。
>
> 核心功能已经可用，但随着持续开发，仍可能出现粗糙之处、破坏性变更和细节缺失。
>
> 如果遇到问题，欢迎提交 issue —— 你正在帮助构建这个项目。

---

## fyom 是什么？

**fyom 不是媒体服务器 —— 它是媒体目录和资源调度器。**

你的媒体文件已经整理好了，你的 NFO 元数据也已经打好了标签，fyom 尊重这一点。它不转码，不代理，也不刮削。它只是为你拥有的内容建立目录，然后交给你的媒体播放器一个带时效的签名 URL，让其直接从源站串流。

结果如何？一个漂亮、流畅的媒体库界面，让你**在 3 秒内决定看什么** —— 然后真正开始观看。

**两种模式，一个二进制文件：**

- **服务器/无头模式** —— `./dist/fyom`（默认 `--mode serve`），用浏览器打开 `http://your-server:27402`，搞定。
- **桌面模式** —— 默认使用 MyGo 原生 UI，显示在原生窗口中（包含普通用户页面和管理员页面，不使用 WebView；内置基于 libmpv 的播放器，支持字幕/音轨选择，外部播放器一键即达）。桌面端默认独立运行，也能在同一外壳中添加并切换到网络中的 fyom 服务器；设置 `FYOM_DESKTOP_UI=web` 可切换为仅独立运行的 WebView Vue 外壳（与浏览器中相同的 UI，在支持的情况下进行页面内 Liberika 播放）。

---

## 架构一览

```
┌──────────────────────────────────────────────────────────────────┐
│                                                                  │
│  ┌────────────┐    ┌──────────────┐    ┌──────────────────────┐  │
│  │  Vue 3 UI  │◄──►│  Go Backend  │◄──►│  Liberika Player     │  │
│  │  (embedded)│    │              │    │                      │  │
│  └────────────┘    └──────┬───────┘    └──────────────────────┘  │
│                           │                                      │
└───────────────────────────┼──────────────────────────────────────┘
                            │ SQLite (fyom.db)
                    ┌───────▼───────┐
                    │  Media Items  │
                    │  Users        │
                    │  Libraries    │
                    │  Import Jobs  │
                    └───────────────┘
```

**物有所值的技术选型：**

| 层 | 选型 | 理由 |
|---|---|---|
| 后端 | Go | 单一二进制文件、快速、标准库出色 |
| HTTP | Chi | 轻量、可组合、与标准库兼容 |
| 前端 | Vue   + Vite | 响应式、开发体验优秀、易于嵌入 |
| 桌面 | MyGo   | 纯 Go（无 cgo），默认原生 UI（通过 `FYOM_DESKTOP_UI=web` 使用 Vue 系统 WebView 外壳），窗口/托盘生命周期管理 |
| 数据库 | SQLite (modernc) | 零配置、基于文件、不依赖 CGO |
| 认证 | JWT | 无状态、每次都对数据库重新校验用户、两种模式下均可用 |
| 构建 | Taskfile | 易于使用，一个 `task` 统管一切 |
| i18n | vue-i18n | en、zh、ja —— 无需刷新即可热切换 |

---

## 功能

### ✅ 现已具备

**媒体库与目录**
- 深色主题的海报墙网格，带来真正媒体中心般的观感
- NFO 导入（Kodi / tinyMediaManager 格式）—— 电影、剧集、单集
- 每个条目的元数据：类型、制片公司、演员、剧组、评分、标签、合集
- 符合 Jellyfin 规范的 NFO 标准，包含 13 个扩展数据库列
- 剧集 → 单集的层级结构，支持按季导航
- 带防抖输入和 AbortController 的搜索
- 类型筛选、流派筛选、排序（标题、年份、评分、添加日期）
- 仪表板，包含“继续观看”“想看”“最近添加”等行（CSS scroll-snap 水平滚动）
- 媒体详情页：沉浸式背景图、带标签的详细信息（流派、导演、编剧、制片公司、国家、标签、各来源评分）、带本地化演员缩略图的演职员照片、客串演员、外部 ID 链接（IMDb/TMDB/TVDB）、技术元数据
- Logo 渲染（自动发现 clearlogo.png / logo.png）
- 同一部电影的多个版本（Jellyfin 风格），详情页/播放页提供版本选择器

**播放**
- Liberika（WASM）浏览器内播放器：通过 FFmpeg WASM 解复用原始 MKV + WebCodecs 解码，通过 libass 支持 ASS 字幕/字体（serve/browser 模式）；在工作线程中通过 SoundTouch 变速实现保持音高的快进播放速率（`@fyom-org/liberika-web`，liberika 的 fyom-org 分支构建）
- 剧集连播流程：播放结束后自动跳转到下一集，播放器控件和单集详情页中都提供上一集/下一集按钮
- 播放器画布上的触摸手势：横向滑动调节进度（拖动时预览，松手后跳转），左半边竖向滑动调节亮度（变暗遮罩），右半边调节音量，长按临时提升播放速度；在手持设备上全屏会隐藏系统栏、锁定横屏、画面延伸到挖孔下方，并在下一集保持全屏
- 在桌面播放器上滚动鼠标滚轮或触摸板可调节音量
- 桌面播放：原生桌面 UI 在内置的基于 libmpv 的播放器中播放本地文件和流式（S3）来源（字幕/音轨选择、章节、续播位置回写），也可以改用检测到的外部播放器（mpv/VLC 一类）打开任意条目，并沿用已保存的续播位置；当 `FYOM_DESKTOP_UI=web` 外壳的 WebView 缺少 WebCodecs（例如 Linux WebKitGTK）或编解码器不受支持时，会回退到外部播放器 —— 仅限桌面运行时，服务器宿主永远不会启动它
- 能力探测（Worker + OffscreenCanvas）预先诊断页面内播放的支持情况，而不是在播放中途失败
- 预签名 URL（HMAC-SHA256，与路径绑定的签名）—— 支持 S3、本地磁盘、CDN
- 观看进度跟踪，并自动流转状态（无 → 正在观看 → 已观看）

**访问控制**
- JWT 认证，密码使用 bcrypt 哈希
- RBAC：Admin / User 角色在服务器端强制执行（不在客户端存储角色）
- 按媒体库的访问控制，配有实用的 UI
- 可选的 OIDC 单点登录（浏览器模式、Web 桌面外壳，以及通过回环回调的原生桌面 UI —— 配置项 `auth.oidc`，参见 docs/ARCHITECTURE.md 第 9 节）
- 可选的只读访客浏览（默认禁用；由管理员在“设置”中启用，并在“权限”中授予媒体库权限；启用后，两个登录页面都会提供访客入口）
- 每次管理员导航都通过 API 校验 RBAC 路由守卫
- 首次运行自注册：在没有任何用户时，`/register` 开放，
  首个注册的账号自动成为管理员

**导入流水线**
- 上下文驱动的扫描流水线：文件系统快照 → 分类 → 解析 → 对账；通过预解析签名跳过未变化非版本候选的 NFO 读取
- 普通媒体按批次提交，扫描期间即可见；Web 和原生 Library 在活跃导入期间刷新已加载内容，并在任务结束后再次收敛
- 重复导入是幂等的（INSERT OR IGNORE，配合稳定的剧集 ID）
- 分组/容器目录遍历
- 导入任务进度实时轮询（scaleX 进度条）
- 自动刷新计划（手动 / 每小时 / 6 小时 / 每天 / 每周）

**管理**
- 专用的 `/admin` 布局（在视觉上与用户体验解耦）
- 系统健康总览：响应式指标、导入与存储状态，以及保留活跃任务的导入历史确认清除
- 提供商管理（CRUD、启用/禁用）
- 用户管理（列表、升级/降级、删除、最后一名管理员保护）
- 媒体库 CRUD，带缺失条目检测
- 旧数据修复（`./dist/fyom --mode repair`，默认 dry-run；使用 `--apply` 写入）—— 修复重复的剧集、过期的路径，以及旧版导入器缺陷导致的不良 NFO 派生 ID
- 设置页面（注册开关、系统默认语言、按媒体库的自动刷新）

**国际化**
- 3 种语言环境：English、简体中文（中文）、日本語（日本語）
- 随语言环境变化的日期/时间/时长/数字/文件大小格式
- 由后端驱动的动态 `supported_locales`
- 带国旗图标、键盘导航和 ARIA 语义的语言切换器
- 无需刷新页面 —— 通过 vue-i18n 热切换

**桌面运行时**
- MyGo 系统托盘，支持关闭到托盘（关闭窗口即隐藏）以及从托盘菜单真正退出的流程
- 原生 UI（`internal/desktopui`）通过进程内 Chi 路由器（`internal/client.NewInProcess`）访问内嵌独立运行时，并通过 HTTP 访问已保存的远程服务器 —— 没有 WebView、没有 sidecar 进程、本地模式没有本地 TCP 端口；`FYOM_DESKTOP_UI=web` 则通过 `mygo` 协议方案在进程内提供仅本地独立运行的 WebView 外壳
- Web 外壳的请求在 `mygo://localhost/` 保持同源（仅限 Web 外壳）

**安全**
- 完全移除了 localStorage 中的角色 —— 所有管理员检查都使用由服务器端填充的 Pinia store
- 用于桌面 WebView 的 CORS 中间件（chi 预检修复）
- 严格的静态资源回退（对资源请求的 404 不返回 HTML）
- 带哈希的资源使用不可变缓存，HTML 使用 `no-cache`

### 🚧 即将推出

- 计划中的工作请参见 [ROADMAP](docs/ROADMAP.md)，已发布的变更请参见
  [CHANGELOG](CHANGELOG.md)
- 移动端客户端已发布：Android 与 iOS 应用连接同一网络中的 fyom
  服务器；自 `v26.12.24` 起移动端为纯客户端包（不含内嵌服务器和
  Web 前端）

---

## 快速开始

### 前置条件

- **Go** 1.27+
- **Bun**（包管理器和脚本运行器；由 `nix develop` 提供）+ **Node.js ≥26**（部分构建脚本直接调用 `node`）
- **MyGo 桌面前置条件**（仅限 Linux）：GTK 4（`nix develop` 已提供；WebKitGTK 6.0 仅 `FYOM_DESKTOP_UI=web` 外壳需要；打包的桌面构建捆绑了自包含的 libmpv 运行时，而对于从源码运行，`task desktop:mpv-lib` 会将固定版本的捆绑包下载到 `.mygo/native` —— 否则播放将回退到外部播放器）
- **Task** —— `go install github.com/go-task/task/v3/cmd/task@latest`
- **Nix（可选但推荐）** —— <https://nixos.org>（使用 `nix develop` 进入完整的开发环境）
  Nix 开发 shell 支持 Linux（amd64/arm64）和 Apple Silicon；在 Intel Mac 上请直接安装 Go/Bun/Node/Task（版本与 macOS CI 作业中一致）。

### 服务器 / 无头模式

```bash
# Clone
git clone https://github.com/fyom-org/fyom.git
cd fyom

# Build frontend + backend (one binary, embedded UI)
task build:backend

# Run — on first boot there are no accounts yet: open the app and
# register the first account, which automatically becomes admin
./dist/fyom --db-path ./dist/fyom.db

# Open browser → http://localhost:27402/
```

如果其他设备要经网络访问服务器，请把它放在 HTTPS 之后（使用受信任
证书的反向代理）。明文 HTTP 会在请求头中携带会话令牌，因此只应在
可信局域网或 VPN 中使用。

### 桌面模式

```bash
# Build the MyGo desktop binary (same binary; --mode desktop opens the window)
task build:desktop

# Run it (native UI by default; FYOM_DESKTOP_UI=web for the Vue WebView shell)
./dist/fyom --mode desktop

# Dev: native UI by default (embedded frontend only needed for the web shell)
# (for frontend HMR use dev:frontend + dev:backend in browser mode)
task dev:desktop          # native UI
task dev:desktop:web      # Vue WebView shell
```
**页面内播放需要安全上下文。** 请通过 `http://localhost:27402` 或 HTTPS 访问 fyom。通过局域网 IP 以 HTTP 方式访问时，浏览器会禁用 WebCodecs（所有解码器都报告缺失）；请改用 localhost/HTTPS、配合外部播放器的桌面应用，或使用“复制串流 URL”。

### 验证是否正常工作

```bash
# Run Go + frontend tests
task test

# Run frontend unit tests
cd frontend && bunx vitest run

# Smoke test (production bundle)
task test:smoke
```

---
## 下载

GitHub 上的带标签发布版本包含以下平台的桌面二进制文件：

| 平台 | 资源 |
|---|---|
| Linux amd64 / arm64 | `fyom-server-VERSION-linux-ARCH.tar.gz`（服务器）· `fyom-desktop-VERSION-linux-ARCH.tar.gz` 和 `fyom-desktop-VERSION-linux-ARCH.deb`（桌面） |
| macOS arm64 / Intel (x64) | `fyom-server-VERSION-macos-ARCH.zip`（纯服务器二进制文件）· `fyom-desktop-VERSION-macos-ARCH.zip` / `.dmg`（`fyom.app` 捆绑包） |
| Windows x64 | `fyom-server-VERSION-windows-x64.zip`（`fyom.exe`）· `fyom-desktop-VERSION-windows-x64.zip`（`fyom-desktop.exe`） |

服务器和桌面是分开的软件包 —— 只需下载你需要的那个。服务器软件包中的 `fyom` 二进制文件默认以 serve 模式运行；桌面软件包中的 `fyom-desktop` 二进制文件默认打开桌面窗口（macOS：位于 `fyom.app` 内）。Linux 桌面软件包还会安装一个启动 `fyom-desktop` 的桌面项。macOS 捆绑包**未签名**：Gatekeeper 会在首次启动时发出警告（右键点击、打开即可绕过）。Windows 的 SmartScreen 警告同样属于预期行为。

### 移动端

带标签的发布版本包含由同一套 Go 应用构建的移动端软件包（自
`v26.12.20-alpha-12` 起）：

| 平台 | 资源 |
|---|---|
| Android 手机（arm64-v8a） | `fyom-android-VERSION-arm64-v8a.apk` |
| Android 模拟器（x86_64） | `fyom-android-VERSION-x86_64.apk` |
| Google Play | `fyom-android-VERSION.aab`（含两种 ABI，Play 按设备下发） |
| iOS arm64 | `fyom-ios-VERSION.ipa` |

在手机宽度的窗口中，界面会切换为紧凑布局：带返回按钮的顶部栏、
底部的首页/媒体库/个人资料/管理标签，以及底部面板中的播放器设置。
播放器支持触屏手势：左右滑动调整进度，左半屏上下滑动调节亮度，
右半屏上下滑动调节音量，长按倍速播放，松开恢复。全屏会隐藏系统栏、
锁定横屏，画面延伸到挖孔下方，控件自动避让；单击唤出控件，快速连点
两下暂停或继续，下一集自动保持全屏，返回键先退出全屏再离开播放器。

移动端是局域网客户端：保存多个 fyom 服务器，每个服务器使用各自的
会话，媒体库在服务器上创建与扫描，而不是在手机上创建（见
[docs/mobile-client.md](docs/mobile-client.md)）。“用外部播放器播放”
会在服务器所在机器上启动程序，因此服务器只对本机请求应答；手机改为
在播放器设置面板（以及回退界面）中通过 **复制播放地址** 和
**用其他应用打开** 把地址交给手机上的应用。

它们面向 Android 8.0（API 26）与 iOS 17.0；会话令牌保存在系统凭据
存储中（Android Keystore、iOS Keychain）。明文 HTTP 仅用于可信局域网；
HTTPS 使用公有证书时无需额外配置，自签名证书则需按服务器开启
**允许自签名证书**。

Android APK 使用调试密钥签名，iOS 软件包未签名：它们用于侧载和测试，不能直接上传应用商店。手机请安装 `arm64-v8a` APK（体积约为通用包的一半），`x86_64` APK 用于模拟器。可在本地使用 `task mobile:android`（需要 Android SDK/NDK、JDK 17 与 jq），或用 `task mobile:android:arm64` / `task mobile:android:x86_64` 只构建单一 ABI；`task mobile:ios` 需要 macOS 与 Xcode。所有包都会捆绑固定版本的 libmpv 运行时。

### Docker

多架构服务器镜像（linux/amd64 + linux/arm64）：

```bash
docker run -d --name fyom -p 27402:27402 -v fyom-data:/app/data ghcr.io/fyom-org/fyom:TAG
```

数据持久保存在 `/app/data` 卷中（SQLite 位于 `/app/data/fyom.db`）；打开 `http://localhost:27402/` 并注册第一个账号为管理员。发布标签还附带了按架构划分的镜像 tarball（`fyom-TAG-linux-ARCH.tar.gz`）。参见 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) 第 10 节。

### Nix

无需安装即可运行 fyom：

```bash
nix run github:fyom-org/fyom
```

然后访问 <http://localhost:27402/> 并注册第一个账号（该账号会自动成为管理员）。当二进制文件所在目录不可写时（例如 Nix store），数据默认存放于当前目录下的 `./fyom.db`；可设置 `FYOM_DATABASE_DB_PATH`（或其他 `FYOM_*` 变量）来改变其位置。

### NixOS flake

将以下内容添加到 `flake.nix` 的 `inputs` 中：

```nix
# flake.nix
inputs = {
  fyom = {
    url = "github:fyom-org/fyom";
    inputs.nixpkgs.follows = "nixpkgs";
  };
};
```

然后在你的 `nixosSystem` 模块中导入该模块：

```nix
# flake.nix
outputs = { self, nixpkgs, fyom, ... } @ inputs:
  nixpkgs.lib.nixosSystem {
    specialArgs = {
      inherit inputs;
    };
    modules = [
      inputs.fyom.nixosModules.default
      ./fyom.nix
    ];
  };
```

创建包含你的配置的 `fyom.nix`：

```nix
# fyom.nix
{ inputs, ... }: {
  nixpkgs.overlays = [inputs.fyom.overlays.default];
  services.fyom = {
    enable = true;
    openFirewall = true; # optional; opens settings.server.port (default 27402)
    environmentFile = "/run/secrets/fyom.env"; # FYOM_AUTH_JWT_SECRET etc.
    settings = {
      server.port = 27402;
    };
  };
}
```

然后重新构建你的系统：

```bash
sudo nixos-rebuild switch --flake .#your-host
```

访问 <http://localhost:27402/> 并注册第一个账号。

---

## 配置

> 权威结构体定义：`internal/config/config.go`（服务器）和
> `internal/desktop/config.go`（桌面）。优先级规则参见
> [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) §9
> （默认值 < 文件 < 环境变量 < 命令行标志）。

### 服务器 [fyom.yaml](configs/fyom.yaml)

仓库中唯一提交的配置文件。存在时从
`configs/fyom.yaml`（回退为 `./fyom.yaml`）加载。

```yaml
server:
  host: "0.0.0.0"
  port: 27402
  mode: "release"

database:
  db_path: "./data/fyom.db" # empty = <binary-dir>/fyom.db (working-directory fallback when unwritable, e.g. Nix store); override with --db-path or FYOM_DB_PATH
  max_open_conns: 25
  max_idle_conns: 5
  conn_max_lifetime_seconds: 300

auth:
  jwt_secret: "" # empty = auto-generated random secret persisted in the database on first startup
  token_expiry_hours: 24
  presign_expiry_hours: 24

log:
  level: "info"
  format: "json"
```

媒体库和存储提供器**不**在 YAML 中声明 ——
它们通过管理 UI/API 进行数据库管理（`/api/v1/admin/libraries`、
`/api/v1/admin/providers`）。

优先级：默认值 < 配置文件 < `FYOM_*` 环境变量
（例如 `FYOM_SERVER_PORT`、`FYOM_AUTH_JWT_SECRET`、
`FYOM_DATABASE_DB_PATH`、`FYOM_AUTH_PRESIGN_EXPIRY_HOURS`、
`FYOM_LOG_LEVEL`；`FYOM_DB_PATH` 是数据库路径的
别名）< CLI 标志（`--db-path`、`--log-level`、
`--log-format`）。若未配置 JWT 密钥，fyom 会在首次启动时生成随机密钥
并将其持久保存到数据库中 —— 在生产环境中请显式设置
`FYOM_AUTH_JWT_SECRET`（更改它会使现有会话失效）。参见
[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) §9。

### 桌面 `fyom-desktop.json`（按用户区分，不在本仓库中）

桌面播放器设置位于平台的用户配置目录
（而非 `configs/`），与 `fyom.yaml` 分开。如有需要请手动创建该文件；
文件缺失时使用默认值。

- Windows：`%APPDATA%\fyom\fyom-desktop.json`
- macOS：`~/Library/Application Support/fyom/fyom-desktop.json`
- Linux：`${XDG_CONFIG_HOME:-~/.config}/fyom/fyom-desktop.json`

```json
{
  "player": {
    "command": "mpv",
    "args": [],
    "allowedRoots": ["/media"]
  }
}
```

环境变量覆盖（叠加在文件之上；空值会被
忽略）：

- `FYOM_EXTERNAL_PLAYER` —— 覆盖 `player.command`
- `FYOM_EXTERNAL_PLAYER_ARGS` —— 以逗号分隔的 `player.args`
- `FYOM_ALLOWED_ROOTS` —— `player.allowedRoots`（使用操作系统的路径列表分隔符）

参见 [docs/desktop-config.md](docs/desktop-config.md)。

---

## API 契约

所有端点都位于 `/api/v1/` 之下（另外还有不带前缀的 `/healthz`、
`/readyz`、`/version` 诊断端点）。受保护的路由需要 JWT Bearer 令牌，并在每次请求时
对照数据库重新校验；而下文中的预签名媒体路由则要求有效的签名 URL。
以 `internal/server/server.go` 中的路由注册为准，
完整契约（认证、管理、系统）见 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) §6。要点如下：

| 方法 | 路径 | 说明 |
|---|---|---|
| `POST` | `/auth/register` / `/auth/login` | 注册 / 返回访问令牌 |
| `GET` | `/auth/me` | 当前用户信息 |
| `PUT` | `/auth/me/password` / `/auth/me/preferences` | 修改密码 / 语言偏好 |
| `GET` | `/system/status` | 系统状态（包含 `supported_locales`） |
| `GET` | `/libraries` | 可访问的媒体库 |
| `GET` | `/library` | 列出媒体（分页、可筛选） |
| `GET` | `/library/continue` / `/library/by-status` | 继续观看 / 按用户状态 |
| `GET` | `/library/:id` | 单个条目详情 |
| `GET` | `/library/:id/episodes` | 列出某剧集的单集 |
| `GET` | `/library/jobs/:id` | 导入任务状态 |
| `POST` | `/library/import` | 触发 NFO 导入（仅限管理员） |
| `GET`/`PUT` | `/media/:id/progress` | 观看进度（`{position,duration,finished}` 或 `{played:true}`） |
| `GET`/`PUT` | `/media/:id/status` | 用户状态（watching/want_to_watch/watched/dropped/none） |
| `GET` | `/media/:id/stream` | 预签名串流（支持 Range；使用签名 URL 而非 JWT） |
| `GET` | `/media/external-players` | 检测到的外部播放器（仅限桌面运行时，且仅限本机调用；其他情况返回 404） |
| `POST` | `/media/:id/external-play` | 从已保存的位置启动外部播放器（仅限桌面运行时与本机调用） |
| `GET` | `/media/:id/poster` · `/backdrop` · `/logo` · `/actor-thumb` | 海报 / 背景图 / Logo / 演员缩略图（签名 URL） |
| `GET` | `/admin/*` | 统计、媒体、设置、媒体库、权限、提供器（仅限管理员） |
| `GET` | `/health` · `/version`（还有 `/healthz`、`/readyz`） | 健康检查 / 构建信息 |

---

## 项目结构

```
fyom/
├── cmd/fyom/              # Main entry point (--mode serve|desktop|repair)
├── configs/               # fyom.yaml only (desktop fyom-desktop.json is per-user, not committed)
├── build/                 # App icon source asset
├── packaging/           # Linux .desktop entry, macOS Info.plist, zip helper
├── docker/              # Multi-arch server image (Dockerfile + entrypoint)
├── docs/                # 架构、路线图、更新日志与翻译
├── frontend/              # Vue 3 frontend
│   ├── src/
│   │   ├── views/         # PlayerView, LibraryView, DashboardView, admin views
│   │   ├── components/    # MediaCard, MediaRow, EpisodeList, LanguageSwitcher
│   │   ├── composables/   # useLocale, useLocaleFormat, useNotifications
│   │   ├── stores/        # user, system
│   │   ├── lib/           # API client, runtime detection, resource URL normalization
│   │   ├── plugins/       # i18n
│   │   └── locales/       # json files of locales
│   └── tests/             # Vitest unit tests
├── internal/
│   ├── app/               # Runtime orchestration (serve Run, desktop runtime)
│   ├── config/            # Server config loading (koanf)
│   ├── desktop/           # In-process desktop handler + fyom-desktop.json config
│   ├── client/            # Go API client shared by the native desktop UI
│   ├── desktopui/         # MyGo native desktop UI (consumer + admin pages)
│   ├── handler/           # HTTP handlers (Chi)
│   ├── middleware/        # Auth, CORS, error, permissions
│   ├── model/             # Data models
│   ├── pathguard/           # Filesystem path validation (allowed roots, symlink-safe)
│   ├── playback/          # External-player invoker (fire-and-forget)
│   ├── provider/          # MediaProvider interface + registry (Local, S3)
│   ├── repository/        # Database access layer
│   ├── service/           # Business logic (auth, import)
│   ├── version/           # Build-time version variables
│   └── server/            # HTTP server setup & graceful shutdown
├── pkg/
│   ├── errors/            # Taxonomy of 53 error codes across 9 domains
│   ├── locale/            # Supported locales validation
│   ├── logger/            # slog setup
│   ├── presign/           # HMAC-SHA256 path-bound URL signer
│   └── response/          # Standard API response envelope (error_code + message)
├── migrations/            # Embedded SQL migrations
├── scripts/             # Smoke test and helper scripts
├── test/                # Integration tests
└── Taskfile.yml           # Build, dev, test, lint, CI tasks
```

---

## 设计边界

### fyom 会做的事：
- 导入预先整理好的媒体库（你指定一个目录，fyom 读取 NFO/XML 旁车文件）
- 使用旁车文件中的元数据为媒体条目建立目录
- 提供预签名 URL，以便直接从源站串流（本地磁盘、S3、CDN）
- 提供精心打磨的 Vue 3 Web UI，用于浏览、管理和播放
- 提供 MyGo 桌面应用，使用原生 UI（默认）或在 WebView 外壳中使用同一套 Vue UI，并支持委托给外部播放器
- 用户管理（JWT 认证、RBAC、按媒体库的访问控制）

### fyom 不会做的事（至少目前如此）：
- 实时转码（服务器上没有 FFmpeg）
- 元数据刮削 / agent 查询（不调用 TMDB/TVDB API）
- 媒体文件探测（没有 ffprobe）
- 直播电视 / DVR
- 插件系统
- 修改你的媒体文件或 NFO 旁车文件 —— 它们是只读输入（目前如此）；管理员的元数据编辑只会更改 fyom 的目录数据库，并会在重新导入时被覆盖

---

## 参与贡献

欢迎贡献 —— 尤其是以下几个方面：

- 缺陷报告和边界情况、错误行为（尤其是在 NFO 解析方面）
- 更多语言的翻译（只需添加一个 JSON 文件并撰写文档）
- 提供器实现（正在考虑更多提供器：SMB、Webdav 等）
- UI/UX 打磨（移动端响应式、空状态、错误处理）
- 后端可靠性（处理边界情况时的健壮性与韧性）

```bash
# Minimal development workflow
nix develop       # Setup nix develop environment
task build        # Build fyom binary
task dev          # Go backend with Air hot-reload
task dev:frontend      # Vite dev server (separate terminal)
task lint         # Lint code by `golangci-lint`
task test         # Go test suite
```

---

## 许可证

fyom 基于 [GPL-3.0-only](LICENSE) 许可证授权。

---

## 致谢

- [Jellyfin](https://github.com/jellyfin/jellyfin)
- [Kyoo](https://github.com/zoriya/Kyoo)
- [Kodi](https://github.com/xbmc/xbmc)
- [mpv](https://github.com/mpv-player/mpv)
- [tinyMediaManager](https://www.tinymediamanager.org)
