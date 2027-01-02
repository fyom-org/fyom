# fyom — アーキテクチャ

> **信頼できる情報源:** コード。ルート登録（`internal/server/server.go`）、
> 設定構造体（`internal/config/config.go` と `internal/desktop/config.go`）、
> ドメイン型（`internal/model/`）、スキーマ（`migrations/`）がこのドキュメント
> （および README）と食い違う場合は、コードが優先されます。`docs/history/` の
> 過去の移行記録（`move-tauri-to-wails.md`、`move-wails-to-mygo.md`、
> `roadmap-2026-12.md` の Production Phases 1–5）は過去の状態を示すものであり、
> 現在のアーキテクチャではありません。

## 1. プロジェクトのアイデンティティ

**名前**: fyom（For Your Own Media）
**タグライン**: 軽量でセルフホストできるメディアカタログ。サーバー側での
トランスコードもメタデータのスクレイピングもありません。あなたがファイルを
用意し、私たちがライブラリを提供します。

fyom は**メディアカタログ兼リソースディスパッチャ**であり、メディア
サーバーではありません。事前に整理されたライブラリ（NFO サイドカー）を
インポートし、カタログ/権限/視聴状態を管理し、有効期限付きの署名 URL を
発行して、クライアントがソース（ローカルディスク、S3、CDN）から直接
ストリーミングできるようにします。サーバーはトランスコードを一切行わず、
メディアトラフィックをプロキシすることもありません。

## 2. 設計原則

1. **サーバー側トランスコードなし**。再生は完全にクライアント側でデコード
   されます。
2. **メタデータのスクレイピングなし**。ファイルは tinyMediaManager/Kodi の
   ようなツールで既に整理・タグ付けされている前提です。fyom は NFO メタデータの
   純粋な*インポーター*です。
3. **デュアルモード、単一バイナリ**。`--mode serve`（デフォルト）は TCP を
   リッスンし、`--mode desktop` は MyGo ウィンドウを開いて `mygo://`
   プロトコル経由で同じ Chi ルーターをプロセス内で提供します。サイドカー
   プロセスはなく、デスクトップモードで余分なローカルポートも開きません。
4. **単一バイナリでのデプロイ**。Go バイナリにビルド済みの Vue フロントエンドを
   埋め込みます（`frontend/embed.go`）。バイナリ 1 つ、SQLite ファイル 1 つです。
5. **バッテリー同梱、ただし取り外し可能**。妥当なデフォルト値と最小限の設定。
   ライブラリとプロバイダーは `fyom.yaml` ではなく管理 API 経由でデータベース上で
   管理します。
6. **ソースファイルは読み取り専用**。fyom はメディアファイルや NFO サイドカーを
   一切変更しません（少なくとも alpha の間は）。カタログのメタデータは fyom の
   データベースにのみ存在し、管理者によるメタデータの編集は DB のみに反映され、
   次回のインポートで上書きされます。NFO への書き戻しはありません。

## 3. 実行モード

エントリポイント: サーバー/デスクトップは `cmd/fyom/main.go`、クライアント専用モバイルビルドは `cmd/fyom-mobile/main.go`。フラグのみ: `--mode`（`serve` |
`desktop` | `repair` | `backup`、デフォルトは `serve`）、`--db-path`、
`--log-level`、`--log-format`、repair 専用の `--apply` / `--library-id`、
backup 専用の `--backup-path`（必須）。`serve` サブコマンドは**存在
しな**く、`--config` フラグも `--no-ui` フラグもありません。

