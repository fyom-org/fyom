<div align="center">
<br />

# fyom - *For Your Own Media*

**軽量でセルフホストできるメディアカタログ —— トランスコードなし、スクレイプなし、手間なし。**

[![License](https://img.shields.io/badge/LICENSE-GPL--3.0--only-blue.svg)](LICENSE)
[![Status](https://img.shields.io/badge/Status-Stable-green.svg)]()
[![Go](https://img.shields.io/badge/Go-v1.27+-00add8.svg?logo=go)](https://go.dev)
[![Vue](https://img.shields.io/badge/Vue-v3-42b883.svg?logo=vuedotjs)](https://vuejs.org)
[![MyGo](https://img.shields.io/badge/MyGo-blue)](https://github.com/egoist/mygo)

</div>

---

> ✅ **現在のリリース**
>
> fyom `v26.12.26` は 2026-12-26 に公開された最新リリースです。
> 初の正式リリースは `v26.12.24`（2026-12-24）です。
>
> コア機能は動作しますが、開発の継続に伴い、荒い部分や破壊的な変更、洗練の足りない箇所が出てくることを想定してください。
>
> 何かが壊れたら issue を開いてください。あなたはこのプロジェクトの構築を手伝っているのです。

---

## fyom とは？

**fyom はメディアサーバーではありません。メディアカタログであり、リソースディスパッチャーです。**

あなたのメディアファイルはすでに整理され、NFO メタデータにもすでにタグが付いています。fyom はそれを尊重します。トランスコードもしません。プロキシもしません。スクレイプもしません。手持ちのコンテンツをカタログ化し、有効期限付きの署名付き URL をメディアプレーヤーに渡して、ソースから直接ストリーミングさせるだけです。

その結果は？**3 秒未満で何を見るか決められる**、美しく軽快なライブラリインターフェースです。そして、そのまま実際に視聴できます。

**2 つのモード、1 つのバイナリ：**

- **サーバー / ヘッドレス** —— `./dist/fyom`（デフォルトは `--mode serve`）。ブラウザで `http://your-server:27402` を開けば完了です。
- **デスクトップ** —— MyGo ネイティブ UI をデフォルトでネイティブウィンドウに表示（コンシューマーページと管理者ページを含み、WebView は使用しません。libmpv ベースの内蔵プレーヤーは字幕・音声トラック選択に対応し、外部プレーヤーもワンクリックで起動できます）。デスクトップアプリは既定でスタンドアロン動作し、同じシェルからネットワーク上の fyom サーバーを追加して切り替えることもできます。`FYOM_DESKTOP_UI=web` を設定すると、ローカル専用の WebView 内 Vue シェル（ブラウザと同じ UI、対応環境ではページ内で Liberika 再生）に切り替わります。

---

## アーキテクチャ概要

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

**十分に価値のある技術選定：**

| レイヤー | 選択 | 理由 |
|---|---|---|
| バックエンド | Go | 単一バイナリ、高速、優れた標準ライブラリ |
| HTTP | Chi | 軽量、組み合わせ可能、標準ライブラリ互換 |
| フロントエンド | Vue   + Vite | リアクティブ、優れた開発体験、埋め込みが容易 |
| デスクトップ | MyGo   | 純 Go（cgo なし）、デフォルトでネイティブ UI（`FYOM_DESKTOP_UI=web` で Vue のシステム WebView シェル）、ウィンドウとトレイのライフサイクル管理 |
| データベース | SQLite (modernc) | ゼロ設定、ファイルベース、CGO への依存なし |
| 認証 | JWT | ステートレス、ユーザーを DB に照会して再確認、両方のモードで動作 |
| ビルド | Taskfile | 使いやすく、すべてをまとめる `task` ひとつ |
| i18n | vue-i18n | en、zh、ja —— 更新なしでホットスワップ |

---

## 機能

### ✅ 現在利用できるもの

**ライブラリとカタログ**
- 本物のメディアセンターのような感覚の、ダークテーマのポスターウォールグリッド
- NFO インポート（Kodi / tinyMediaManager 形式）—— 映画、シリーズ、エピソード
- 項目ごとのメタデータ：ジャンル、スタジオ、キャスト、制作陣、評価、タグ、セット/コレクション
- Jellyfin 準拠の NFO 仕様と 13 個の拡張 DB カラム
- シリーズ → エピソードの階層とシーズン間のナビゲーション
- デバウンス入力と AbortController を備えた検索
- 種別フィルター、ジャンルフィルター、並べ替え（タイトル、年、評価、追加日）
- 「続きを見る」「見たい」「最近追加」の行を備えたダッシュボード（CSS scroll-snap による横スクロール）
- メディア詳細ページ：没入感のある背景画像、ラベル付きの詳細情報（ジャンル、監督、脚本、スタジオ、国、タグ、ソース別の評価）、ローカライズされた俳優サムネイル付きのキャスト写真、ゲスト出演者、外部 ID リンク（IMDb/TMDB/TVDB）、技術メタデータ
- ロゴの表示（clearlogo.png / logo.png の自動検出）
- 同一映画の複数バージョン（Jellyfin 方式）。詳細ページと再生ページにバージョン選択機能を備える

**再生**
- Liberika（WASM）ブラウザ内プレーヤー：FFmpeg WASM のデマックス + WebCodecs によるデコードで生の MKV を再生、libass による ASS 字幕/フォントに対応（serve/browser モード）。ワーカー内の SoundTouch テンポによりピッチを維持した早送り/巻き戻し再生を実現（`@fyom-org/liberika-web`、liberika の fyom-org フォークビルド）
- エピソードの連続再生フロー：終了時にプレーヤーが自動で次のエピソードへ進み、プレーヤーのコントロールとエピソード詳細ページの両方に前/次のエピソードボタンを備える
- プレーヤーキャンバス上のタッチジェスチャー：横方向のスワイプでシーク（ドラッグ中はプレビュー、離した時点で確定）、左半分の縦スワイプで輝度を調整（暗くなるオーバーレイ）、右半分で音量を調整、長押しで再生速度を一時的にブースト。ハンドヘルド端末の全画面ではシステムバーを隠して横向きに固定し、映像を切り欠きの下まで広げ、次のエピソードでも全画面を維持
- デスクトッププレイヤー上でマウスホイールやトラックパッドをスクロールして音量を調整できます
- デスクトップ再生：ネイティブのデスクトップ UI はローカルファイルとストリーミング（S3）ソースを内蔵の libmpv ベースのプレーヤーで再生し（字幕・音声トラック選択、チャプター、レジューム位置の書き戻し）、検出された外部プレーヤー（mpv/VLC クラス）で任意の項目を保存済みのレジューム位置から再生することもできます。`FYOM_DESKTOP_UI=web` シェルは、WebView に WebCodecs がない場合（例：Linux WebKitGTK）やコーデックが未対応の場合に外部プレーヤーへフォールバックします —— デスクトップランタイムのみで、サーバーホストから起動されることはありません
- 機能プローブ（Worker + OffscreenCanvas）がストリームの途中で失敗するのではなく、事前にページ内再生の可否を診断
- プリサインド URL（HMAC-SHA256、パスに紐づく署名）—— S3、ローカルディスク、CDN に対応
- 視聴進捗の記録と自動ステータス遷移（なし → 視聴中 → 視聴済み）

**アクセス制御**
- bcrypt によるパスワードハッシュ付き JWT 認証
- RBAC：Admin / User ロールをサーバー側で強制（クライアント側にロールを保存しません）
- 実用的な UI を備えたライブラリ単位のアクセス制御
- オプションの OIDC シングルサインオン（ブラウザモード、Web デスクトップシェル、およびループバックコールバックによるネイティブデスクトップ UI —— 設定 `auth.oidc`、docs/ARCHITECTURE.md のセクション 9 を参照）
- オプションの読み取り専用ゲスト閲覧（デフォルトで無効。管理者が設定で有効化し、権限でライブラリを許可します。有効にすると、どちらのログインページにもゲスト入口が表示されます）
- 管理者向けナビゲーションごとに API 経由で RBAC のルートガードを検証
- 初回起動時のセルフ登録：ユーザーがゼロの状態では `/register` が開かれており、
  最初に登録されたアカウントが管理者になります

**インポートパイプライン**
- コンテキスト駆動のスキャンパイプライン：ファイルシステムのスナップショット → 分類 → 解析 → 照合。解析前シグネチャにより、変更のないバージョングループ以外の候補の NFO 読み取りをスキップ
- 通常メディアをバッチでコミットしてスキャン中から表示。Web/ネイティブ Library は実行中のインポートで表示済みカードを更新し、完了時に最終照合
- 再インポートは冪等（安定したシリーズ ID による INSERT OR IGNORE）
- グループ化/コンテナディレクトリの走査
- リアルタイムポーリングによるインポートジョブの進捗（scaleX のプログレスバー）
- 自動リフレッシュのスケジュール（手動 / 毎時 / 6 時間ごと / 毎日 / 毎週）

**管理**
- 専用の `/admin` レイアウト（ユーザー体験から視覚的に分離）
- システムヘルス概要：レスポンシブな指標、インポート/ストレージ状態、実行中タスクを保持するインポート履歴の確認付き消去
- プロバイダー管理（CRUD、有効化/無効化）
- ユーザー管理（一覧、昇格/降格、削除、最後の管理者の保護）
- 欠落項目の検出を備えたライブラリの CRUD
- 旧データの修復（`./dist/fyom --mode repair`、デフォルトはドライラン。書き込むには `--apply`）—— 古いインポーターのバグに起因する重複シリーズ、古いパス、不正な NFO 由来 ID を修復します
- 設定ページ（登録のオン/オフ、システムのデフォルト言語、ライブラリごとの自動リフレッシュ）

**国際化**
- 3 ロケール：英語、簡体字中国語（中文）、日本語（日本語）
- ロケールに応じた日付/時刻/長さ/数値/ファイルサイズの書式
- バックエンド駆動の動的な `supported_locales`
- 国旗、キーボードナビゲーション、ARIA セマンティクスを備えた言語切り替え
- ページの再読み込み不要 —— vue-i18n によるホットスワップ

**デスクトップランタイム**
- クローズ・トゥ・トレイ（ウィンドウを閉じると非表示）とトレイメニューからの実際の終了シーケンスを備えた MyGo システムトレイ
- ネイティブ UI（`internal/desktopui`）は、内蔵スタンドアロンランタイムへはプロセス内の Chi ルーター（`internal/client.NewInProcess`）経由、保存済みリモートサーバーへは HTTP 経由で通信します —— WebView なし、サイドカープロセスなし、ローカルモードではローカル TCP ポートなし。`FYOM_DESKTOP_UI=web` の場合、ローカル専用の WebView シェルを `mygo` プロトコルスキーム経由でプロセス内から配信します
- Web シェルのリクエストは `mygo://localhost/` で同一オリジンとして維持されます（Web シェルのみ）

**セキュリティ**
- ロールは localStorage から完全に排除 —— すべての管理者チェックはサーバー側で値が投入される Pinia ストアを使用
- デスクトップ WebView 向け CORS ミドルウェア（chi のプリフライト修正）
- 厳格な静的アセットのフォールバック（アセットへの 404 では HTML を返しません）
- ハッシュ付きアセットには不変キャッシュ、HTML には `no-cache`

### 🚧 今後の予定

- 計画中の作業は [ROADMAP](docs/ROADMAP.md)、リリース済みの変更は
  [CHANGELOG](CHANGELOG.md) を参照してください
- モバイルクライアントは公開済み：Android / iOS アプリが同じネットワーク上の
  fyom サーバーへ接続します。`v26.12.24` 以降、モバイルはクライアント
  専用パッケージです（内蔵サーバーと Web フロントエンドを含みません）

---

## クイックスタート

### 前提条件

- **Go** 1.27+
- **Bun**（パッケージマネージャーおよびスクリプトランナー。`nix develop` で提供）+ **Node.js ≥26**（一部のビルドスクリプトは `node` を直接呼び出します）
- **MyGo デスクトップの前提条件**（Linux のみ）：GTK 4（`nix develop` で提供されます。WebKitGTK 6.0 は `FYOM_DESKTOP_UI=web` シェルのみで必要。パッケージ済みのデスクトップビルドには自己完結型の libmpv ランタイムが同梱され、ソースから実行する場合は `task desktop:mpv-lib` により固定バージョンのバンドルが `.mygo/native` にダウンロードされます —— それ以外の場合は外部プレーヤーへフォールバックします）
- **Task** —— `go install github.com/go-task/task/v3/cmd/task@latest`
- **Nix（任意だが推奨）** —— <https://nixos.org>（`nix develop` で完全な開発環境に入ります）
  Nix の開発シェルは Linux（amd64/arm64）と Apple Silicon に対応しています。Intel Mac では Go/Bun/Node/Task を直接インストールしてください（バージョンは macOS の CI ジョブに準拠）。

### サーバー / ヘッドレスモード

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

他の端末がネットワーク経由で接続するサーバーは HTTPS の背後に置いて
ください（信頼された証明書を使うリバースプロキシ）。平文 HTTP では
セッショントークンがリクエストヘッダーで送られるため、HTTP は信頼できる
LAN か VPN に限ってください。

### デスクトップモード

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
**ページ内再生にはセキュアコンテキストが必要です。** `http://localhost:27402` または HTTPS 経由で fyom を開いてください。LAN の IP アドレス経由で HTTP によりアクセスすると、ブラウザで WebCodecs が無効になります（すべてのデコーダーが存在しないと報告されます）。localhost/HTTPS、外部プレーヤーを使うデスクトップアプリ、または「ストリーム URL をコピー」を利用してください。

### 動作の確認

```bash
# Run Go + frontend tests
task test

# Run frontend unit tests
cd frontend && bunx vitest run

# Smoke test (production bundle)
task test:smoke
```

---
## ダウンロード

GitHub のタグ付きリリースには、次のプラットフォーム向けのデスクトップバイナリが含まれます。

| プラットフォーム | アセット |
|---|---|
| Linux amd64 / arm64 | `fyom-server-VERSION-linux-ARCH.tar.gz`（サーバー）· `fyom-desktop-VERSION-linux-ARCH.tar.gz` と `fyom-desktop-VERSION-linux-ARCH.deb`（デスクトップ） |
| macOS arm64 / Intel (x64) | `fyom-server-VERSION-macos-ARCH.zip`（サーバー単体のバイナリ）· `fyom-desktop-VERSION-macos-ARCH.zip` / `.dmg`（`fyom.app` バンドル） |
| Windows x64 | `fyom-server-VERSION-windows-x64.zip`（`fyom.exe`）· `fyom-desktop-VERSION-windows-x64.zip`（`fyom-desktop.exe`） |

サーバーとデスクトップは別々のパッケージです。必要なものだけをダウンロードしてください。サーバーパッケージの `fyom` バイナリはデフォルトで serve モードになり、デスクトップパッケージの `fyom-desktop` バイナリはデフォルトでデスクトップウィンドウを開きます（macOS：`fyom.app` 内）。Linux のデスクトップパッケージは、`fyom-desktop` を起動するデスクトップエントリもインストールします。macOS のバンドルは**未署名**です。初回起動時に Gatekeeper が警告します（右クリックで「開く」により回避できます）。Windows の SmartScreen の警告も同様に想定される動作です。

### モバイル

タグ付きリリースには、同じ Go アプリからビルドしたモバイルパッケージが
含まれます（`v26.12.20-alpha-12` で最初に公開）：

| プラットフォーム | アセット |
|---|---|
| Android スマートフォン（arm64-v8a） | `fyom-android-VERSION-arm64-v8a.apk` |
| Android エミュレーター（x86_64） | `fyom-android-VERSION-x86_64.apk` |
| Google Play | `fyom-android-VERSION.aab`（両 ABI を収録し、Play が端末ごとに配信） |
| iOS arm64 | `fyom-ios-VERSION.ipa` |

スマートフォン幅のウィンドウでは、同じ UI がコンパクトなレイアウトに
切り替わります：戻るボタン付きの上部バー、下部のホーム/ライブラリ/
プロフィール/管理タブ、ボトムシートの再生設定。プレーヤーはタッチ
ジェスチャーに対応し、左右スワイプでシーク、左半分の上下スワイプで
明るさ、右半分で音量を変え、長押しで倍速再生します。全画面では
システムバーを隠して横向きに固定し、映像を切り欠きの下まで広げ、
コントロールは安全領域に収めます。タップでコントロールを表示し、
素早く 2 回タップすると再生/一時停止、次のエピソードも全画面のまま
始まり、戻る操作はまず全画面を終了します。

モバイルアプリは LAN クライアントです：複数の fyom サーバーを保存し、
サーバーごとのセッションで接続します。ライブラリは端末ではなく
サーバー側で作成・スキャンします（[docs/mobile-client.md](docs/mobile-client.md)
を参照）。「外部プレイヤーで再生」はサーバーのマシン上でプログラムを
起動するため、サーバーはローカルからのリクエストにのみ応答します。
スマートフォンでは代わりに、プレイヤーの設定シート（およびフォール
バック画面）の **再生 URL をコピー** と **他のアプリで開く** で
端末上のアプリに URL を渡します。

Android 8.0（API 26）と iOS 17.0 を対象とし、セッショントークンは OS の
資格情報ストア（Android Keystore、iOS Keychain）に保存します。平文 HTTP
は信頼できる LAN 向けです。HTTPS では公開証明書なら追加設定は不要で、
自己署名証明書はサーバーごとの**自己署名証明書を許可**が必要です。

Android APK はデバッグキーで署名され、iOS パッケージは未署名です。サイドロードとテスト用であり、ストアへのアップロードには使えません。スマートフォンには `arm64-v8a` APK をインストールしてください（ユニバーサル版の約半分のサイズ）。`x86_64` APK はエミュレーター用です。ローカルでは `task mobile:android`（Android SDK/NDK、JDK 17、jq が必要）、または `task mobile:android:arm64` / `task mobile:android:x86_64` で単一 ABI をビルドできます。`task mobile:ios` には macOS と Xcode が必要です。いずれも固定バージョンの libmpv ランタイムを同梱します。

### Docker

マルチアーキテクチャのサーバーイメージ（linux/amd64 + linux/arm64）：

```bash
docker run -d --name fyom -p 27402:27402 -v fyom-data:/app/data ghcr.io/fyom-org/fyom:TAG
```

データは `/app/data` ボリュームに永続化されます（SQLite は `/app/data/fyom.db`）。`http://localhost:27402/` を開き、最初のアカウントを管理者として登録してください。リリースタグには、アーキテクチャごとのイメージの tarball（`fyom-TAG-linux-ARCH.tar.gz`）も添付されます。[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) のセクション 10 を参照してください。

### Nix

インストールせずに fyom を実行できます：

```bash
nix run github:fyom-org/fyom
```

<http://localhost:27402/> にアクセスし、最初のアカウントを登録してください（自動的に管理者になります）。バイナリのディレクトリが書き込み不可の場合（例：Nix ストア）、データはデフォルトでカレントディレクトリの `./fyom.db` に置かれます。`FYOM_DATABASE_DB_PATH`（または他の `FYOM_*` 変数）を設定して移動できます。

### NixOS flake

`flake.nix` の `inputs` に以下を追加します：

```nix
# flake.nix
inputs = {
  fyom = {
    url = "github:fyom-org/fyom";
    inputs.nixpkgs.follows = "nixpkgs";
  };
};
```

次に、`nixosSystem` のモジュールでこのモジュールをインポートします：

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

設定を記述した `fyom.nix` を作成します：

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

システムを再ビルドします：

```bash
sudo nixos-rebuild switch --flake .#your-host
```

<http://localhost:27402/> にアクセスし、最初のアカウントを登録してください。

---

## 設定

> 正となる構造体の定義は `internal/config/config.go`（サーバー）と
> `internal/desktop/config.go`（デスクトップ）です。優先順位については
> [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) §9 を参照してください
> （デフォルト < ファイル < 環境変数 < フラグ）。

### サーバー [fyom.yaml](configs/fyom.yaml)

リポジトリにコミットされている唯一の設定ファイルです。存在する場合、
`configs/fyom.yaml`（見つからなければ `./fyom.yaml`）から読み込まれます。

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

ライブラリとストレージプロバイダーは YAML では宣言**しません**。
これらは管理 UI/API（`/api/v1/admin/libraries`、
`/api/v1/admin/providers`）を介して DB で管理されます。

優先順位：デフォルト < 設定ファイル < `FYOM_*` 環境変数
（例：`FYOM_SERVER_PORT`、`FYOM_AUTH_JWT_SECRET`、
`FYOM_DATABASE_DB_PATH`、`FYOM_AUTH_PRESIGN_EXPIRY_HOURS`、
`FYOM_LOG_LEVEL`。`FYOM_DB_PATH` は DB パスの
エイリアスです）< CLI フラグ（`--db-path`、`--log-level`、
`--log-format`）。JWT シークレットが設定されていない場合、fyom は初回起動時に
ランダムなシークレットを生成して DB に永続化します。本番環境では
`FYOM_AUTH_JWT_SECRET` を明示的に設定してください（変更すると
既存のセッションが無効になります）。詳しくは
[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) §9 を参照してください。

### デスクトップ `fyom-desktop.json`（ユーザーごと。このリポジトリには含まれません）

デスクトッププレーヤーの設定はプラットフォームのユーザー設定ディレクトリに
置かれ（`configs/` ではありません）、`fyom.yaml` とは別です。必要に応じてファイルを
手動で作成してください。ファイルがなければデフォルト値が使用されます。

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

環境変数による上書き（ファイルの内容に適用されます。空の値は
無視されます）：

- `FYOM_EXTERNAL_PLAYER` —— `player.command` を上書き
- `FYOM_EXTERNAL_PLAYER_ARGS` —— カンマ区切りの `player.args`
- `FYOM_ALLOWED_ROOTS` —— `player.allowedRoots`（OS のパスリスト区切り文字を使用）

[docs/desktop-config.md](docs/desktop-config.md) を参照してください。

---

## API 契約

すべてのエンドポイントは `/api/v1/` 配下にあります（加えて、プレフィックスなしの
`/healthz`、`/readyz`、`/version` の診断エンドポイントがあります）。保護されたルートには
JWT ベアラートークンが必要で、リクエストごとに DB に照会して再確認されます。
以下のプリサインドメディアルートは、代わりに有効な署名付き URL を必要とします。
ルートの登録は `internal/server/server.go` が正であり、
完全な契約（認証、管理、システム）は [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) §6 に
記載されています。要点は次のとおりです：

| メソッド | パス | 説明 |
|---|---|---|
| `POST` | `/auth/register` / `/auth/login` | 登録 / アクセストークンを返す |
| `GET` | `/auth/me` | 現在のユーザー情報 |
| `PUT` | `/auth/me/password` / `/auth/me/preferences` | パスワード変更 / ロケールの設定 |
| `GET` | `/system/status` | システムステータス（`supported_locales` を含む） |
| `GET` | `/libraries` | アクセス可能なライブラリ |
| `GET` | `/library` | メディアの一覧（ページング、フィルタリング可） |
| `GET` | `/library/continue` / `/library/by-status` | 続きを見る / ユーザーステータス別 |
| `GET` | `/library/:id` | 単一項目の詳細 |
| `GET` | `/library/:id/episodes` | シリーズのエピソード一覧 |
| `GET` | `/library/jobs/:id` | インポートジョブの状態 |
| `POST` | `/library/import` | NFO インポートを開始（管理者のみ） |
| `GET`/`PUT` | `/media/:id/progress` | 視聴進捗（`{position,duration,finished}` または `{played:true}`） |
| `GET`/`PUT` | `/media/:id/status` | ユーザーステータス（watching/want_to_watch/watched/dropped/none） |
| `GET` | `/media/:id/stream` | プリサインドストリーム（Range 対応。JWT ではなく署名付き URL） |
| `GET` | `/media/external-players` | 検出された外部プレーヤー（デスクトップランタイムのみ、かつホスト上の呼び出し元のみ。それ以外は 404） |
| `POST` | `/media/:id/external-play` | 保存済みの位置から外部プレーヤーを起動（デスクトップランタイムかつローカルの呼び出し元のみ） |
| `GET` | `/media/:id/poster` · `/backdrop` · `/logo` · `/actor-thumb` | ポスター / 背景画像 / ロゴ / 俳優サムネイル（署名付き URL） |
| `GET` | `/admin/*` | 統計、メディア、設定、ライブラリ、権限、プロバイダー（管理者のみ） |
| `GET` | `/health` · `/version`（`/healthz`、`/readyz` も可） | ヘルスチェック / ビルド情報 |

---

## プロジェクト構成

```
fyom/
├── cmd/fyom/              # Main entry point (--mode serve|desktop|repair)
├── configs/               # fyom.yaml only (desktop fyom-desktop.json is per-user, not committed)
├── build/                 # App icon source asset
├── packaging/           # Linux .desktop entry, macOS Info.plist, zip helper
├── docker/              # Multi-arch server image (Dockerfile + entrypoint)
├── docs/                # アーキテクチャ、ロードマップ、変更履歴、翻訳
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

## 設計上の境界

### fyom が行うこと：
- 事前に整理されたメディアライブラリのインポート（ディレクトリを指定すると、fyom が NFO/XML のサイドカーファイルを読み込みます）
- それらのサイドカーファイルのメタデータを使ってメディア項目をカタログ化
- ソースから直接ストリーミングするためのプリサインド URL の提供（ローカルディスク、S3、CDN）
- 閲覧、管理、再生のための洗練された Vue 3 Web UI の提供
- ネイティブ UI（デフォルト）または WebView シェル内の同じ Vue UI を備えた MyGo デスクトップアプリの提供と、外部プレーヤーへの委譲
- ユーザー管理（JWT 認証、RBAC、ライブラリ単位のアクセス制御）

### fyom が行わないこと（少なくとも現時点では）：
- リアルタイムトランスコード（サーバー上の FFmpeg なし）
- メタデータのスクレイプ / エージェント参照（TMDB/TVDB API の呼び出しなし）
- メディアファイルのプロービング（ffprobe なし）
- ライブ TV / DVR
- プラグインシステム
- メディアファイルや NFO サイドカーの変更 —— それらは読み取り専用の入力です（現時点では）。管理者によるメタデータの編集は fyom のカタログ DB のみを変更するものであり、再インポート時に上書きされます

---

## コントリビュート

コントリビューションを歓迎します。特に以下の分野です：

- バグレポートやエッジケース、誤った動作（特に NFO の解析）
- 追加ロケールの翻訳（JSON ファイルを追加して文書化するだけ）
- プロバイダーの実装（SMB、Webdav など、より多くのプロバイダーを検討中）
- UI/UX の磨き上げ（モバイル対応、空の状態、エラー処理）
- バックエンドの信頼性（境界ケースを扱う際の堅牢性と回復力）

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

## ライセンス

fyom は [GPL-3.0-only](LICENSE) ライセンスの下でライセンスされています。

---

## 謝辞

- [Jellyfin](https://github.com/jellyfin/jellyfin)
- [Kyoo](https://github.com/zoriya/Kyoo)
- [Kodi](https://github.com/xbmc/xbmc)
- [mpv](https://github.com/mpv-player/mpv)
- [tinyMediaManager](https://www.tinymediamanager.org)
