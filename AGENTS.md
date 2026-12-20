# AGENTS.md

This file provides guidance to coding agents when working with code in this repository.

## ドキュメント分割

このファイルには常時必要な情報のみを置く。詳細は以下に分割されている:

| 内容 | 場所 | ロードのされ方 |
|---|---|---|
| フロントエンド規約（ページ構成・API ラッパー層・イベントバス・ダイアログ・トースト・i18n・テーマ・CSS） | `_cmd/brender/frontend/AGENTS.md` | frontend 配下のファイルを扱うときに参照 |
| レンダリングパイプライン詳細（キュー実行・リカバリ・ProcessingWriter・進捗・ETA・サムネイル生成・CLI 表示） | `_docs/skills/brender-render-pipeline/SKILL.md`（Skill `brender-render-pipeline`） | 該当作業時に参照 |
| 権限・アクセス制御（ロール体系・ctx ユーザ・ブラウザから呼ばれるサービスの守り・フロント制御） | `_docs/skills/brender-access-control/SKILL.md`（Skill `brender-access-control`） | 該当作業時に参照 |
| サーバモード（起動フロー・Wails の Transport・HTTP ルーティング・メソッド追加手順・認証/セッション・SSE・考慮事項チェックリスト） | `_docs/skills/brender-server-mode/SKILL.md`（Skill `brender-server-mode`） | 該当作業時に参照 |
| コード管理 `code/`（フォーマット・解像度プリセット、新カテゴリ追加手順） | `_docs/skills/brender-codes/SKILL.md`（Skill `brender-codes`） | 該当作業時に参照 |

Skill の正本は `_docs/skills/<名前>/SKILL.md`（git 管理。エージェントに依存しない参考資料としても読める）。`.claude/skills/` は git 管理外で、使うスキルはそこに置いてある名前で決まる。セッション開始時にユーザー環境のフックが、`.claude/skills` にある名前だけをそのチェックアウトの `_docs/skills` の版で置き直す（`_docs/skills` にあっても `.claude/skills` に無いものは配らない）。Skill を更新するときは必ず `_docs/skills` 側を編集してコミットすること（`.claude/skills` のコピーを編集しても次のセッション開始で上書きされる）。

## Project Overview

**Brender** is a Blender rendering management system. It has two runtime modes that share a common library:

- **Desktop app** (`_cmd/brender/`) — Wails3 GUI application. Manages Blender installations, projects, workspaces, and rendering queues via a React (Vite) frontend calling Go service bindings.
- **CLI tool** (`_cmd/brender-tool/`) — Standalone command-line renderer. Accepts a `.blend` file and renders it with live progress display in the terminal.

Both modes share the root-module packages (`exec/`, `model/`, `api/`).

## Build & Run Commands

### Desktop app (Wails3)
```bash
cd _cmd/brender
wails3 dev                 # Development (hot reload)
wails3 build               # Production build
wails3 generate bindings   # Regenerate Go<->JS bindings after adding/changing services
bin/brender.exe --background  # ウィンドウを出さずに起動（サーバモードでブラウザから使う。もう一度起動するとウィンドウが出る）
```

版の表示は、ビルドのときに `_cmd/build.go ldflags` が埋め込む（`build/<OS>/Taskfile.yml` の `BUILD_INFO`。main.go の `displayVersion()`）。`wails3 dev` は「次の版+DEV」、`build.go install`（`wails3 build LOCAL=true`）は「次の版+Local」、リリース（素の `wails3 build`・CI）は `version` のまま。次の版は `v`+`version` のタグがあれば patch +1、無ければ `version` のまま（minor を上げてまだ出していないときに +1 しない）。印のあるビルド（`VersionInfo.label` が空でない）だけ、タイトルバーに版を出す。コミットはログにだけ出す。`isDev`（`-tags production` の有無）は DevTools・ログの出し方にだけ使う。

#### 版上げ・インストール・配布物（`_cmd/build.go`）

版上げ・ビルド情報の反映・インストール・配布物づくりは `_cmd/build.go` 1 本でやる（wails3 スキルの標準）。wails3・npm・git はここから呼ぶ。リポジトリルートで動かす。