| モード | コマンド | 動作 |
|------|---------|----------|
| サーバー（デフォルト） | `./dist/fyom [--mode serve]` | Chi ルーター + 埋め込み SPA を `server.host:server.port`（デフォルト `0.0.0.0:27402`）で提供。ライブラリの自動更新スケジューラー、SIGINT/SIGTERM によるグレースフルシャットダウン |
| デスクトップ | `./dist/fyom --mode desktop` | デフォルトで MyGo ネイティブ UI ウィンドウ（1280×800、閉じるとトレイへ、トレイメニューは表示/終了。`internal/desktopui` にコンシューマー向けページと管理者向けページがあり、`internal/client` 経由で同じプロセス内 Chi ルーターと通信。再生は組み込み libmpv プレーヤー（`arixbit/mygo-player`）によるもので、外部プレーヤーへのフォールバックあり）。`FYOM_DESKTOP_UI=web` を指定すると、代わりに WebView 内 Vue のシェルが選択されます: `internal/desktop.NewHandler` は `/api/v1/*` をプロセス内 Chi ルーターへ、それ以外を埋め込みアセットへルーティングし、再生は Liberika によりページ内で実行され、ユーザーが操作する外部プレーヤーへのフォールバック（デスクトップのみ）が提供されます |
| モバイル（Android/iOS） | `task mobile:android` · `task mobile:ios` | 同じネットワーク上の fyom サーバーのクライアント：クライアント専用 `cmd/fyom-mobile` とフォークの libmpv ランタイムを使い、`internal/client` のリモートトランスポートで保存済みの複数サーバーの一つへ接続する。セッションはサーバーごとで、ローカルにライブラリを作らない。内蔵サーバーと Web フロントエンドはインポートしない（[mobile-client.md](mobile-client.md) を参照）。パッケージはデバッグ署名/未署名のテスト成果物で、ストア提出用ではない |
| 修復（一回限り） | `./dist/fyom --mode repair [--apply] [--library-id ID] [--db-path …]` | レガシーの破損データの修復/バックフィル（`internal/service.RepairService`）。**デフォルトはドライラン**で、`--apply` を指定すると修正を書き込みます（パスの正規化、ファイルシステムと照合した二重ネストパスの修正、NFO サイドカーのバックフィル、エピソードの再割り当てとユーザー状態の統合を伴う重複番組のマージ、孤立エピソードの再割り当て、ディスク上の NFO からのタイトル/一意 ID の更新）。コンテナー類の行は報告のみです。同じ操作は `POST /api/v1/admin/repair` でも実行できます。冪等であり、適用後に再実行すると修正可能な項目はゼロと報告されます |
| バックアップ（一回限り） | `./dist/fyom --mode backup --backup-path PATH [--db-path …]` | 一貫性のある SQLite スナップショット（`VACUUM INTO`、`internal/app/backup.go`）。サーバー実行中も安全です。出力先はまだ存在していてはいけません |


## 4. 技術スタック

| 層          | 選択                              | 理由                                      |
|----------------|-------------------------------------|------------------------------------------------|
| 言語       | Go 1.27.3                           | 単一バイナリ、高速、優れた標準ライブラリ              |
| HTTP フレームワーク | Chi v5                              | 軽量、標準ライブラリ互換、合成可能     |
| フロントエンド       | Vue 3 + Vite 8 + TypeScript         | 軽量、優れた DX、埋め込みが容易           |
| デスクトップシェル  | MyGo v1.0.0-beta.13（純 Go、cgo なし） | デフォルトでネイティブ UI（`internal/desktopui`）。`FYOM_DESKTOP_UI=web` の場合はシステム WebView + `mygo://` プロトコルによる Vue シェル。ウィンドウ/トレイ |
| ページ内プレーヤー | `@aimessoft/liberika-web` | FFmpeg WASM のデマックス + WebCodecs のデコード。ワーカー内の SoundTouch によるテンポ変更で、トリックプレイ時も音程を維持 |
| データベース       | SQLite（modernc.org/sqlite 経由）       | ゼロ設定、ファイルベース、CGO 依存なし     |
| マイグレーション     | 埋め込み SQL ランナー（`migrations/`） | `0001`–`0029`、外部ツール不要   |
| 設定         | Koanf（デフォルト < YAML < 環境変数 < フラグ） | 複数ソース、構造体マッピング。§9 を参照           |
| オブジェクトストレージ | AWS SDK Go v2（S3）                  | プリサイン URL、CDN ホストの置換           |
| ロギング        | slog（標準ライブラリ）                       | 構造化、高性能                         |
| Lint        | golangci-lint + ESLint              | 包括的、設定可能                    |
| ビルド          | Taskfile（`task build:backend` など） | YAML ベースのクロスプラットフォームタスクランナー        |

## 5. プロジェクトの範囲

### fyom が**行う**こと:

- 文脈駆動のパイプライン（ファイルシステムのスナップショット → 分類 → 解析 →
  照合）により、事前に整理されたメディアライブラリをインポートします
  （ユーザーがディレクトリまたは S3 バケットを指定し、fyom が NFO/XML
  サイドカーファイルを読み込みます）。
- サイドカーファイル由来の豊富なメタデータとともにメディア項目（映画、TV
  番組、エピソード）をカタログ化します（Jellyfin/Kodi 準拠の NFO。評価、
  一意 ID、セット、キャスト/ゲストスター、技術的なストリーム情報、ロゴを含む）。
- ソースから直接ストリーミングするための有効期限付き署名 URL を発行します。
  `LocalProvider` はプリサインされた `/media/{id}/…` ルートで提供し
  （Range 対応）、`S3Provider` は S3 のプリサイン URL を直接返します。
  S3/CDN ソースではメディアのバイト列がプロキシされることはありません。
