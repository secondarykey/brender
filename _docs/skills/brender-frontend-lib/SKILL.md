---
name: brender-frontend-lib
description: >
  Brender のフロントエンドの共通の仕組み。API ラッパー層（src/lib/api/・isWails・CodesApi）、
  イベントバス（appEvents.js の onAppEvent とイベント名・データの形）、OS のファイルダイアログ（dialogs.js）、
  共通ダイアログ（Dialog・ConfirmDialog の props）、メッセージ表示（toast.jsx の showToast・showError）、
  国際化（react-i18next・翻訳キーの構造・言語の足し方）を扱う。
  _cmd/brender/frontend/src/ の lib/・locale/・languages.jsx・Dialog.jsx・ConfirmDialog.jsx を変更するとき、
  API の呼び出し・イベントの受信・ダイアログ・エラー表示・翻訳キーを足すときは必ずこのSkillを参照すること。
---

# Brender フロントエンドの共通の仕組み

共通の決まりは `_cmd/brender/frontend/AGENTS.md`、画面の構成は Skill `brender-frontend-pages`、テーマと CSS は Skill `brender-frontend-style` を参照。パスは `_cmd/brender/frontend/` から。

## Frontend API Layer (`src/lib/api/`)

**重要**: フロントエンドから Wails Service を直接呼ばないこと。必ずこのラッパー経由で呼ぶ。

```
src/lib/api/
  _client.js      isWails() 判定 + ブラウザの呼び出し口（setTransport）+ serverCall()（認証の口だけ）
  blender.js      BlenderApi
  environment.js  EnvironmentApi
  project.js      ProjectApi  ← getFileThumbnail({ projectID, fileID }) を含む
  workspace.js    WorkspaceApi
  queue.js        QueueApi
  work_dir.js     WorkDirApi
  codes.js        CodesApi  ← コード管理（フォーマット・解像度プリセット）
  tag.js          TagApi
  favorite.js     FavoriteApi
  auth.js         AuthApi  ← ログイン前の認証の口（REST）
  sysmon.js       SysMonApi  ← keep(): 表示中のシステムモニタを動かし続ける（SystemStats が 10 秒ごとに呼ぶ）
  index.js        re-export
```

- **モード判定**: `isWails()` は `window._wails && !window.__brender_server_mode`。サーバモードでもバンドル内の `@wailsio/runtime` が `window._wails` をセットするため、サーバ側が index.html に注入する `__brender_server_mode` フラグで区別する
- **呼び出し**: ウィンドウでもブラウザでも、バインディング（`bindings/main/services/*`）を動的インポートして呼ぶ。`isWails()` で API を分けない
- **ブラウザ（サーバモード）**: `_client.js` が `@wailsio/runtime` の `setTransport()` で呼び出しを `POST /wails/runtime` へ送る。401 は `window.location.reload()` でログイン画面へ。詳細は Skill `brender-server-mode`
- **`isWails()` を使ってよいのは見た目の分かれ道だけ**: ウィンドウ操作（`Window`）・ダイアログ（`Dialogs`）・イベントの受け方（`appEvents.js`）・別ウィンドウを開くかタブで開くか（`QueueApi.openLogWindow` など）
- 引数は常にオブジェクト形式: `ProjectApi.get({ id })`, `QueueApi.cancel({ id })` など
- ログイン前に使う認証の口（`AuthApi.login` / `logout` / `me` / `isAuthEnabled`）とアップロード（`ProjectApi.uploadFile`）だけは REST（`/api/...`）のまま

### CodesApi（コード管理）
```js
import { CodesApi } from '../../lib/api'
CodesApi.getImageFormats()      // Promise<ImageFormat[]>
CodesApi.getVideoFormats()      // Promise<VideoFormat[]>
CodesApi.getResolutionPresets() // Promise<ResolutionPreset[]>
```
利用箇所: `BlenderSettings.jsx`（image_formats）、`workspace/useRenderOptions.js`（image_formats + resolution_presets）、`VideoSettings.jsx` / `job/RenderResultTab.jsx`（video_formats）。
`code/` の仕組み・新カテゴリ追加手順は Skill `brender-codes` を参照。