```bash
go run ./_cmd/build.go version                 # 今の版（-next で次の版、-all でタグの有無と versionup で上がる先）
go run ./_cmd/build.go versionup               # 版を上げ、ビルド情報を反映してコミット（v+今の版のタグがあれば patch +1）
go run ./_cmd/build.go versionup minor         # minor を上げる（major・X.Y.Z も書ける。patch は引数なしと同じ）
go run ./_cmd/build.go sync                    # 版を上げずにビルド情報を反映（コミットしない）
go run ./_cmd/build.go check                   # ビルド情報が version にそろっているか（CI がタグの前に使う）
go run ./_cmd/build.go install                 # ビルド → 起動中の brender・brender-tool を止める → コピー
go run ./_cmd/build.go install -dest D:/tmp/a  # コピー先をその場で変える
go run ./_cmd/build.go dist                    # 配布物の zip を dist/ に作る（CI の release.yml が呼ぶ）
go run ./_cmd/build.go audit                   # npm audit fix をして package.json・lock だけをコミット（-check は見るだけ）
```

- **版の正**は `_cmd/brender/version`。`versionup`・`sync` が `build/config.yml`・`frontend/package.json`・`package-lock.json`（版の 2 か所だけ）に写し、`wails3 update build-assets` で各 OS のファイル（info.json・Info.plist など）を作り直す。build-assets がビルド情報でないファイル（`build/Taskfile.yml` など）を書き換えたら元に戻す
- `versionup` は GitHub のタグを取ってから版を決め、ビルド情報のファイルだけをコミットする。ビルド情報のファイルに記録していない変更があれば止まる。**タグは打たない**（CI が打つ）
- 版を上げるのはリリースを決める人だけでよい。版を上げない PR はマージしても何も起きない
- `install` は `wails3 build LOCAL=true` → brender-tool の `go build`（`CGO_ENABLED=0`・`-X main.version=`）→ 起動中のものを止める → `bin/*` をコピー。版は上げない
- `dist` は brender（macOS は universal の .app）と brender-tool を作り、`dist/brender-<版>_<OS>_<ARCH>.zip` にする。CI と手元で同じ手順
- `package-lock.json` は `wails3 build`（中の npm install）が書き換えることがある。`versionup`・`audit` は lock に記録していない変更があると止まるので、意図した変更ならコミット、ビルドで書き換わっただけなら `git checkout -- <パス>` で戻す。依存の脆弱性の修正は `audit` でやる（そのコミットだけに lock の変更が入る）
- 個人の値は Git 管理外の `_cmd/local.env` に書く（`DEPLOY_DEST=D:/Program Files/brender`。アプリごとなら `DEPLOY_DEST_BRENDER=`）。worktree ではメインのチェックアウトのものを読む
- アプリ・追加の exe・CI がタグを打つかは、`build.go` の先頭の表（★）で決める

#### リリース（`.github/workflows/release.yml`）

`main` への PR をマージすると release.yml が動く。

- 版が上がっている（`v`+版のタグがまだ無い）→ `build.go check` でビルド情報を確かめてから、そのタグを打つ。PR に `release` のラベルが無ければタグだけ
- `release` のラベルがある → 続けて `build.go dist` で配布物を作り、リリースの下書きを作る
- 版が上がっていない → 何もしない。`release` のラベルがあるのに版が上がっていないときはエラーにする
- 打ってあるタグをあとからリリースするときは、Actions の画面で Release を選び、タグを指定して動かす（workflow_dispatch）
- タグもリリースも `GITHUB_TOKEN` で作る（同じワークフローの中でビルドまで動かすので PAT は要らない）