- REST API（`/api/v1/`、§6 を参照）と Vue 3 の Web UI を提供します。
- 同じ UI/ルーターをラップし、fire-and-forget の外部プレーヤー再生を備えた
  MyGo デスクトップクライアントを提供します。
- ユーザー管理: JWT 認証（bcrypt）、サーバー側で検証する RBAC
  （admin/user）、ライブラリ単位の権限、視聴の進捗/状態。

### fyom が**行わない**こと:

- リアルタイムトランスコード（サーバーに FFmpeg はありません）。
- メタデータのスクレイピング/エージェント参照（TMDB/TVDB API の呼び出しなし）。
- 予告編の再生や NFO の `<trailer>` からのリンク（解析はしますが、意図的に
  保存もレンダリングもしません。予告編の値は通常、直接的なメディアではなく
  プロバイダーの視聴ページであり、fyom はリモートの画像/メディア参照を
  取得もホットリンクもしないためです）。
- メディアファイルのプロービング（ffprobe なし）。
- ディスク上のメディアファイルや NFO サイドカーの変更（ソースは読み取り専用、
  少なくとも alpha の間は。NFO への書き戻しや階層的なオーバーライドなし）。
- ライブ TV/DVR。
- プラグインシステム。

## 6. API 契約

特に記載がない限り、すべてのエンドポイントは `/api/v1/` 配下にあります。
JSON のリクエスト/レスポンス（`pkg/response` による統一エンベロープ、
`pkg/errors` 由来の安定した `error_code` を含む）。ルート登録は
`internal/server/server.go` が正であり、この表は要約です。

### パブリック

| メソッド | パス | 説明 |
|--------|------|-------------|
| GET | `/api/v1/health`, `/api/v1/version` | ヘルスチェック/ビルドバージョン |
| GET | `/healthz`, `/readyz`, `/version` | 診断（プレフィックスなし） |
| GET | `/api/v1/system/status` | システム状態（`supported_locales` など） |
| POST | `/api/v1/system/initialize` | レガシーの初回セットアップエンドポイント。通常のフローには含まれません（下記参照） |
| POST | `/api/v1/auth/register`, `/api/v1/auth/login` | 登録/ログイン（JWT） |
| GET | `/api/v1/auth/oidc/config` | OIDC 可用性プローブ（`enabled`、`display_name`） |
| GET | `/api/v1/auth/oidc/login` | OIDC フローを開始（プロバイダーへ 302 リダイレクト。無効時は 404） |
| GET | `/api/v1/auth/oidc/callback` | プロバイダーのコールバック。ワンタイム交換コードまたは汎用エラーフラグを付けてログインページへリダイレクト |
| POST | `/api/v1/auth/oidc/exchange` | ワンタイムコードをセッションと交換（ペイロードはログインと同一） |
| POST | `/api/v1/auth/oidc/native/start` | ループバックリダイレクト URI のネイティブアプリフローを開始。認可 URL と state を返します（PKCE verifier/nonce はサーバー側に保持） |
| POST | `/api/v1/auth/oidc/native/finish` | code + state でネイティブフローを完了。セッションペイロードを返します（ログインと同一） |

初回起動時は**設計上ユーザーがゼロ**です。バックエンドは管理者アカウントや
パスワードを生成しません。ユーザーが存在しない間は登録が開かれており、
`/auth/register` で最初に作成されたアカウントが管理者になります
（既存の `Register` ロールルール）。ユーザーが 1 人でも存在すると、登録は
`allow_registration` 設定（デフォルトはクローズ）に従い、
`/system/status` が実効値を報告します（ユーザーゼロの間は
`allow_registration=true`）。`/setup` ルートは存在せず、デスクトップの
自動認証セッションもありません。デスクトップモードはブラウザーと同様に
`/login` に到達します。システム状態 `initialized` は導出値です
（`userCount > 0` またはレガシー設定）。フロントエンドはユーザーゼロの状態を
エラーではなく準備完了として扱います。

### 認証済み（JWT Bearer。ユーザーレコードは DB と再照合）

