# AGENTS.md

This file provides guidance to coding agents when working with code in this repository.

## ドキュメント分割

このファイルには、常時必要なことと、知らないと壊す決まりだけを置く。詳細は以下にあり、**該当する作業の前に読む**。詳細を足すときもこのファイルではなく分割先に書く。

| 内容 | 場所 |
|---|---|
| フロントエンド（共通の決まり。画面・共通の仕組み・見た目の詳細は、そこから Skill `brender-frontend-pages`・`brender-frontend-lib`・`brender-frontend-style` へ） | `_cmd/brender/frontend/AGENTS.md`（frontend 配下のファイルを扱うとき） |
| 版上げ・インストール・配布物・リリース（`_cmd/build.go`・release.yml・CI の版のピン留め） | Skill `brender-build-release` |
| データモデル（モデルごとの決まり・ステータスの値・UUID・出力のディレクトリ構造） | Skill `brender-data-model` |
| 実行環境（ログ・`brender.ini`・DB ファイル・Temp・システムモニタ・子プロセス） | Skill `brender-runtime` |
| レンダリング（キュー実行・リカバリ・イベント配信・ProcessingWriter・進捗・ETA・サムネイル生成・CLI） | Skill `brender-render-pipeline` |
| 権限・アクセス制御（ロール体系・ctx ユーザ・監査カラム・ブラウザから呼ばれるサービスの守り・フロント制御） | Skill `brender-access-control` |
| サーバモード（起動フロー・`--background`・二重起動・Transport・HTTP ルーティング・メソッド追加手順・認証・SSE・チェックリスト） | Skill `brender-server-mode` |
| コード管理 `code/`（フォーマット・解像度プリセット、新カテゴリ追加手順） | Skill `brender-codes` |

Skill の正本は `_docs/skills/<名前>/SKILL.md`（git 管理。エージェントに依存しない参考資料としても読める）。`.claude/skills/` は git 管理外で、使うスキルはそこに置いてある名前で決まる。セッション開始時にユーザー環境のフックが、`.claude/skills` にある名前だけをそのチェックアウトの `_docs/skills` の版で置き直す（`_docs/skills` にあっても `.claude/skills` に無いものは配らない）。Skill を更新するときは必ず `_docs/skills` 側を編集してコミットすること（`.claude/skills` のコピーを編集しても次のセッション開始で上書きされる）。

## Project Overview

**Brender** is a Blender rendering management system. It has two runtime modes that share the root-module packages (`exec/`, `model/`, `api/`):

- **Desktop app** (`_cmd/brender/`) — Wails3 GUI application. Manages Blender installations, projects, workspaces, and rendering queues via a React (Vite) frontend calling Go service bindings. サーバモードではブラウザからも使える。
- **CLI tool** (`_cmd/brender-tool/`) — Standalone command-line renderer. Accepts a `.blend` file and renders it with live progress display in the terminal.

## Build & Run Commands

```bash
# Desktop app（_cmd/brender で）
wails3 dev                 # Development (hot reload)
wails3 build               # Production build
wails3 generate bindings   # Regenerate Go<->JS bindings after adding/changing services
bin/brender.exe --background  # ウィンドウを出さずに起動（サーバモードでブラウザから使う）

# CLI tool（リポジトリルートで。オプションは Skill brender-render-pipeline）
go build -o brender-tool ./_cmd/brender-tool/

# Tests
go test ./...              # リポジトリルートで
npm test                   # _cmd/brender/frontend で（vitest run。watch は npm run test:watch）
```

- `exec/` の `TestVersion`/`TestEngines` はローカルにハードコードされた Blender インストールパスに依存するため、実機に該当バージョンが無い環境では失敗する（既知の環境依存、CI 想定外）。
- フロントのテストは Vitest + Testing Library（`src/test/setup.js` で jsdom セットアップ）。
- 版上げ・手元へのインストール・配布物は `go run ./_cmd/build.go <version|versionup|install|dist|audit …>`。版の正は `_cmd/brender/version`。**版上げはリリースを決める人だけが行い、タグは手で打たない**（`main` へのマージで CI が打つ）。
- `package-lock.json` が `wails3 build` で書き換わっただけなら `git checkout -- <パス>` で戻す（コミットに混ぜない）。

## Architecture

```
_cmd/brender/  (Wails3 desktop app)
    frontend/  (React + Vite)
        src/lib/api/       ← API ラッパー層（ウィンドウ・ブラウザとも同じバインディングを呼ぶ）
        src/lib/appEvents.js ← イベントバス（Wails Events/SSE 切り替え）
        ↕ Wails3 JS bindings (frontend/bindings/)
    services/  (Wails サービス層 — api 層の薄いラッパー。main.go で登録)
    transport.go (サーバモード用の自作 Transport — ブラウザからのバインディング呼び出しを api/rest のサーバへつなぐ)
    main.go
        ↓
api/rest/      (サーバモードの HTTP サーバ — 認証・SSE・アップロード・/wails/runtime の守り。サービスのディスパッチは持たない)
        ↓
api/           (business logic, framework-agnostic。権限判定は context.Context 経由のユーザで行う)
        ↓
model/         (GORM models + CRUD, SQLite via glebarez/sqlite)
exec/          (Blender subprocess management + output parsing)

_cmd/brender-tool/  (CLI, uses exec/ + api/ directly)
```

