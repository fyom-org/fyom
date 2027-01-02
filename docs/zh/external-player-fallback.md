# 外部播放器回退：桌面端由用户操作的播放

## 背景（是什么）

播放统一使用页面内的 Liberika WASM 播放器：服务器签发支持 Range 的预签名流 URL，并且从不转码。有两个事实限制了这条路径：

1. **Liberika 在 Linux MyGo 桌面壳中不可行。** 已于 2026-12-11 验证：WebKitGTK 不提供 Liberika 所需的 WebCodecs API。这是该 WebView 中 API 缺失的问题，而不是配置问题。在具备能力的运行时上，浏览器播放不受影响。
2. **各运行时的编解码器覆盖范围不同。** 即使存在 WebCodecs，浏览器对编解码器的支持也比原生播放器更窄（例如 HEVC Rext 在 Linux 上的 Chrome 中无法解码），而 fyom 在设计上不进行转码。不支持的文件需要有地方可去。

桌面架构约束：在桌面模式下，Go 进程不绑定任何 TCP 端口（唯一的例外是原生 UI 的一次性 OIDC 回环监听器）；Vue 前端（Web 壳）和 Chi API 在进程内通过 MyGo 的 `mygo://` 协议提供服务，而默认的原生 UI 通过 Go API 客户端与同一个进程内 Chi 路由器通信。外部播放器无法访问 `mygo://`，因此 fyom 交给它的内容必须是文件系统路径，或者无需 fyom 即可访问的 URL（例如 S3 预签名 URL）。

本文取代了 `history/local-provider-implement.md` 中 Wails 时代蓝图的播放部分（即发出 file URI 后即不管的方式），其中关于路径校验的指导早已被服务器端文件服务所采用。`history/external-mpv-sidecar-playback.md` 中 Tauri 时代的 sidecar+IPC 设计仍然处于被取代状态。

### 考虑过的替代方案

| 方案 | 结论 | 原因 |
|---|---|---|
| `arixbit/mygo-player`（MyGo 原生 UI 中的 libmpv） | 已规划（后续集成） | 针对该仓库重新验证：它现在以 `egoist/mygo v1.0.0-beta.13`（与 fyom 构建所用的同一版本线）为目标，在桌面上为零 cgo 并附带预构建的 libmpv 库，并提供轨道选择、字幕/音频 timing 和章节功能。后续工作会将其集成为桌面播放器（替换原生 UI 中以 `ui.Video` 流式传输的路径），并且必须协调 libmpv 的打包与 fyom 的 Taskfile 打包构建；fyom 尚未用它测量自己的 4K 内容。早先的推迟（2026-12，固定在 `v0.11.1`）已被本计划取代。 |
| MyGo CEF 模式 | 暂时否决 | 原版 CEF 构建不包含 fyom 大多数媒体所需的专有编解码器（H.264、AAC）；包体积大。本项目未对此进行验证。 |
| 将播放交给系统浏览器 | 否决 | 需要本地 TCP 监听器，破坏桌面零端口的约束。 |

---

## 决策（将要做什么）

**两条播放路径，由用户操作。** 在能用的地方，页面内的 Liberika 始终是默认选择。对于页面内播放无法工作的运行时或编解码器，以外部原生播放器作为回退。能力探测只**诊断**；它从不悄悄切换路径，也从不替用户选择播放器。

```
detail page / player page
        |
        |-- Play (in-page Liberika) ......... default everywhere
        |
        `-- Play with external player ....... desktop runtime only
                |
                +-- player selection list (detected drivers,
                |    last choice remembered)
                |
                `-- POST /api/v1/media/{id}/external-play
```

规则：