| メソッド | パス | 説明 |
|--------|------|-------------|
| GET | `/api/v1/auth/me` | 現在のユーザー情報 |
| PUT | `/api/v1/auth/me/password` | パスワード変更 |
| PUT | `/api/v1/auth/me/preferences` | ロケール設定 |
| GET | `/api/v1/libraries` | アクセス可能なライブラリ |
| GET | `/api/v1/library` | メディア一覧（ページネーション、フィルタリング可） |
| GET | `/api/v1/library/continue` | 視聴を継続するリスト。既定は 20 件で、未完了の進捗が新しい順。任意の `limit`（1–100）と `show_id`（その番組のエピソードのみ）。 |
| GET | `/api/v1/library/by-status` | ユーザー状態別のメディア |
| GET | `/api/v1/library/jobs/{id}` | インポートジョブの状態 |
| GET | `/api/v1/library/{id}/episodes` | 番組のエピソード一覧 |
| GET | `/api/v1/library/{id}` | 単一項目の詳細 |
| GET/PUT | `/api/v1/media/{id}/progress` | 視聴の進捗（`{position,duration,finished}` または `{played:true}`） |
| GET/PUT | `/api/v1/media/{id}/status` | ユーザー状態（watching/want_to_watch/watched/dropped/none） |
| POST | `/api/v1/library/import` | インポートをトリガー（管理者のみ） |
| DELETE | `/api/v1/library/{id}` | カタログから項目を削除（管理者のみ） |

`/auth/refresh` エンドポイントは存在しません。

シングルトンの `guest` アカウント（ロール `guest`、マイグレーション 0025）は、
管理者が設定で有効にすると（`guest_enabled`）、匿名の読み取り専用ブラウジングを
可能にします。起動時に `EnsureGuest` により無効状態でシードされ、
パスワードや OIDC でログインすることは決してできず、ユーザー数
（初回実行時/管理者のセマンティクス）にも、ライブラリへの一括許可にも
含まれません。Authorization ヘッダーがない場合、認証ミドルウェアはゲスト
ID を注入し（無効な間は理由 `guest_disabled` 付きの 401。不正なトークンが
ゲストに格下げされることはありません）、続く `GET /auth/me` はフロントエンドの
プローブ用にゲストプロファイルを返します。ゲストのライブラリアクセスは、
他のユーザーと同じ `library_permissions` 行から解決されます（権限ページで
許可してください）。すべての書き込み操作（進捗、状態、設定、パスワード、
外部再生）は `RequireNotGuest` によりゲストに対して拒否されます。汎用の
`users.disabled` フラグも、通常の無効化アカウントのログインとトークン使用を
ブロックします。

### 管理者（JWT + `RequireAdmin`。`/api/v1/admin` 配下）

統計、インポートジョブ、設定（GET/PUT）、メディアの一覧/削除、
欠落項目の一覧/削除、ライブラリの CRUD + `DELETE /libraries/{id}/items`
+ `POST /libraries/{id}/refresh` + `POST /libraries/{id}/check-missing`、
権限（GET/PUT）、プロバイダーの CRUD、そして `POST /repair`
（レガシーの破損を修復。`dry_run:false` / `--apply` がない限りドライラン）。
`registerAdminRoutes` を参照してください。

### プリサインメディア（JWT ではなく署名 URL が必要）

`RequireValidPresign`（HMAC-SHA256、パスに紐付け）が認可します:

| メソッド | パス | 説明 |
|--------|------|-------------|
| GET | `/api/v1/media/{id}/stream` | メディアファイル（Range 対応） |
| GET | `/api/v1/media/{id}/poster` | ポスター/サムネイル画像 |
| GET | `/api/v1/media/{id}/backdrop` | 背景画像 |
| GET | `/api/v1/media/{id}/logo` | ロゴ画像 |

## 7. データモデル

正となるスキーマ: `migrations/0001`–`0029`（埋め込み、
`internal/repository` により適用）。Go の型は `internal/model/models.go`。
主要なテーブル:

- `users`。UUID、ユーザー名（一意）、bcrypt パスワード、`role`
  （admin/user）、`preferred_language`。
- `media_items`。映画/番組/エピソードのカタログ: タイトル/年/評価、
  `file_path`（レガシー）に加えて `root_path`/`primary_path`/`nfo_path`、
  ポスター/背景/ロゴのパス、`parent_id`（エピソード → 番組）、
  シーズン/エピソード、`provider_id`、`library_id`、状態、豊富な NFO
  フィールド（ジャンル、スタジオ、俳優、一意 ID、セット、技術的なストリーム
  情報、0015 の Jellyfin 拡張カラム）。可変長フィールド（ジャンル/俳優/一意 ID/字幕言語など）は
  SQLite 内で JSON 文字列として保存され、`json_each()`
  メンバーシップクエリによりサーバー側でフィルタリングされます
  （`docs/history/roadmap-2026-12.md` の「アーキテクチャノート — JSON
  ストレージとクエリの負債」を参照）。
  1 つのフォルダー内の同一映画の複数バージョン（Jellyfin 方式の命名）は
  `version_group_id`/`version_label`/`version_is_default`
  によりグループ化されます（マイグレーション 0023）。一覧に表示されるのは
  デフォルトバージョンのみで、詳細レスポンスにはソース選択用にすべての
  バージョンが含まれ、進捗/状態はデフォルトバージョンに正規化されます。
