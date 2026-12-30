---
name: brender-frontend-pages
description: >
  Brender のフロントエンドの画面構成。画面の階層と遷移（navigate・ワークスペースをファイル画面の中で開く決まり）、
  App.jsx からのページとタブの構成、ページのファイルの分け方、パンくず（HierarchyBreadcrumb）、
  エンティティ種別アイコン（EntityIcon）、ファイル一覧のタイル、サムネイル（useThumbnail）、サイドバー、
  ページネーション、権限による出し分け（roleAtLeast）、作業ディレクトリ未設定のときの扱いを扱う。
  _cmd/brender/frontend/src/ の App.jsx・pages/・layouts/・components/ を変更するとき、ページ・タブ・一覧を
  足す・移すとき、画面の遷移やパンくずを変えるときは必ずこのSkillを参照すること。
---

# Brender フロントエンドの画面構成

共通の決まりは `_cmd/brender/frontend/AGENTS.md`、API・イベント・ダイアログ・翻訳は Skill `brender-frontend-lib`、色・レイアウト・ボタンは Skill `brender-frontend-style` を参照。パスは `_cmd/brender/frontend/` から。

## Navigation hierarchy

プロジェクト一覧 → プロジェクト詳細（ファイル一覧タブ） → ファイル画面（左: ワークスペース一覧 / 右: 選んだワークスペース） → 実行結果（JobPage）

**ワークスペースは単独のページを持たない。必ずファイル画面の中で開く。**
ファイルとワークスペースが同じ骨格の別ページだった頃は、どちらを見ているのか分からなくなった。
ワークスペースを開いている間もパンくずのファイル名と一覧が出たままになるよう、1画面にまとめてある。
種別と名前を大きく出す見出し帯（サムネイル＋名称のバー）は置かない（試したが不要と判断した）。

- `navigate('workspace', { ..., workspaceID })` は残してあるが、行き先は「そのワークスペースを開いた状態のファイル画面」（`App.jsx` で `file` と同じ `FileDetailPage` に流す）
- ファイル画面の中でワークスペースを切り替えるのは `navigate('file', { ..., workspaceID })`。`workspaceID` が無ければ一覧の先頭を開く
- ワークスペース用の新しいページを作らない。ワークスペースに関する表示は `WorkspacePanel`（右側）に足す

### パンくず (`src/components/HierarchyBreadcrumb.jsx`)

```
プロジェクト一覧 › プロジェクト名 › ファイル名 › ワークスペース名 › 実行結果
```

**パンくずは `HierarchyBreadcrumb` 経由でのみ作る。ページ側で `<Breadcrumb items={[...]}>` を組み立てないこと。**
ラベル・アイコン・遷移先を各ページに散らすと、階層や表現を変えるたびにページごとにずれる。

```jsx
<HierarchyBreadcrumb
  navigate={navigate}
  projectID={projectID} projectName={projectName}
  fileID={fileID}       fileName={fileName}
  workspaceID={wsID}    workspaceName={wsName}
  job                       // 実行結果ページのみ
  suffix={{ workspace: <StaleMark /> }}  // 特定階層への差し込み
/>
```

- 渡された**最下層が自動的に現在地**（リンクなし）になる。`current` のような指定は不要
- 上位階層のリンク先は各階層の**最初のタブ**（プロジェクト → ファイル一覧、ファイル → ワークスペース）。「一覧へ戻る」専用のボタンは置かない
- ファイル画面のパンくずはファイルで終わる（中で開いているワークスペースは、一覧の選択が示す）。ワークスペース階層が出るのは実行結果ページだけ
- 階層を増やすときは `HierarchyBreadcrumb` の `levels` に1件足すだけ。全ページに自動反映される
- `HierarchyBreadcrumb.test.jsx` が各ページ相当の階層でアイコン・リンク・遷移先を検証している

`Breadcrumb.jsx` は表示だけを担う下位コンポーネント（`items` の `label` / `icon` / `onClick` / `suffix` を並べる）。

### エンティティ種別アイコン (`src/components/EntityIcon.jsx`)

プロジェクト / ファイル / ワークスペース / 実行結果は一覧の見た目が近いため、種別ごとにアイコンとアクセント色を固定する。

| 種別 | アイコン | `--entity-accent` |
|---|---|---|
| `project` | `MdFolder` | `#8b5cd6` |
| `file` | `MdInsertDriveFile` | `#2b90b5` |
| `workspace` | `MdCameraAlt` | `#219a80` |
| `job` | `MdPhotoLibrary` | `#c2872b` |

- `<EntityIcon type="file" />` で名称の左に出す。パンくず・タブ・一覧の行/カードで共通
- コンテナに `entity-{type}` + `entity-bar` を付けると左端に色帯が出る（`box-shadow: inset` なので border と衝突しない）
- 種別を増やすときは `EntityIcon.jsx` の `ENTITY` と `style.css` の `.entity-{type}` の両方に足す

## Page Structure