## Event Bus (`src/lib/appEvents.js`)

```js
import { onAppEvent } from '../lib/appEvents'
const off = onAppEvent('queue:changed', data => { ... })
return off  // useEffect cleanup
```

- **Wailsモード**: `@wailsio/runtime` の `Events.On` を動的インポートして使用
- **サーバモード**: `EventSource('/events')` のシングルトンを維持し SSE で受信
  - 複数コンポーネントが `onAppEvent` を呼んでも接続は 1 本のみ
- 現在使用しているイベント名:
  - `queue:changed` (data: number — アクティブキュー件数)
  - `workdir:migrate` (data: `{ project_id, status, pct, error }` — プロジェクトの作業ディレクトリの移動の進捗。status: `running`/`done`/`error`。`error` のとき `error` に失敗の理由。画面の文言は `lib/migrateError.js` の `migrateErrorMessage`)
  - `workdir:changedir` (data: `{ work_dir_id, status, pct, error }` — 作業ディレクトリのパス変更の進捗。中身は `workdir:migrate` と同じ)
  - `blender:warning` (data: string[] — 起動時の Blender の検証で出た警告。`MainLayout` がエラーのバーに出す)
  - `movie:created` (data: `{ job_id, path, error }` — 動画作成の完了。失敗なら `error` に理由)
  - `system:stats` (data: `sysmon.Stats` — CPU・メモリ・GPU の使用率。`SystemStats` が表示しているあいだだけ届く。Skill `brender-runtime`)

## ファイルダイアログ (`src/lib/dialogs.js`)

OS のファイル・フォルダ選択と保存先の選択は `openFile(options)` / `openDirectory(options)` / `saveFile(options)` を通す。**`@wailsio/runtime` の `Dialogs.OpenFile` / `SaveFile` をページから直接呼ばない。**

- 取り消しはどの OS でも `''` が返る。呼ぶ側は `if (!path) return` だけにし、`catch` に来るのは本当の失敗だけ（`showError` に出してよい）
- Windows だけ、Wails（v3.0.0）は取り消しを reject で返す（`cancelled by user`）。直接呼ぶと取り消しただけで画面にこの文言が出るので、ラッパで空文字に揃えている
- 開いている間の 2 回目の呼び出しは開かずに `''` を返す（ダイアログが出る前の連打で 2 つ開かないように）。親のウィンドウは自動で付くので、`Detached: true` を渡さない
- Wails を上げたら、Windows で一度ダイアログを取り消して文言が出ないか確かめる（文言が変わるとラッパが見分けられなくなる）

## 共通ダイアログ (`src/components/Dialog.jsx`, `ConfirmDialog.jsx`)

モーダルは共通コンポーネント経由で作る。`.dialog-overlay`+`.dialog` を各ページに直接書かない。

### `Dialog`
汎用ダイアログ。props:
- `open` — false なら非描画
- `title` / `children`（本文）/ `actions`（フッターに差し込むノード）
- `onClose` — 背景クリック・Esc キーで呼ぶ（`closeOnBackdrop` が true のときのみ）
- `closeOnBackdrop`（既定 true）— 処理実行中は false を渡し誤クローズを防ぐ
- `message` + `messageSeverity`（`error`/`success`/`info`）— ダイアログ上部のメッセージ領域（`.dialog-message`）
- `wide`（`.dialog-wide`）/ `className` / `bodyClassName`

### `ConfirmDialog`
`Dialog` を派生した確認ダイアログ。props: `open` / `title` / `onConfirm` / `onCancel` / `confirmLabel` / `cancelLabel`（既定 `common.cancel`）/ `confirmClassName`（既定 `btn btn-danger`）/ `busy`（処理中はボタン無効化＋背景クローズ無効）/ `message` / `children`。
**削除操作には必ず確認ダイアログを挟む**（`window.confirm` は使わない）。