- `libraries` + `library_permissions`。DB 管理されるライブラリと
  ライブラリ単位のアクセス制御。
- `providers`。ストレージプロバイダー（`local` はシード済み。S3 等は管理 API
  経由）。
- `user_media_status`。ユーザーごとの意向状態。`watch_progress`。
  ユーザーごとの再生位置。
- `import_jobs`。インポートの追跡。0017 のサマリーフィールド
  （scanned/imported/updated/skipped/warnings/duration）を含みます。
- `system_settings`。キー/値の設定（登録の切り替え、
  `default_locale`、ライブラリ単位の更新間隔）。

## 8. ディレクトリ構成

```
fyom/
├── cmd/fyom/            # main.go (--mode dispatch), desktop.go (MyGo shell)
├── cmd/fyom-mobile/     # クライアント専用 Android/iOS エントリ（サーバー・フロントエンドなし）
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

## 9. 設定

### サーバー設定 — `configs/fyom.yaml`

リポジトリにコミットされている唯一の設定ファイルです。`<cfgPath>` が空の
場合（両方のエントリポイントが該当）は `configs/fyom.yaml` から読み込まれ、
`./fyom.yaml` にフォールバックします。キー（構造体:
`internal/config/config.go`）:

```yaml
server:   { host: "0.0.0.0", port: 27402, mode: "release" }
database: { db_path: "./data/fyom.db", max_open_conns: 25, max_idle_conns: 5,
            conn_max_lifetime_seconds: 300 }
auth:     { jwt_secret: "",   # empty = resolved at startup, see below
            token_expiry_hours: 24, presign_expiry_hours: 24 }
