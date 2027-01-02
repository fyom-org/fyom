# fyom デスクトップ設定

MyGo デスクトップシェル（`--mode desktop`）向けの
デスクトッププレイヤー設定です。このファイルは、デスクトップローカルの
外部プレイヤーの挙動のみを設定するものであり、Go バックエンドの
`fyom.yaml`（サーバー、データベース、認証）とは意図的に分離されています。実装は
`internal/desktop/config.go` にあり、
`internal/app.NewDesktopRuntime` が `desktop.LoadConfig("")` で読み込みます。

> **リポジトリには含まれません。** `fyom-desktop.json` は、プラットフォームの設定ディレクトリにある
> ユーザーごとのファイルです。リポジトリの `configs/` には `fyom.yaml` のみが含まれており、
> 現在のコードにはリポジトリローカルの開発用フォールバックである `configs/fyom-desktop.json` は
> 存在しません。（以前の Tauri 時代のドキュメントでは、そのようなフォールバックと
> `FYOM_DESKTOP_CONFIG` / `FYOM_MPV_BIN` の上書きについて記載されていましたが、
> 現在の Go コードにはいずれも存在しません。）

## 解決

1. プラットフォームのユーザー設定パス（下記）。これが読み込まれる唯一のファイルです。
2. ファイルが存在しない場合 ⇒ `DefaultConfig()`（プレイヤーコマンドは空）となり、エラーにはなりません。
   JSON が無効な場合 ⇒ 警告を出してデフォルトで起動を継続します。
3. 環境変数による上書きは、ファイルの設定の上に適用されます
   （`ApplyDesktopEnvOverrides`）。空の環境変数の値は、ファイルの
   設定を上書きすることはありません。

## プラットフォーム別ユーザー設定パス

`internal/desktop/config.go` の `PlatformConfigPath()` による：

- Windows：`%APPDATA%\fyom\fyom-desktop.json`
- macOS：`~/Library/Application Support/fyom/fyom-desktop.json`
- Linux：`${XDG_CONFIG_HOME:-~/.config}/fyom/fyom-desktop.json`

## スキーマ

```json
{
  "player": {
    "command": "mpv",
    "args": [],
    "allowedRoots": ["/media"]
  }
}
```

- `player.command`：外部プレイヤーのバイナリ、または macOS の `.app` バンドル（例： `mpv`、`iina`、
  `vlc`、`/Applications/IINA.app`）。再生は `internal/playback.Service` によって
  ファイアアンドフォーゲット方式で行われ、fyom は監視しません。
- `player.args`：メディア URI の前に渡される追加の引数。
- `player.allowedRoots`：ローカルファイルリゾルバーが再生を
  許可するルート（読み込み時に絶対パスに正規化されます）。

## 環境変数による上書き

ファイルの後に、次の優先順位で適用されます（環境変数 > ファイル）：

1. `FYOM_EXTERNAL_PLAYER`：`player.command` を上書き
2. `FYOM_EXTERNAL_PLAYER_ARGS`：`player.args` を上書き（カンマ区切り）
3. `FYOM_ALLOWED_ROOTS`：`player.allowedRoots` を上書き
   （OS のパスリスト区切り文字：Unix では `:`、Windows では `;`）

## 重要な境界

デスクトップローカルのプレイヤー設定を Go バックエンドの
`fyom.yaml` に移動させないでください。また、マシンローカルの `fyom-desktop.json`
をリポジトリにコミットしないでください。