1. **外部播放仅存在于桌面运行时中。** 路由总是会注册，但除非桌面运行时提供了外部启动器，否则处理函数会以 404 拒绝请求。服务器主机绝不会因为客户端的请求而启动进程。
2. **本地目标是作为 argv 传递的普通绝对操作系统路径**，绝不使用 `file://` URI，也绝不使用 shell 字符串。跳过 URI 构造可以消除子进程启动中百分号编码/UNC 形式这一类 bug；剩下的 `--` 分隔符用于保护以连字符开头的名称。
3. **远程（可重定向）目标是为本次启动签发的长效预签名 URL**（一小时的 URL 会在之后的拖动进度时在影片播放中途失效）。对于 URL 目标绝不使用 opener 回退。
4. **启动是即发即弃，只回收不等待**：启动、分离、回收僵尸进程、返回。没有 IPC，没有生命周期监控，外部播放期间也没有实时的进度回写。
5. **续播位置在启动时由 fyom 的数据库提供**：已保存的规范进度位置会作为播放器的起始偏移传入（mpv/VLC 的写法；不支持的驱动会从头开始播放，并在选择列表中说明这一点）。启动时还会执行与页面内开始播放相同的状态转换（none/want-to-watch 变为 watching，dropped 保持不变），并对分组条目归一化到默认版本。外部播放期间的进度不会同步回来；用户通过“标记为已观看”来完成。这是一个经过权衡的取舍（见“负面”），保留它是因为另一种方案（播放器自带的续播记忆）会让进度在两个窗口之间产生分叉。
6. **在浏览器中**，对于能力不足的运行时或不支持的编解码器，回退是一个带有“复制流 URL”和“下载原始文件”的错误卡片。浏览器无法启动本地进程；无头服务器也绝不能启动进程。

---

## 工程细节（如何做）

### 1. 能力探测（前端，仅用于诊断）

纯粹的可注入函数，使用伪环境进行单元测试：`frontend/src/lib/player/capability.ts` 提供 `probePlaybackCapability()`，针对 `secure_context`、`video_decoder`、`audio_decoder`、`offscreen_canvas`、`webgl2`、`web_audio` 返回 `{ ok, missing }`。

注意：

- 在信任 `secure_context` 项用于任何控制之前，必须在每个桌面平台上针对 `mygo://` 方案对其进行验证；即使存在 WebCodecs，自定义方案也可能不算作安全上下文。探测结果用于卡片文案，绝不用于自动切换。
- 某个具体文件的编解码器支持只有在 Liberika 打开它失败时才能知道；该错误会路由到同一个回退卡片。
- 实际上需要 `webgl2`：Liberika 在 WebKitGTK 上会因 WebGL2 不可用错误而中止，探测现在会预先捕获这一情况，而不是在初始化失败之后。

### 2. 播放器驱动与选择

后端拥有一个小型驱动注册表；每个驱动都知道如何检测自己、是否支持起始偏移以及如何构建 argv。前端选择列表的数据来自 `GET /api/v1/media/external-players`（在桌面端与启动端点一同挂载），并且只显示检测到的驱动。