log:      { level: "info", format: "json" }
discovery: { enabled: true, name: "" }  # serve モードのみ。名前が空ならホスト名
```

- 優先順位はコードで実装されています（正となる定義は `config.Load` の
  ドキュメントコメントを参照）: 組み込みデフォルト < 設定ファイル
  （`configs/fyom.yaml`、次に `./fyom.yaml`。後のファイルがキーごとに
  優先） < `FYOM_*` 環境変数 < CLI フラグ（`--db-path`、`--log-level`、
  `--log-format`）。フラグは `app.Run` / `app.NewDesktopRuntime` により
  両モードで適用されます。環境変数名はキーパスをアンダースコアでつないだ
  ものです（  `FYOM_SERVER_PORT`、`FYOM_LOG_LEVEL`、`FYOM_AUTH_JWT_SECRET`、
  `FYOM_AUTH_TOKEN_EXPIRY_HOURS`、`FYOM_AUTH_PRESIGN_EXPIRY_HOURS`、
  `FYOM_DATABASE_DB_PATH` など。`envKeyMap` 経由）。
  `FYOM_DB_PATH` は DB パスの文書化されたエイリアスであり、両方が設定されて
  いる場合は `FYOM_DATABASE_DB_PATH` より優先されます。


- `database.db_path` が空の場合 ⇒ `<binary-dir>/fyom.db`。
- **JWT シークレット**: デフォルトの署名シークレットはありません。
  `resolveJWTSecret`（internal/app）は、明示的に設定されたシークレットが
  あればそれを使用し、なければデータベースに永続化されたランダムな
  シークレット（`system_settings.auth_jwt_secret`）を再利用し、初回使用時に
  生成します。以前よく知られていたデフォルト値（`change-me-in-production`）は
  未設定として扱われるため、そのままのデプロイ環境はアップグレード時に
  永続化されたランダムシークレットへローテーションされます（再ログインが
  1 回必要。パスワードには影響しません）。`FYOM_AUTH_JWT_SECRET` または
  `auth.jwt_secret` を設定して明示的に管理/ローテーションしてください。
  この値がログに記録されることはありません。
- ライブラリとプロバイダーは YAML には**含まれません**。
  `/api/v1/admin/libraries` と `/api/v1/admin/providers` 経由で DB 上で
  管理されます。
- **LAN ディスカバリー**: `discovery.enabled` が true のとき、serve モードは
  TCP リスナーのバインド成功後に mDNS で `_fyom._tcp` を通知します。
  TXT レコードにはプロトコルバージョン、永続化されたランダムなノード ID
  （マイグレーション 0032）、表示名（`discovery.name`、空ならホスト名）が
  含まれます。デスクトップランタイムはプロセス内で動作し、通知しません。
  `FYOM_DISCOVERY_ENABLED=false` で無効化でき、ループバックと
  ポイントツーポイントのインターフェースは除外されます。クライアント
  シェル（`internal/desktopui.LAN`）はサーバー画面で同じサービスを
  ブラウズします。電話は保存済みのリモートサーバーのみを使います。
  ネイティブデスクトップシェルは同じ画面に内蔵スタンドアロン
  ランタイムによる「このデバイス」を常設し、既定でそこから起動して
  前回の選択を保持します。ローカルと接続中のリモートサーバーの
  どちらも管理できます。`FYOM_DESKTOP_UI=web` の
  フォールバックはローカル専用です。
  スキャンは候補一覧を作るだけで、追加はユーザー操作で、保存して
  接続する前に通常のシステム状態エンドポイントへ到達確認を行います。Android では
  `internal/discovery/mobileplugin` が Go の生マルチキャストソケット
  ではなく `NsdManager` でブラウズします。Android 11 以降はその経路
  ではインターフェースを列挙できません。iOS では生のマルチキャスト
  ソケットではなく Network.framework の Bonjour
  （`NWBrowser`/`NWConnection`）を使います。アプリは
  `NSLocalNetworkUsageDescription` と `_fyom._tcp` Bonjour サービスを
  宣言し、別途承認が必要なマルチキャスト entitlement は不要です。
  ネイティブコンパイルと実機 QA は環境依存です。


### OIDC シングルサインオン — `auth.oidc`

オプションの単一 Issuer による OIDC ログイン: PKCE 付きの認可コード
フローで、ID トークンはプロバイダーの discovery/JWKS で検証されます
（`coreos/go-oidc`）。`enabled` が true で `issuer`/`client_id` が設定
されている場合を除き、無効です。無効な間、OIDC エンドポイントは 404 として
振る舞い、ログインページは SSO ボタンを非表示にします。ID は
`(issuer, sub)` をキーとし（マイグレーション 0024）、ログイン成功時には
パスワードログインと同じセッション JWT が発行されます。コールバックは
フロントエンドにワンタイム交換コードを渡すため、セッショントークンが
リダイレクト URL に現れることはありません。ネイティブデスクトップ UI は
使い捨てのループバックリスナー（RFC 8252）で SSO を仲介します:
`native/start` は PKCE verifier、nonce、リダイレクト URI を state をキーに
サーバー側へ保存し、システムブラウザー用の認可 URL を返します。プロバイダーは
ループバック URI へリダイレクトし、`native/finish` が一度しか使えない
state を消費してコードを通常のセッションペイロードと交換します。受け付け
られるのは単純なループバックリダイレクト URI（`127.0.0.1`/`localhost`/`::1`、
http、クエリ/フラグメントなし）のみです。

| キー | 用途 |
|---|---|
| `issuer` | プロバイダー discovery のベース URL |
| `client_id` / `client_secret` | OAuth クライアント資格情報。ファイルよりも `FYOM_AUTH_OIDC_CLIENT_SECRET` 環境変数の使用を推奨 |
| `redirect_uri` | プロバイダーに登録した正確なコールバック URL（デフォルト: リクエストの origin から導出される `/api/v1/auth/oidc/callback`） |
| `scopes` | デフォルトは `openid`、`profile`、`email` |
| `display_name` | ログインボタンのラベル接尾辞（デフォルト `SSO`） |
| `auto_register` | 初回 OIDC ログイン時に fyom ユーザーをプロビジョニング（デフォルト true） |
| `link_by_verified_email` | 検証済みメールアドレスが既存アカウントのユーザー名と一致する場合に紐付け（デフォルト false） |
| `username_claim` | ユーザー名として最初に試すクレーム（デフォルト `preferred_username`。フォールバック順: email、name、subject から導出） |
| `admin_claim` / `admin_values` | プロビジョニング時に管理者ロールを付与するクレーム値 |

同じキーは管理パネル（設定ページの OIDC セクション）から管理でき、
`system_settings` に `oidc_*` キーとして保存され、再起動なしで次回の
ログイン時に適用されます（プロバイダーの discovery は issuer/client/secret
単位でキャッシュされます）。優先順位は低い方から、設定ファイル、DB の
パネル値、そして解決のたびに読み直される `FYOM_AUTH_OIDC_*` 環境変数の
順であり、したがって環境変数が常にパネルより優先されます。設定 API に関する
注意: `oidc_client_secret` は書き込み専用です（GET は代わりに
`oidc_client_secret_configured` を返し、空の PUT は保存済みのシークレットを
保持します）。issuer/リダイレクト URI は http(s) URL でなければならず、
scopes/admin 値は DB 内では文字列の JSON 配列です。
### デスクトップ設定 — `fyom-desktop.json`（このリポジトリには含まれません）

デスクトッププレーヤーの設定はリポジトリの外、`fyom.yaml` の外にあり
ます。`internal/desktop.LoadConfig("")` はプラットフォームのユーザー
設定パス（`PlatformConfigPath()`）のみを読み込みます。現在のコードに
リポジトリローカルの `configs/fyom-desktop.json` へのフォールバックは
ありません。

- Windows: `%APPDATA%\fyom\fyom-desktop.json`
- macOS: `~/Library/Application Support/fyom/fyom-desktop.json`
- Linux: `${XDG_CONFIG_HOME:-~/.config}/fyom/fyom-desktop.json`

スキーマ（`internal/desktop.Config`）:

```json
{
  "player": {
    "command": "mpv",
    "args": [],
    "allowedRoots": ["/media"]
  }
}
```

ファイルが存在しない場合 ⇒ デフォルト値が使われます（エラーにはなりません）。
環境変数による上書きはファイルの後に適用され、空の値がファイルの設定を
上書きすることはありません: `FYOM_EXTERNAL_PLAYER`、
`FYOM_EXTERNAL_PLAYER_ARGS`（カンマ区切り）、`FYOM_ALLOWED_ROOTS`
（OS のパスリスト区切り文字）。現在のコードには `FYOM_DESKTOP_CONFIG` や
`FYOM_MPV_BIN` の扱いはありません。`docs/desktop-config.md` を参照して
ください。

## 10. デプロイ

### 単一バイナリ（デフォルト）

```bash
task build:backend                 # → dist/fyom (frontend embedded)
./dist/fyom                        # serve mode (default): :27402 + embedded UI
./dist/fyom --mode desktop         # MyGo desktop window, same binary
```

リリースパッケージはバリアントごとに分かれています。`fyom-server-...`
アーカイブにはサーバーバイナリ `fyom`（desktop タグなしでビルドされ、
そのまま実行するとデフォルトで serve）が含まれ、`fyom-desktop-...`
アーカイブにはデスクトップバイナリ `fyom-desktop`（desktop タグ付き。
そのまま実行すると `cmd/fyom` の実行ファイル名によるディスパッチで
デフォルトが desktop になり、`-mode` でどちらの既定値も上書きできます）が
含まれます。Linux の `.deb` はデスクトップ専用で、macOS の `.dmg` には
デスクトップの `.app` のみが同梱されます。

Go バイナリは `frontend/embed.go` の `//go:embed` により、ビルド済みの Vue
フロントエンドを埋め込みます。バイナリ 1 つ、SQLite ファイル 1 つ。
フロントエンドを別途デプロイする必要はありません。API のみ/
`--no-ui` モードは存在せず、serve モードでは常に埋め込みの静的ルートが
登録されます。