ほかに `log/`（ログ）・`config/`（`brender.ini`）・`sysmon/`（CPU・GPU の使用率）・`code/`（選択肢の JSON）。

### Module layout
- Root モジュール `github.com/secondarykey/brender`（プロジェクトルートの `go.mod`）が正。
- `_cmd/brender/` は独自の `go.mod`（`module main`）を持ち、root モジュールへの `replace` ディレクティブでローカル参照する。**wails3への依存はこのモジュール内（`_cmd/brender/services/` 等）にのみ許可する** — rootパッケージ（`exec/`・`model/`・`api/`・`api/rest/` など）にwails3 importを持ち込まない。

### Wails3 services (`_cmd/brender/services/`)
| File | Type | Wraps |
|---|---|---|
| `blender.go` | `Blender` | `api/blender.go`（`OpenFile` は Blender を GUI モードで非同期に起動） |
| `environment.go` | `Environment` | `api/environment.go` |
| `project.go` | `Project` | `api/project.go` + `api/thumbnail.go` |
| `workspace.go` | `Workspace` | `api/workspace.go` |
| `queue.go` | `Queue` | `api/queue*.go` + `api/schedule.go` + `api/job*.go` |
| `work_dir.go` | `WorkDir` | `api/work_dir.go` |
| `codes.go` | `Codes` | `code/` |

## Data Model

`BlenderInstall` + `WorkDir` → `Project` + `ProjectFile` (`.blend` files) → `Workspace` (render settings) → `Job` (history) / `Queue` (active execution)

- `Job` は残る履歴、`Queue` は実行中だけのレコード（終わると `finishJob()` が消す）。両者は同じ UUID v7 を使う。
- 出力先は `Project.WorkDirID` → `WorkDir.Path` で解決し、`{workDir.Path}/{projectID}/{fileID}/{workspaceID}/{jobID}/` に置く。`Environment.ProjectRoot` はデフォルト参照用のみ。
- DB は `~/.brender/brender.db`（SQLite・WAL）。

## 守る決まり

変えるときに踏みやすいもの。理由と詳細は括弧の Skill。

**サービス・権限**（`brender-access-control`・`brender-server-mode`）
- サービスを足す・変えたら `wails3 generate bindings`。メソッドは第1引数 `ctx` を受け、そのまま api 層へ渡す。
- **サービスのメソッドは全部ブラウザからも呼べる。** admin 操作は api の関数の中で `requireAdmin(ctx)` を通し、ウィンドウを開く操作は `api.FromBrowser(ctx)` で断る。
- 権限判定は `api/access.go` の共通ヘルパー（`fullAccess` / `requireProjectRole` / `requireAdmin` 等）を使う。自前で `if userID != owner {...}` を書かない。
- **書き込む model の関数は第1引数に `ctx` を取り、`db.WithContext(ctx)` を通す**（通さないと監査カラムが owner になる）。
- goroutine へ呼び出しの ctx をそのまま渡さず、`backgroundContext(ctx)`・`jobContext(job)` を渡す。

**キュー・イベント**（`brender-render-pipeline`）
- キューを起動する入口は `schedule()` だけ。Blender/シーン/エンジン/カメラの優先順位は `resolveRenderBase()` だけで決める。
- 新しいイベントは必ず `main.go` の `emit(name, data)` を経由させる（Wails Event と SSE の両方へ届く）。`api` 層は `var XxxHook func(...)` で公開する。
- サムネイルを base64 で返すか URL で返すかは `thumbnailRef` だけが決める。
- Blender のプロセスを kill するときは `killQueueProcess()` を通す（PID の再利用による誤殺を防ぐ）。
- スクリプトのテンプレートに文字列を埋めるときは `{{ py .X }}`（コードを差し込まれないように）。

**起動・終了**（`brender-server-mode`）
- 同じ DB を使うアプリは1つ。`application.New` は DB を開く・リカバリするより前に呼ぶ（2つ目の起動が1つ目のレンダリングを止めないように）。
- HTTP サーバは Wails アプリのプロセス内で動く（純ヘッドレスではない）。メインのウィンドウを閉じればサーバモードでもアプリは終わる。

**ログ・子プロセス・設定**（`brender-runtime`）
- ログは `brender/log` の関数で出す（標準の `log`・`slog`・wenteasy/log を直接使わない）。`log.Info("msg", "key", v)` と `log.Infof(...)` を混ぜない。出口を組む（`log.Init`）のは `_cmd/` の main だけ。
- 子プロセスは `exec/` の `runCommand` を使うか `exec.HideConsole(cmd)` を通す（配る exe では窓が一瞬開く。`wails3 dev` では気づけない）。
- DB を読む前に要る設定は `~/.brender/brender.ini`（`config/`）に置く。ほかは DB の `Environment`。

**CI**（`brender-build-release`）
- Go・wails3・Node の版は `.github/variables` で固定する。ワークフローに直書きしない。このファイルに `KEY=VALUE` 以外の行（コメントも）を書かない。