```
App.jsx
  MainLayout (sidebar nav + queue badge)
    ProjectListPage        (/projects)
      プロジェクト新規作成: 「New Project」デフォルト値・フォーカス・全選択状態
    ProjectDetailPage      (/project/:id)
      tabs: ファイル一覧 / 設定
    FileDetailPage         (/file ・ /workspace も同じ画面)
      tab: ワークスペース → 左右分割（.file-split）
        左: file/WorkspaceRail（一覧。各行にサムネイル・名称・「▶」。行を選ぶと右が切り替わる）
             新規作成: 「New Workspace」デフォルト値・全選択状態（作成後はその行を選ぶ）
        右: WorkspacePanel（設定フォーム ＋ サムネイル・実行履歴。中身は workspace/）
             設定と「サムネイル・履歴」は横並びで別々にスクロールする（狭いときは縦に積む）
             設定フォーム末尾の操作行（削除・Test・実行・保存）は下端に固定（`.ws-pane-form .form-actions` の sticky）
             Test の説明はボタンの `title`（画面内に説明文を書かない）
      tab: 実行履歴 → このファイル全体の履歴（file/FileHistory）
      tab: ファイル設定 → 左右分割（file/FileSettingsTab）
        左: ファイル設定フォーム
        右: ThumbnailPicker（thumbnail.jpg 表示）
      ※ fileID が無く workspaceID だけで来た場合は、ワークスペースからファイルを引く
    JobPage                (/job)
      tabs: レンダリング結果 / データ表示 / 詳細（中身は job/）
      終わっていない間は、レンダリング結果にそのジョブの進捗を出す（job/JobProgress）
    QueuePage              (/queue)
      tabs: キュー（waiting/running 一覧、登録順昇順。見ている間に終わったものも残る） / 実行履歴
      終わったジョブの行には、どちらのタブにも「再実行」（そのときの設定で投入。タブは移らずトーストで知らせる）
    SettingsPage           (/settings)
      tabs: 環境 / Blender
```

After `Enqueue()` succeeds, the app navigates to the queue page (`navigate('queue')`).

**ページのファイルは枠だけにし、タブ・欄・ダイアログはページ名のフォルダに分ける**（`pages/projects/file/`・`workspace/`・`job/`）。
1 ファイルに全部入っていた頃は 1000 行を超え、useState が 50 個並んでどこを直せばよいか分からなかった。
ページの間で同じものは共通にしてある（`src/components/` と `src/lib/`）:

| 部品・関数 | 中身 |
|---|---|
| `components/RenderConfirmDialog` | レンダリングの確認（前回との比較・「同じ設定でもう一度」の警告）。ワークスペースの実行ボタンと一覧の「▶」の両方 |
| `components/QueueProgress` | キュー1件の進捗（バー・フレーム・ログ）。キュー画面と実行結果の両方 |
| `components/ThumbnailPicker` | クリックで差し替えるサムネイル欄（ファイル設定・ワークスペース） |
| `lib/blendSelections.js` | 保存してあったシーン・カメラ・エンジンが .blend に今もあるか（ファイル設定・ワークスペース設定） |
| `lib/roles.js` | ロールの強さ `roleAtLeast(role, 'runner')` など（下の「権限によるUI制御」） |

進捗バーの計算式・終わったジョブの残し方・ProcessingWriter 由来の進捗フィールド（`now_tile` / `total_samples` / `frame_active` など）の意味は Skill `brender-render-pipeline` を参照。

### ファイル一覧タイル表示 (`WorkspaceTab.jsx`)
- デフォルト表示: カード（タイル）表示
- 表示切り替えボタン: 左寄せ
- 「+ .blend ファイルを追加」ボタン: `.list-fab`（`position: sticky; bottom: 16px`）で画面下部に常時表示
- 「ディレクトリからファイルを追加」機能: プロジェクト設定タブ（SettingsTab）の作業ディレクトリセクション下に配置
- タイルサイズ: 幅 320px、縦レイアウト（サムネイル上 180px + 名称のみ下）
- サムネイル: `ProjectApi.getFileThumbnail({ projectID, fileID })` で取得（Wails は base64、サーバモードは配信URL）して `<img src>` に渡す（消費側コードはモード非依存）
- サムネイルを出す画面は `useThumbnail(fetcher, deps)`（`src/lib/useThumbnail.js`）で取る。まだ無い間は `queue:changed` のたびに取り直すので、ファイル登録直後の Test 出力が終わると、ファイルのタイル・ワークスペース一覧の行・ワークスペース/ファイルのサムネイル欄にそのまま出る

### サイドバー
- アイコンのみ表示（ラベルなし）、`title` 属性でツールチップ
- アイコンサイズ 32px、ナビアイテム 48×48px
- キューアイコン右上に実行中件数バッジ（オレンジ丸）を表示
  - 初期値は `QueueApi.list()` で取得、以後 `queue:changed` イベントで更新

### ページネーション (`src/components/Pagination.jsx`)
- `page`, `totalPages`, `onChange` に加えて `pageSize`, `onPageSizeChange`, `total` を受け付ける
- `pageSize` / `onPageSizeChange` が渡された場合、左端に表示件数セレクタ（5/10/20/100）と全件数を表示
- `totalPages` が 1 でもページ情報行は常に表示

### 権限によるUI制御
サーバモード（`Server` + `ServerAuth` 有効時）のロール体系と UI 制御の詳細は Skill `brender-access-control` を参照。要点:
- `PermissionSection.jsx`（`mode='project'` / `mode='file'`）— Wails モードでは `server && server_auth` が無効なら `return null`
- `ProjectListPage.jsx` — ブラウザモードで `AuthApi.me()` のロールを確認（`viewer` は作成不可、`me()` が `null` = 認証無効ならフルアクセス）
- ファイルに対するロール（viewer < runner < editor < workspace_creator < owner）で出し分けるときは `lib/roles.js` の `roleAtLeast(role, 'editor')` を使う（`role === 'owner' || role === ...` を並べない）。owner だけの操作は `role === 'owner'`
- `QueuePage.jsx` / `JobManagement.jsx` — `has_file_access === false` のジョブは行クリック・ナビゲーションを抑制し、ファイル名を淡色テキスト表示

### Environment setup guard
On startup, `App.jsx` calls `EnvironmentApi.get()`. If `ProjectRoot` is not set, it automatically navigates to the settings page. `ProjectListPage` also shows a warning banner and disables project creation until a root directory is configured.

`EnvironmentApi.getWorkDir()` returns `os.Getwd()` for use as the default directory in the folder picker dialog.