### Docker/パッケージング

`docker/Dockerfile` と `task build:docker` を参照してください（BuildKit が
必要です。buildx プラグインがない場合、Taskfile は Nix ストアから自動的に
用意します）。イメージは**マルチアーキテクチャ**（`linux/amd64` +
`linux/arm64`）です。`build-docker` ワークフローはマルチアーキテクチャの
マニフェストを GHCR にプッシュし、タグではアーキテクチャ別のイメージ
tarball（`fyom-<tag>-linux-{amd64,arm64}.tar.gz`）もプッシュします。
Dockerfile は `$BUILDPLATFORM` のステージからクロスコンパイルし（フロント
エンドと Go のビルドはネイティブで実行され、Alpine ランタイムステージのみが
ターゲットアーキテクチャです）、サーバービルドは `-tags server` を使用し、
MyGo シェルは `desktop` ビルドタグ（`cmd/fyom/desktop.go`）の後ろに
ゲートされているため、Alpine ランタイムに適した静的リンクバイナリが得ら
れます。デスクトップのリリース成果物は `build-desktop` ワークフローで
ビルドされ、タグ付きの GitHub Releases にステージングされます:

| 成果物 | タスク | 生成元 |
|---|---|---|
| Linux サーバー tarball（`fyom-server-VERSION-linux-ARCH.tar.gz`、バイナリ `fyom`。ARCH は amd64/arm64） | `FYOM_VARIANT=server task build:tarball` | nix CI ジョブ（クロスコンパイル、CGO 無効） |
| Linux デスクトップ tarball（`fyom-desktop-VERSION-linux-ARCH.tar.gz`、`fyom-desktop` + デスクトップエントリ + アイコン） | `FYOM_VARIANT=desktop task build:tarball` | nix CI ジョブ（クロスコンパイル、CGO 無効） |
| Linux デスクトップ `.deb`（`fyom-desktop-VERSION-linux-ARCH.deb`、`/usr/bin/fyom-desktop` + デスクトップエントリ + アイコン） | `task package:linux:deb`（`dpkg-deb` が必要。Nix シェル内にあります） | nix CI ジョブ（クロスコンパイル、CGO 無効） |
| macOS サーバー zip（`fyom-server-VERSION-macos-ARCH.zip`、単体の `fyom` バイナリ） | `task package:macos:server` | Linux CI ジョブ（クロスコンパイル、CGO 無効） |
| macOS デスクトップ zip + dmg（`fyom-desktop-VERSION-macos-ARCH.zip/.dmg`、`fyom.app` バンドル） | `task package:macos:app` | Linux CI ジョブ（クロスコンパイル、CGO 無効。dmg はパッカーがあるときだけ） |
| Windows zip（`fyom-server-VERSION-windows-ARCH.zip` / `fyom-desktop-VERSION-windows-ARCH.zip`、それぞれバイナリ 1 つ。ARCH は x64/arm64） | `FYOM_VARIANT=... task package:windows:zip` | Windows CI ジョブ（x64 はネイティブ、arm64 はクロスコンパイル、CGO 無効） |

