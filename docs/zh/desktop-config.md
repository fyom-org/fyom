# fyom 桌面端配置

适用于 MyGo 桌面外壳
（`--mode desktop`）的桌面播放器设置。本文件只配置
桌面端本地的外部播放器行为；它有意与 Go 后端的
`fyom.yaml`（服务器、数据库、认证）分开。实现位于
`internal/desktop/config.go`；由
`internal/app.NewDesktopRuntime` 通过 `desktop.LoadConfig("")` 加载。

> **不在仓库中。** `fyom-desktop.json` 是位于平台配置目录中的
> 按用户划分的文件。仓库中的 `configs/` 只包含
> `fyom.yaml`；在当前代码中，没有仓库本地的开发回退
> 文件 `configs/fyom-desktop.json`。（更早的 Tauri 时代的
> 文档描述过这样的回退文件以及 `FYOM_DESKTOP_CONFIG` /
> `FYOM_MPV_BIN` 覆盖项——这两者在当前的 Go 代码中都不存在。）

## 解析

1. 平台用户配置路径（见下文）——唯一会被读取的文件。
2. 文件缺失 ⇒ `DefaultConfig()`（空的播放器命令），不报错。
   JSON 无效 ⇒ 启动继续进行，并给出警告和使用默认值。
3. 环境变量覆盖项会叠加在文件配置之上
   （`ApplyDesktopEnvOverrides`）；为空的环境变量值绝不会覆盖
   文件配置。

## 平台用户配置路径

来自 `internal/desktop/config.go` 中的 `PlatformConfigPath()`：

- Windows：`%APPDATA%\fyom\fyom-desktop.json`
- macOS：`~/Library/Application Support/fyom/fyom-desktop.json`
- Linux：`${XDG_CONFIG_HOME:-~/.config}/fyom/fyom-desktop.json`

## 结构

```json
{
  "player": {
    "command": "mpv",
    "args": [],
    "allowedRoots": ["/media"]
  }
}
```

- `player.command`——外部播放器二进制文件或 macOS `.app` 包（例如 `mpv`、`iina`、
  `vlc`、`/Applications/IINA.app`）。播放通过
  `internal/playback.Service` 以“即发即忘”的方式进行；fyom 不监控它。
- `player.args`——在媒体 URI 之前传递的额外参数。
- `player.allowedRoots`——本地文件解析器把播放限制在其中的
  根目录（加载时规范化为绝对路径）。

## 环境变量覆盖

在文件之后应用，优先级顺序如下（环境变量 > 文件）：

1. `FYOM_EXTERNAL_PLAYER`——覆盖 `player.command`
2. `FYOM_EXTERNAL_PLAYER_ARGS`——覆盖 `player.args`（以逗号分隔）
3. `FYOM_ALLOWED_ROOTS`——覆盖 `player.allowedRoots`
   （操作系统路径列表分隔符：Unix 上为 `:`，Windows 上为 `;`）

## 重要边界

不要把桌面端本地的播放器配置移到 Go 后端的
`fyom.yaml` 中，也不要把机器本地的 `fyom-desktop.json`
提交到仓库。