The DB is stored at `~/.brender/brender.db` (SQLite, created automatically on first run). パスは `~/.brender/brender.ini` の `db_path` で上書き可（[起動設定ファイル](#起動設定ファイル-config-brenderini) 参照）。`model.Init` は DSN に `_pragma=journal_mode(WAL)` / `synchronous(NORMAL)` を付与し、サーバモードの同時アクセス時の `database is locked` を避ける（glebarez ドライバは接続ごとに `busy_timeout=5000ms` を既定で適用）。WAL 有効時は `brender.db-wal` / `-shm` が併設される。

### CLI tool
リリースの zip（release.yml）にはデスクトップアプリと一緒に入る（`CGO_ENABLED=0` でビルド。macOS は arm64+amd64 を `lipo` で universal にしてアドホック署名）。

```bash
go build -o brender-tool ./_cmd/brender-tool/

brender-tool [-b <blender>] [-S <scene>] [-E <engine>] [-s <start>] [-e <end>] [-o <outdir>] [-v] [-a] <file.blend>
#   -b   Blender executable path (default: $BRENDER_BLENDER, then "blender")
#   -S   Scene name / -E   Render engine (e.g. CYCLES, BLENDER_EEVEE)
#   -s/-e  Start/end frame (default: read from .blend via --tool)
#   -o   Output directory
#   -v   Verbose: pipe all Blender stdout directly to terminal
#   -a   Analysis mode: render a 3-frame sample to estimate time
#   --engines / --scenes  List engines / scenes and exit
#   -version  Print version and exit（リリースは -ldflags "-X main.version=X.Y.Z" で入る。無ければ dev (コミット)）
```

### Tests
```bash
go test ./...
go test ./exec/...
```
`exec/` の `TestVersion`/`TestEngines` はローカルにハードコードされた Blender インストールパスに依存するため、実機に該当バージョンが無い環境では失敗する（既知の環境依存、CI 想定外）。

フロントエンド（Vitest + Testing Library、`_cmd/brender/frontend/src/test/setup.js` で jsdom セットアップ）:
```bash
cd _cmd/brender/frontend
npm test          # vitest run（CI 向け一括実行）
npm run test:watch  # vitest（watch モード）
```

## Architecture

```
_cmd/brender/  (Wails3 desktop app)
    frontend/  (React + Vite)
        src/lib/api/       ← API ラッパー層（ウィンドウ・ブラウザとも同じバインディングを呼ぶ）
        src/lib/appEvents.js ← イベントバス（Wails Events/SSE 切り替え）
        ↕ Wails3 JS bindings (frontend/bindings/)
    services/  (Wails サービス層 — thin wrappers registered in main.go。メソッドは第1引数 ctx を api 層へ渡す。wails3依存はこのモジュール内に閉じる)
    transport.go (サーバモード用の自作 Transport — ブラウザからのバインディング呼び出しを api/rest のサーバへつなぐ)
    main.go
        ↓
api/rest/      (サーバモードの HTTP サーバ — 認証・SSE・アップロード・/wails/runtime の守り。サービスのディスパッチは持たない)
        ↓
api/           (business logic, framework-agnostic。権限判定は context.Context 経由のユーザで行う。wails3非依存)
        ↓
model/         (GORM models + CRUD, SQLite via glebarez/sqlite)
exec/          (Blender subprocess management + output parsing)

_cmd/brender-tool/  (CLI, uses exec/ + api/ directly)
```

**ウィンドウなしで動かせる（`--background`）が、純ヘッドレスではない**: サーバモードの HTTP サーバは Wails アプリのプロセス内（`app.Run()` が前提）で動く。`brender --background` で起動するとメインのウィンドウを作らずに動き、ブラウザから使う（同じ exe。サーバモードでないときは引数を無視してウィンドウを出す）。トレイは置かない。
- **二重起動はしない**: 同じ DB を使うアプリは1つ（Wails の `SingleInstance`。ID は DB のパスから作る `services.InstanceID`）。2つ目が同じ DB で起動したら、何も読まずに終わり、動いている方にメインのウィンドウを出させる（`--background` 付きの2つ目は何もしない）。ウィンドウなしで動いているアプリを画面から操作・終了する入口はこれ。DB が違えば並べて動かせる
- そのため `application.New` を DB を開く・リカバリするより前に呼ぶ（2つ目が起動時のリカバリで1つ目のレンダリングを止めないように）。Transport はサーバモードか分かる前に作り、サーバは DB を読んでから `attach` でつなぐ（`transport.go`）
- **メインのウィンドウを閉じればアプリは終わる**（サーバモードでも。ブラウザから使っている人のレンダリングも止まる）。閉じる前に、キューが動いている・サーバモードなら画面が確かめる（`TitleBar.jsx`）

### Module layout
- Root モジュール `github.com/secondarykey/brender`（プロジェクトルートの `go.mod`）が正。`exec/`・`model/`・`api/`（`api/rest/` 含む）はwails3に依存しない。
- `_cmd/brender/` は独自の `go.mod`（`module main`）を持ち、root モジュールへの `replace` ディレクティブでローカル参照する。**wails3への依存はこのモジュール内（`_cmd/brender/services/` 等）にのみ許可する** — rootパッケージにwails3 importを持ち込まない。

### Wails3 services (`_cmd/brender/services/`)
| File | Type | Wraps |
|---|---|---|
| `services/blender.go` | `Blender` | `api/blender.go` |
| `services/environment.go` | `Environment` | `api/environment.go` |
| `services/project.go` | `Project` | `api/project.go` + `api/thumbnail.go` |
| `services/workspace.go` | `Workspace` | `api/workspace.go` |
| `services/queue.go` | `Queue` | `api/queue*.go` + `api/schedule.go` + `api/job*.go` |
| `services/work_dir.go` | `WorkDir` | `api/work_dir.go` |
| `services/codes.go` | `Codes` | `code/`（Skill `brender-codes` 参照） |

Services are registered in `_cmd/brender/main.go`（`main/services` としてimport）。After adding or changing a service, run `wails3 generate bindings` to update the frontend JS bindings.

`services.Blender.OpenFile(installID, filePath)` — Blender を GUI モードで起動（`-b` なし、`cmd.Start()` で非同期）。

### Go・Wails・Node のバージョンのピン留め (`.github/variables`)
CI が使う Go・wails3 CLI・Node のバージョンは `.github/variables` の `GO_VERSION`・`WAILS_VERSION`・`NODE_VERSION` で固定する（ワークフローに版を直書きしない）。`.github/workflows/release.yml` の各ジョブが Setup Go より前に `cat .github/variables >> "$GITHUB_ENV"` で読み込む。`GO_VERSION` は手元の `go version` にパッチまで合わせる（`go-version-file: go.mod` は使わない。`go` 行は最低限要る版で、CI の版とは役目が違う）。`NODE_VERSION` は理由が無ければ最新の LTS のメジャーだけを書く。ファイルには `KEY=VALUE` 以外の行（`#` コメント）を書かない（`$GITHUB_ENV` が読めずに落ちる）。バージョン整合性チェックはリポジトリ固有のツールを持たず、Skill `wails3`（`references/advanced.md`）の一般化された手順を使う。

## Data Model

### Hierarchy
`BlenderInstall` + `WorkDir` → `Project` + `ProjectFile` (`.blend` files) → `Workspace` (render settings) → `Job` (history) / `Queue` (active execution)

`Environment` はシステム全体の設定（`ProjectRoot` はデフォルト参照用のみ）。出力先は `Project.WorkDirID` → `WorkDir.Path` で解決する。

### Key model notes
- `Environment`: `ProjectRoot string`, `Server bool`, `MaxConcurrentJobs int` (デフォルト 1). No `BlenderCmd`/`BlenderVersion`/`Hash` fields (removed).
- `WorkDir`: `ID uint`, `Path string`, `Priority int`, `Status string` (`active`/`inactive`/`lock`). `GetDefaultWorkDir()` は `active` かつ `Priority` 最小を返す。データの移動（プロジェクトを別の作業ディレクトリへ・作業ディレクトリのパス変更）は `api/work_dir_move.go`。全部コピーしてから DB を1つのトランザクションで切り替え、最後に旧パスを消す。移動中のプロジェクトへの投入・動画作成は断り、キューにジョブがあるプロジェクトは移動しない（決まりはファイルの頭のコメント）。
- `Project`: `ID string` (UUID v4), `Name`, `BlenderInstallID uint`, `Scene string`, `WorkDirID uint`. No `Archive` or `ThumbnailFrame` fields (removed).
- `ProjectFile`: `ID string` (UUID v4), `ProjectID`, `Path`, `Name`, `BlenderInstallID uint`, `Scene string`, `FileModifiedAt *time.Time`. `FileModifiedAt` is set from `os.Stat().ModTime()` on add.
- `Workspace`: `ID string` (UUID v4), `ProjectFileID string` (固定、Update では変更不可), `BlenderInstallID=0` means use project default。ファイル登録時に既定の設定のワークスペース「Default」が作られる（以前の隠しワークスペースの `IsSystem` は廃止。起動時の `migrateSystemWorkspaces` が列を消して既存分を一覧に出す）。
- `Job`: permanent history record. Shares UUID v7 with its `Queue` record. Has `ProjectFileID string` for direct file-based query.
  - `Status`: `completed` / `error` / `cancelled` / `interrupted`（システム中断）
  - `DiskSize int64`: 完了時に出力ディレクトリの容量を保存
  - `DataStatus int`: `0`=none / `1`=none+locked / `2`=available / `3`=available+locked / `4`=deleted / `5`=deleted+locked
  - `OutputDir string`: 出力先ディレクトリパス
  - `JobType`: `render` / `test` / `samples_comparison`
  - `Name`: 「ファイル名 ワークスペース名」+ 種別やフレーム範囲（`api.jobName`。ワークスペース名「Default」はどのファイルにもあるため、ファイル名で見分ける）
- `Queue`: ephemeral active-execution record. Deleted by `finishJob()` on completion/error/cancel.
  - `Status`: `waiting` / `recovering`（リカバリ再実行待ち） / `running`

### UUID 発行ルール
| エンティティ | 関数 | バージョン |
|---|---|---|
| ProjectID / ProjectFileID / WorkspaceID | `uuid.NewRandom()` | v4 |
| QueueID / JobID | `uuid.NewV7()` | v7（時刻順ソート可） |

### ディレクトリ構造
```
{workDir.Path}/
  {projectID}/
    {fileID}/
      thumbnail.jpg          ← サムネイル画像（640×360 JPEG）
      {workspaceID}/
        {jobID}/
          frame_####.png     ← レンダリング出力フレーム
          render.log         ← Blender 標準出力ログ
```

## Key Concepts（要約）

詳細（実行フロー・パース仕様・ETA 計算・進捗バー計算式・リカバリ手順）は Skill `brender-render-pipeline` を参照。

- **非同期レンダリング** (`api/queue*.go`・`api/schedule.go`。ファイルの分け方は Skill `brender-render-pipeline`): `Enqueue()` → `PreviewRender()` → `enqueuePreview()`（画面の確認からの `EnqueueWithPreview(preview)` は preview を信用せずサーバで解決し直して比べる）。Blender/シーン/エンジン/カメラのフォールバック解決は `resolveRenderBase()` に集約（優先順位を変える場合はここ一箇所を直す）。`MaxConcurrentJobs`（デフォルト 1）で同時実行制御。キューを起動する入口は `schedule()` だけ（投入・終了・キャンセル・上限の変更・lock の解除から呼ぶ。`scheduleMu` でレース防止）。同一ワークスペースの重複投入は禁止で、重複チェック〜`CreateQueue` は `enqueueMu` で直列化。
- **起動時キューリカバリ**: クラッシュ後に残った `running` Queue を `RecoverStaleQueues()` が検出。旧 Job を `interrupted` で閉じ、新 Job+Queue（`recovering`）を作成して `StartRecoveredQueues()` で再実行する。孤立プロセスの kill は `killQueueProcess()` が実行ファイルを検証してから行う（PID 再利用による誤殺防止）。
- **イベント配信フック**: `api` 層は `var XxxHook func(...)` の関数変数でイベントを公開（`QueueChangedHook` / `BlenderWarningHook` / `MigrationHook` / `MovieCreatedHook` / `WorkDirChangeDirHook` / `SystemStatsHook`）。`main.go` は単一の `emit(name, data)` クロージャにまとめて Wails Event と SSE broker の両方へ配る。**新しいイベントも必ず `emit` を経由させる**（フックごとに SSE ラップを書くと漏れる）。
- **Job deletion**: `DeleteJob(id)` は `OutputDir` を `os.RemoveAll` してから DB レコードを削除する。
- **ProcessingWriter** (`exec/writer.go`): Blender stdout/stderr をリアルタイムパース。Blender 4.x/5.x 両対応、Cycles/EEVEE/Workbench のエンジン別検出、スレッドセーフ（`Result()` でスナップショット取得）。
- **進捗トラッキング** (`exec/progress.go`): Queue ID キーの in-memory map。`ListQueueItems()` が進捗フィールドを `QueueItem` に付与してフロントエンドへ渡す。
- **サムネイル自動生成** (`api/thumbnail.go`): `AddProjectFile` 時に非同期でワークスペース「Default」（既定の設定）を作成し、そこで Test 出力（中間フレーム 1 枚・サンプル 8）を投入。ファイルのサムネイルは、そのファイルの最新の完了した Test ジョブの出力を 640×360 JPEG にして `thumbnail.jpg` に保存する。取得・設定の戻り値はウィンドウ=base64 データURI / ブラウザ=URL 配信（`GET /thumbnail`）の 2 形態で、どちらにするかは `thumbnailRef` だけが決める。
- **システムモニタ** (`sysmon/`, `api/sysmon.go`): CPU・メモリ・GPU の使用率を `system:stats` イベントで配る。GPU は `nvidia-smi` で取る（NVIDIA のみ。見つからなければ GPU の行は出さず、起動もしない）。**キューページの `SystemStats` が表示しているあいだだけ動く**: 画面が 10 秒ごとに `SysMon.Keep` を呼び（隠れているあいだは呼ばない）、`sysmon.Keep` が 5 秒ごとに収集、15 秒 Keep が来なければ自分で止まる。期限で止まるので、サーバモードで複数のブラウザが見ていても数を数えずに済む。
- **子プロセスはコンソールを隠す（Windows）**: 配る exe は `-H windowsgui` でコンソールを持たないので、コンソールアプリを素の `exec.Command` で起動すると、そのたびに窓が一瞬開く。`exec/` の `runCommand` を使うか `exec.HideConsole(cmd)` を通す（`sysmon/` は model に依存させないよう、同じ設定の `hideConsole` を自分で持つ）。`wails3 dev` は親のコンソールを共有するので窓が出ず、dev では気づけない。
- **権限・アクセス制御**: `Environment.Server=true` かつ `ServerAuth=true` のときのみ有効（無効時は全員フルアクセス）。api 層の関数は第1引数 `ctx` の操作ユーザ（`model.WithUser` / `currentUser(ctx)`）で判定し、**`api/access.go` の共通ヘルパー（`fullAccess` / `requireProjectRole` / `requireAdmin` 等）を使う — 自前で `if userID != owner {...}` を書かない**。**サービスのメソッドは全部ブラウザからも呼べる**ため、admin 操作は api の関数の中で `requireAdmin(ctx)` を通し、ウィンドウを開く操作は `api.FromBrowser(ctx)` で断る。ロール体系・守り・フロント制御の詳細は Skill `brender-access-control` を参照。
- **監査カラム（`CreatedBy` / `UpdatedBy`）は ctx のユーザで入る**: **書き込む model の関数は第1引数に `ctx` を取り、`db.WithContext(ctx)` を通す**（GORM のコールバックが `model.AuditUser(ctx)` で入れる。ctx を通さないと owner になる）。バックグラウンドへは呼び出しの ctx をそのまま渡さず（呼び出しが終わると取り消されることがある）、`backgroundContext(ctx)`・`jobContext(job)`（`api/access.go`）を渡す。詳細は Skill `brender-access-control` の「監査カラム」

### ログ (`log/`)

土台は `github.com/wenteasy/log`。作り方の決まりごとの正は wenteasy/log の README「使う側のやり方（自分の log パッケージを作る）」（ライブラリとしても使われる形）。

- **brender のコードは `brender/log` の関数でログを出す**（標準の `log`・`slog`・wenteasy/log を直接使わない）。`log.Info("msg", "key", v)` は slog と同じキーと値の形、printf は `log.Infof(...)`。混ぜない（`Info` に書式を渡すと整形されず `!BADKEY` になる）
- **wenteasy/log を import するのは `log/` の中だけ。** brender を使う人に見せるのは `slog.Level` と `*slog.Logger`（`log.SetLogger` / `log.Logger`）だけ
- **出口を組む（`log.Init` / `slog.SetDefault`）のは `_cmd/brender` と `_cmd/brender-tool` の main だけ。** `exec/`・`api/` などからは呼ばない。ログが書けなくてもアプリは止めない（`Init` は出せる出口で組み、理由を error で返す）
- ⚠️ `log/log.go` の `output` は公開関数から直接呼ぶ（間に関数を挟むと、記録される位置が全部 `log` パッケージになる）。歯止めは `log/log_test.go` の `TestCallerIsTheCaller`
- 出し先: デスクトップは `brender_<日付>.log`（`wails3 dev` は Info からでターミナルにも出す、配る exe は Notice から）、brender-tool は `brender-tool_<日付>.log`（ファイルだけ、`-v` で Debug）。dev かどうかは `-tags production` の有無（`_cmd/brender/devmode_*.go`）で見分ける。Wails 自身のログも `application.Options.Logger: log.Logger()` で同じ出口へ
- 設定画面のレベル変更は `log.SetLevel`（`Init` で組んだ出口にだけ効く。`SetLogger` で別の Logger を渡したときは効かない）。GORM のログは `log.NewDBLogger()` で `logger=db` の印付き

### 起動設定ファイル (`config/`, `~/.brender/brender.ini`)

DB（`Environment`）を読む**前**に確定したい設定の受け皿。`log.Init()` が `initDB()` より先に呼ばれるため、ログ出力先のような早期設定は DB に置けない。`config.Get()` がプロセス起動時に1回だけ `~/.brender/brender.ini` を読む（**変更は再起動で反映**）。デスクトップ・サーバ両モード共通。ファイルが無ければ各呼び出し側のデフォルトにフォールバックする。

形式は INI 風の最小仕様（フラットな `key = value`、`#`/`;` コメント、`[section]` 行は無視）:
```ini
log_dir = D:\brender\logs
db_path = D:\brender\brender.db
```

| キー | 反映先 | 未設定時のデフォルト |
|---|---|---|
| `log_dir` | `log.DefaultDir()`（`log.Init` に渡すログのフォルダ） | `{TempDir}/brender/logs` |
| `db_path` | `main.initDB()` の SQLite パス | `~/.brender/brender.db` |

新しいキーを足す場合: `config.Config` にフィールド追加 → `load()` の `switch` に case 追加 → 読みたい箇所で `config.Get().Xxx`。

### Temp ディレクトリ構成
```
{TempDir}/brender/
  logs/                  ← アプリログ（brender_YYYYMMDD.log / brender-tool_YYYYMMDD.log、日次・追記。2 日より古いものは .log.gz、100 日分を残す）。brender.ini の log_dir で変更可
  scripts/               ← Blender 用 Python 生成スクリプト
    tool_*.py            ← シーン/エンジン解析（getToolPythonFile でプロセス内1回キャッシュ）
    run_*.py             ← レンダリング実行（毎回生成）
    samples_*.py         ← サンプル比較（毎回生成）
```
スクリプトは生成のみで削除しない（クリーンアップ方針）。常駐するサーバモードでの無制限な蓄積を防ぐため、起動時に `api.ClearScripts()`（→ `exec.ClearScripts()`）が `scripts/` を一掃する。生成は `exec.createScript(tmplName, pattern, dto)` に集約。テンプレートに文字列を埋めるときは `{{ py .X }}`（Python の文字列リテラルにする。シーン名・カメラ名でコードを差し込まれないように）。

### Scene / engine discovery
- `BlenderApi.getScenes({ installID, fileID })` — runs `exec.RunTool()` (Python `--tool` script) on the `.blend` file to extract scene names.
- `BlenderApi.getEngines({ installID })` — runs `blender -E help -b` and parses the engine list.
- Both fall back to `model.FirstBlender()` when `installID == 0`.
- `RunTool()` の解析結果は `(cmd, filePath)` キー + ファイル更新時刻でインメモリキャッシュされる（`exec/toolcache.go`、詳細は Skill `brender-render-pipeline`）。