成果物のファイル名には `VERSION` が埋め込まれます（Taskfile の変数で、CI
では git タグに由来します。`.deb` のバージョンは数字で始まるよう正規化
されます）。バンドルは現在**未署名**です（コード署名/公証なし。
Gatekeeper/SmartScreen の警告が想定されます。[ROADMAP](ROADMAP.md) の
「Desktop」配下で追跡されています）。

### 安全なデプロイに関する前提

fyom には TLS もトークン失効リストも組み込まれていません。デプロイの
硬化は運用者の責任です。

- **露出レベル**: デスクトップアプリは TCP ポートを一切バインドしません
  （プロセス内ハンドラー）。そのため信頼境界はローカルの OS ユーザーです。
  serve モードは設定されたホストとポート（デフォルトは `configs/fyom.yaml` の
  0.0.0.0:27402）をバインドします。LAN への露出は信頼できるネットワークに
  限るものとして扱い、平文 HTTP のインスタンスを公開インターネットに
  晒してはいけません。serve モードはデフォルトで mDNS により名前とポートも
  通知します。発見されたノードは候補アドレスにすぎず、信頼された ID では
  ありません。クライアントは従来どおり到達性チェックとログインを行います。
- **TLS とリバースプロキシ**: serve モードの手前にリバースプロキシ（例:
  Caddy や nginx）を置き、そこで HTTPS を終端します。これはページ内再生にも
  必要です。ページ内再生にはセキュアコンテキスト（localhost または HTTPS）が
  必要だからです。Authorization ヘッダーを保持し、`/api/` のプロキシ
  キャッシュを無効化し、Range リクエストと長いタイムアウトを許可して、fyom
  経由のローカルプロバイダーのストリーミングが機能し続けるようにして
  ください。
- **認証境界**: ブラウザーのセッションはステートレスな JWT（アクセス
  トークンはデフォルトで 24 時間）であり、すべてのリクエストで DB と再照合
  されるため、ユーザーの削除やロール変更は即座に反映されます。パスワード変更
  は既存のトークンを失効させません。`FYOM_AUTH_JWT_SECRET` をローテーション
  すると、すべてのセッションが一度に無効になります。デスクトップランタイムは
  ローカルの OS ユーザーを信頼し、外部再生はデスクトップのみに限定されます
  （サーバーホストがクライアントのリクエストに応じてプレーヤーを起動する
  ことは決してありません）。
- **データの安全**: `./dist/fyom --mode backup --backup-path PATH` で
  バックアップしてください（一貫性のある `VACUUM INTO` スナップショットで、
  サーバー実行中も安全です。出力先はまだ存在していてはいけません）。データ
  ベースファイルと `configs/fyom.yaml` の読み取り権限を保護してください。
  データベースにはパスワードハッシュと、シークレットが設定されていない場合の
  永続化された JWT シークレットが含まれます。