这两个端点只应答本机调用：桌面应用的进程内传输（`RemoteAddr` 为空）、
桌面外壳的 `mygo://` 方案，或回环地址的 TCP 对端；经过转发的请求一律
拒绝。其他客户端都会得到 404，因为驱动会在运行 fyom 的机器上启动程序。
手机是客户端，其播放器改为提供 **复制播放地址** 与 **用其他应用打开**
（见 [mobile-client.md](mobile-client.md#外部播放器)）。

| 驱动 | 平台 | 检测方式 | 起始偏移 | 备注 |
|---|---|---|---|---|
| mpv | Linux/macOS/Windows | `LookPath("mpv")`，然后是常见路径（`/opt/homebrew/bin/mpv`、`/usr/local/bin/mpv`、`/opt/local/bin/mpv`、`%ProgramFiles%\mpv\mpv.exe`）；macOS 还会查找 `/Applications` 与 `~/Applications` 下的 `mpv.app` | `--start=N` | 对于同目录的外挂文件另加 `--sub-auto=fuzzy` |
| VLC | Linux/Windows 命令行；macOS 应用包 | macOS：`/Applications` 与 `~/Applications` 下的 `VLC.app`，然后是 `LookPath("vlc")` 与常见命令行路径；其他平台：`LookPath("vlc")` 然后是常见命令行路径 | `--start-time=N` | macOS 启动 `VLC.app/Contents/MacOS/VLC` |
| IINA | 仅 macOS | `/Applications` 与 `~/Applications` 下的 `IINA.app`，且需存在 `Contents/MacOS/iina-cli` 或 `IINA` | 通过 `iina-cli` 传递 `--no-stdin` 与 `--mpv-start=Ns` | `.app` 是目录；检测检查包内可执行文件，而不是对 `.app` 路径做普通文件存在判断 |
| 通用 opener | 全部 | `xdg-open` / `open` / `explorer.exe` | 不支持（在界面中标注） | 仅限本地路径目标；绝不用于 URL 目标 |

未指定时的启动解析顺序：已配置的命令（桌面配置，驱动类型由其 basename 推断）优先，然后按 mpv、VLC、IINA、通用的顺序选择第一个检测到的驱动。`player.args` 中带有 `{target}` 占位符的已配置命令会进行替换；如果没有占位符，目标会追加在最后（在驱动支持的情况下位于 `--` 分隔符之后）。用户上次的选择会保存在前端本地存储中并预先选中。

macOS 通过已检测到的 `.app` 包内可执行文件启动 IINA 与 VLC。分离进程的创建与 Linux 共用。包检测由带假 `.app` 目录树的单元测试覆盖；打包后的 macOS 桌面构建仍需在该系统上做一次手动启动检查。

### 3. 端点契约

```
POST /api/v1/media/{id}/external-play
Authorization: Bearer token

200  { "launched": true, "player": "mpv", "position": 123 }
```

请求可以带有一个可选的 JSON 主体 `{ "player": "vlc" }`，指定播放器列表中的某个驱动 ID；省略时按解析顺序处理。错误使用现有的封装格式，并带有新的 `playback_*` 代码族（需将代码添加到 `pkg/errors/codes.go`，并在 en、zh 和 ja 中添加完全对等的 `api_error.*` 键）：

| 代码 | HTTP | 何时 |
---|---|---|
| `playback_not_playable` | 400 | 条目是剧集（不是可播放的文件） |
| `playback_file_not_found` | 404 | 本地文件缺失，或条目被标记为缺失 |
| `playback_path_not_allowed` | 403 | 路径逃出允许的根目录（文本层面或符号链接层面） |
| `playback_player_not_found` | 503 | 未解析到可用的播放器 |
| `playback_launch_failed` | 500 | 进程启动失败 |

认证、媒体库访问和未找到错误复用现有代码。

### 4. 挂载（仅限桌面）

服务器增加一个可选的外部启动器依赖项，只由桌面运行时（MyGo 进程内）提供。路由总是会注册；没有启动器时，处理函数会在接触任何目标之前以 404 拒绝，因此在服务器主机上没有任何代码路径可以启动进程。之所以避免条件挂载，是因为同一前缀下的预签名媒体挂载会先拦截未匹配的路径（chi 挂载中间件在 miss 处理之前运行）。桌面运行时从桌面配置文件加载播放器配置（参见 `docs/desktop-config.md` 的 schema：`player.command`、`player.args`、`player.allowedRoots`，以及 `FYOM_EXTERNAL_PLAYER`、`FYOM_EXTERNAL_PLAYER_ARGS`、`FYOM_ALLOWED_ROOTS` 覆盖项），并在构造时将其传给启动器。

### 5. 目标解析（服务层）

顺序很重要；RBAC 最先执行，在任何路径或 URL 存在之前：

1. 通过与其他媒体读取相同的访问路径进行媒体库访问检查（被拒绝的媒体库与缺失不可区分）。
2. 加载条目；将剧集作为不可播放拒绝。分组条目启动所请求版本自己的文件；进度和状态仍然归一化到默认版本。
3. 按 provider 分发：
   - local：校验主文件路径（见下文），目标种类为 path。
   - redirectable（S3 及同类）：签发长效的预签名 URL，目标种类为 url。此处绝不使用通用 opener。
4. 读取已保存的规范位置作为起始偏移。
5. 解析播放器驱动，构建 argv，启动。

本地路径校验（通过公共的路径守卫辅助函数与 HTTP 文件服务共享；根目录在调用时加载，因为媒体库会在运行时创建和移除）：

1. `filepath.Clean`；路径必须是绝对路径。
2. 在文本层面位于允许的根目录之下（媒体库的 `source_path`，回退到条目的导入根目录；桌面配置的 `allowedRoots` 在非空时会进一步收窄）。专门对于启动，有效根目录集合为空时拒绝一切（HTTP 文件服务保留其旧有回退）。
3. `os.Stat`；缺失映射为 `playback_file_not_found`。
4. `filepath.EvalSymlinks`；针对解析后的根目录重新检查。
5. 将解析后的本机路径作为单个 argv 元素交给启动器。

### 6. 启动器

- 始终使用带 argv 切片的 `exec.Command`。绝不使用 shell 字符串。
- 按平台分离：Unix 上使用 `Setsid`；Windows 上使用分离进程创建标志（带构建标签的文件，无 cgo）。
- 标准流为 nil。在 `Start` 之后，一个只负责回收的 goroutine 调用 `Wait`，这样子进程就不会作为僵尸进程残留；其结果以 debug 级别记录，除此之外被忽略（即发即弃）。
- 启动是用户的显式点击；请求进行期间按钮会禁用，因此双击不会导致重复启动。

### 7. 前端流程

- PlayerView 在挂载时探测能力。有能力的运行时保持当前的 Liberika 流程不变。
- 运行时能力不足或 Liberika 打开失败：显示带有本地化原因的回退卡片。桌面壳：播放器选择列表（检测到的驱动、预先选中的上次选择、不支持能力的标签），其按钮调用启动端点。浏览器：复制流 URL 和下载操作。卡片绝不自动启动。
- 详情页：桌面模式下有一个“使用外部播放器播放”的次要操作，会为当前选中的版本打开同一个选择列表。

---

## 关键不变量

1. 授权先于解析。在媒体库访问检查通过之前，不计算任何路径或 URL。
2. 启动路由仅在桌面运行时提供启动器时才存在；serve 模式没有启动进程的代码路径。
3. 本地目标必须同时通过基于 Clean 和基于 EvalSymlinks 的根目录检查。
4. 启动过程不涉及 shell；文件名是数据。
5. 解析后的路径或 URL 绝不会到达前端，也绝不会以 info 级别记录。
6. 只有一种认证机制（通过现有中间件的 Bearer JWT）；没有 MyGo 原生启动绑定作为第二条授权路径。
7. 探测负责诊断；用户负责选择。挂载时没有任何东西会自动启动。

---

## 边界条件

- 带有空格、CJK 字符、与号、百分号、引号或前导连字符的文件名（绝对路径加上 `--`（在驱动支持的情况下）可以覆盖这些情况）。
- Windows 盘符路径和 UNC 路径作为普通 argv 路径传递（不做 URI 转换），因此不需要 UNC URI 形式。
- 通过 GUI 启动的 macOS 应用只有最小的 PATH；除 PATH 之外还会探测常见的命令行安装位置，以及 `/Applications` 与 `~/Applications` 下的 `.app` 包。
- `player.command` 可以是 `.app` 包路径；fyom 会在启动前解析到包内可执行文件。
- 网络挂载（位于操作系统路径上的 SMB/NFS）看起来像本地，并作为本地路径提供。
- 媒体库在页面加载和点击之间被移除：根目录在调用时解析，因此启动会以失败即关闭的方式结束，结果为 path-not-allowed 或 file-not-found。
- 被标记为缺失的条目以 file-not-found 失败，不会启动。
- fyom 自身受到 Flatpak/Snap 的隔离可能阻止主机进程执行；不在范围内。

---

## 失败模式

| 失败 | 行为 |
|---|---|
| 未安装播放器 | `playback_player_not_found`；界面显示安装提示 |
| 进程启动失败 | `playback_launch_failed`；记录详情，但不返回给客户端 |
| 播放器启动但无法打开文件 | fyom 不可见（已知的即发即弃代价） |
| 媒体库内的符号链接指向外部 | `playback_path_not_allowed` |
| 探测通过但编解码器不受支持 | 通过打开错误路径显示同一个回退卡片 |
| 播放器退出后的僵尸进程 | 通过只回收的 Wait 防止 |
| 在 serve 模式下请求 | 来自处理函数的 404（未配置启动器） |

---

## 如何验证

- 单元：路径校验矩阵（目录遍历、同级前缀根目录、符号链接逃逸、允许的符号链接根目录、启动时空根目录被拒绝）、按驱动构建 argv、播放器解析顺序、路由挂载（nil 启动器返回 404；伪启动器返回 200）。
- 集成：PATH 上的伪播放器脚本记录 argv；断言所记录的 argv 以本地条目解析后的绝对路径结尾，并且子进程已被回收（测试进程存活期间没有僵尸进程）。
- 前端：依次移除每项能力后探测函数的表现；桌面与浏览器的回退卡片状态；启动按钮的进行中禁用；三种区域设置下的本地化错误渲染。
- 手动（Linux 桌面）：安装了 mpv 的桌面构建，打开一部分组电影，选择 1080p 版本，外部启动；预期 mpv 窗口出现在已保存的位置并带有同目录字幕；退出 fyom，预期 mpv 继续播放；从 PATH 中移除 mpv，预期显示本地化的未找到消息；确认日志带有媒体 ID 和播放器名称，但没有路径或 URL。

---

## 关键要点与边界

### 应该

- 按能力探测选择回退方案；由用户选择播放器。
- 只在桌面提供启动器时挂载启动路由。
- 先 RBAC，再解析；让目标留在 Go 内。
- 针对调用时的根目录，用 Clean 加 EvalSymlinks 进行校验。
- 通过 argv 切片启动、分离并回收。

### 不应该

- 为桌面播放添加 TCP 监听器。
- 添加 MyGo 原生启动绑定（第二条认证路径）。
- 构建 shell 命令字符串。
- 对 URL 目标使用平台 opener。
- 返回或以 info 级别记录解析后的路径/URL。
- 在本次迭代中添加 IPC 或实时进度同步。
- 在页面挂载时自动启动。

### 随实现更新的文档

- `docs/CHANGELOG.md`（回退方案已交付，及其限制）。
- `docs/ARCHITECTURE.md` 的桌面播放一行。
- `docs/desktop-config.md`（若实现的 schema 有所不同）。
- `docs/i18n.md`，针对 `playback_*` 错误族。

## 运行时能力矩阵（2026-12 实测）

页面内播放支持是运行时浏览器/WebView 的属性，而不是 fyom 的属性。实测状态（“探测”=`probePlaybackCapability` 的存在性检查；“配置”=Liberika 的 `isConfigSupported` 门控）：

| 运行时 | 探测 | 页面内结果 | 指引 |
|---|---|---|---|
| Chrome/Brave，安全上下文（localhost/HTTPS） | 通过 | 可播放，包括 Windows（Brave）上的 HEVC Main10 | 默认路径 |
| Safari，macOS（Sonoma Intel，localhost） | 缺少 audio_decoder | 探测阶段即阻止 | 桌面：外部播放器。浏览器：复制流 URL |
| MyGo WKWebView，macOS（Sonoma Intel） | 缺少 audio_decoder | 探测阶段即阻止；已验证外部启动可用 | 外部播放器 |
| MyGo WebKitGTK，Linux | 缺少 WebCodecs | 探测阶段即阻止（worker WebGL2 亦缺） | 外部播放器 |
| MyGo WebView2，Windows | 通过 | 一台测试机器上 HEVC Main10 配置被拒绝；其他文件可播放 | 对受影响的文件使用外部播放器（区分 HEVC 扩展的测试已搁置） |

通过局域网地址以纯 HTTP 访问服务器不是安全上下文：此时浏览器既不提供 VideoDecoder 也不提供 AudioDecoder，所有编解码器都报告缺失。请通过 localhost 或 HTTPS 打开 fyom 以进行页面内播放。编解码器级别的预检（`frontend/src/lib/player/codecSupport.ts`）会在尝试播放之前在详情页上标记可能不受支持的文件。

---

## 实现说明（未来）

- 跟踪模式：如果了解播放是否成功变得重要，可在启动后短暂检查退出状态，或通过 mpv IPC 回报位置。
- 启动偏好：在服务器端记住每个用户的默认播放器，或在存在偏好时跳过选择。
- 共享机器上的 URL 保密：向播放器提供一个临时的 0600 播放列表文件，而不是在 argv 中放入 URL。
- 在用其基准测试工具测量 fyom 的 4K 内容以及其 MyGo 版本线收敛之后，重新评估 `mygo-player`。
- Flutter 原生客户端仍然是嵌入式播放的长期归宿。