## メッセージ表示 (`src/lib/toast.jsx`)

`ToastProvider` が `App.jsx` 全体をラップし、2系統のフィードバックを管理する。

- **成功・完了** → `useToast()` の `showToast(msg)`。画面下部トースト、2秒で自動消去。
- **エラー（API/通信/操作失敗）** → `useMessage()` の `showError(msg)`。`MainLayout` 上部の全幅バー（`.app-message-bar`）に表示し、クリアまたは次のエラーで置換されるまで残る。`clearError()` または × ボタンで消える。`useMessage()` は `{ showError, clearError, error }` を返す。
- **入力検証エラー**（特定フィールドに紐づくもの。「名前は必須」など）はグローバルバーに出さず、フィールド近くにインライン表示する。
- **ダイアログ内のエラー** はグローバルバーではなく `Dialog`/`ConfirmDialog` の `message` prop に渡し、ダイアログ上部に表示する。
- `LogViewerApp` / `MovieViewerApp` は `MainLayout` を持たない独立 Wails ウィンドウのため、グローバルバー対象外（ローカルにインライン表示）。

## Internationalization (`src/languages.jsx`, `src/locale/`)

フロントエンドは `react-i18next` で国際化されている。

### 対応言語
| コード | 表示名 | 言語ファイル |
|---|---|---|
| `ja` | 日本語 | `src/locale/languages/ja.json` |
| `en` | English | `src/locale/languages/en.json` |

### 言語の切り替えと永続化
- 設定画面の「環境」タブにセレクタを表示
- `i18n.changeLanguage(code)` を呼ぶと即座に全UIが切り替わる
- 選択言語は `localStorage`（キー: `brender-language`）に自動保存
- 起動時は localStorage の値を読み込む。未設定の場合デフォルトは `ja`

### 使い方（コンポーネント内）
```js
import { useTranslation } from 'react-i18next'

function MyComponent() {
  const { t, i18n } = useTranslation()
  // t('common.save') → "保存" / "Save"
  // i18n.language     → "ja" / "en"
}
```

### 翻訳キー構造 (`src/locale/languages/*.json`)
| セクション | 用途 |
|---|---|
| `common` | 汎用ラベル（保存・削除・キャンセルなど） |
| `menu` | サイドバーナビゲーション |
| `title` | タイトルバーボタン（最小化・最大化・閉じる） |
| `status` | ジョブ実行ステータス（waiting/running/completed/error/cancelled） |
| `dataStatus` | データ状態バッジ（none/locked/available/deleted） |
| `tabs` | タブラベル（ファイル一覧・設定・キュー・履歴・環境・Blender） |
| `breadcrumb` | パンくずリスト |
| `project` | プロジェクト操作 |
| `file` | ファイル（.blend）設定 |
| `workspace` | ワークスペース設定（フレーム・スレッド・サンプル数など） |
| `queue` | キュー画面 |
| `job` | ジョブ詳細・削除操作 |
| `dialog` | ダイアログ内ラベル（ステータス・フレーム・Blenderパスなど） |
| `settings` | 設定画面（言語・作業ディレクトリ・Blender登録など） |
| `table` | テーブルヘッダ |
| `time` | 時間単位（秒・分・時間） |
| `pagination` | ページネーション |
| `viewer` | 画像ビューア（再生・停止） |
| `render` | レンダリング確認ダイアログ |

### 新しいキーを追加するとき
1. `en.json` と `ja.json` の両方に同じキーを追加する
2. コンポーネントで `t('section.key')` を使う
3. 言語ファイルは Vite の動的 `import()` で読み込まれる（ビルド時にバンドル済み）

### `LANGUAGES` 定数
`src/languages.jsx` からエクスポートされる配列。設定画面のセレクタで使用。
```js
export const LANGUAGES = [
  { code: "ja", label: "日本語" },
  { code: "en", label: "English" },
]
```
新しい言語を追加する場合はここに追記し、対応する JSON ファイルを `src/locale/languages/` に置く。
