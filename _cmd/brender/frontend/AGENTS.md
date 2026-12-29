# AGENTS.md — フロントエンド規約

`_cmd/brender/frontend/` 配下の作業時に適用される規約。プロジェクト全体の概要・ビルドコマンドはルートの `AGENTS.md`、データモデルの詳細は Skill `brender-data-model` を参照。

このファイルには、どの画面を直すときも要る決まりだけを置く。詳細は以下にあり（正本はリポジトリルートの `_docs/skills/<名前>/SKILL.md`）、**該当する作業の前に読む**。詳細を足すときも分割先に書く。

| 内容 | 場所 |
|---|---|
| 画面の階層と遷移・ページとタブの構成・パンくず・種別アイコン・一覧・サイドバー・ページネーション・権限による出し分け | Skill `brender-frontend-pages` |
| API ラッパー・イベントバス・ファイルダイアログ・共通ダイアログ・メッセージ表示・国際化 | Skill `brender-frontend-lib` |
| テーマ・カラー変数・レイアウト・フォーム・左右分割・ボタンの色 | Skill `brender-frontend-style` |
| 進捗バーの計算式・進捗フィールド（`now_tile` / `frame_active` など）の意味 | Skill `brender-render-pipeline` |
| ロール体系 | Skill `brender-access-control` |
| ブラウザからの呼び出し・認証・SSE | Skill `brender-server-mode` |

## 構成

```
src/
  App.jsx        ページの切り替え（navigate）
  layouts/       MainLayout（サイドバー・エラーのバー）
  pages/         ページ。ファイルは枠だけにし、中身はページ名のフォルダに分ける（pages/projects/file/・workspace/・job/）
  components/    ページの間で共通の部品
  lib/           共通の関数（api/・appEvents.js・dialogs.js・toast.jsx・theme.js・roles.js など）
  locale/        翻訳（languages/ja.json・en.json）
public/style.css CSS はここ
bindings/        生成物（wails3 generate bindings）。手で直さない
```

画面の階層: プロジェクト一覧 → プロジェクト詳細 → ファイル画面（左: ワークスペース一覧 / 右: 選んだワークスペース） → 実行結果（JobPage）

## 守る決まり

**画面**（`brender-frontend-pages`）
- ワークスペースは単独のページを持たない。必ずファイル画面の中で開き、ワークスペースに関する表示は `WorkspacePanel` に足す。
- パンくずは `HierarchyBreadcrumb` 経由でのみ作る（ページ側で `<Breadcrumb items={[...]}>` を組み立てない）。
- 種別（プロジェクト・ファイル・ワークスペース・実行結果）のアイコンは `EntityIcon` で出す。
- 新しく作る前に共通の部品を探す: レンダリングの確認は `RenderConfirmDialog`、サムネイル欄は `ThumbnailPicker`、サムネイルの取得は `useThumbnail`、.blend にシーン・カメラ・エンジンが今もあるかは `lib/blendSelections.js`。
- ロールによる出し分けは `lib/roles.js` の `roleAtLeast(role, 'editor')`（`role === 'owner' || role === ...` を並べない）。
- 操作の説明文を画面内に書かない（ボタンの `title` に入れる）。

**API・イベント**（`brender-frontend-lib`）
- Wails Service（`bindings/`）を直接呼ばず、必ず `src/lib/api/` のラッパー経由で呼ぶ。引数は常にオブジェクト形式（`ProjectApi.get({ id })`）。
- `isWails()` で API を分けない。使ってよいのは見た目の分かれ道（ウィンドウ操作・ダイアログ・イベントの受け方・別ウィンドウかタブか）だけ。
- イベントは `onAppEvent(name, fn)` で受け、返り値を `useEffect` の後始末で呼ぶ。`Events.On`・`EventSource` をページから直接使わない。

**ダイアログ・メッセージ**（`brender-frontend-lib`）
- OS のファイル選択は `lib/dialogs.js` の `openFile` / `openDirectory` / `saveFile` を通す（`Dialogs.OpenFile` を直接呼ばない）。取り消しは `''` が返る。
- モーダルは `Dialog` / `ConfirmDialog` で作る（`.dialog-overlay` を直接書かない）。**削除操作には必ず `ConfirmDialog` を挟む**（`window.confirm` は使わない）。
- 成功は `useToast()` の `showToast`、操作の失敗は `useMessage()` の `showError`。入力検証エラーは欄の近くに、ダイアログ内のエラーは `message` prop に出す。

**文言・見た目**（`brender-frontend-lib`・`brender-frontend-style`）
- 文言は `t('section.key')` で出し、キーは `ja.json` と `en.json` の両方に足す。
- 色をハードコードせず CSS 変数を使う（前景は `rgba(var(--fg), 0.87)`、背景は `--bg` 系）。ダークとライトの両方で確かめる。
- ボタンの色は役割で決める: 表示・移動 `.btn`、保存・作成 `.btn-green`、非主要な更新 `.btn-outline`、削除 `.btn-danger`、Blender の実行 `.btn-run`、キャンセル `.btn-ghost`。
- 設定フォームは `.form` > `.form-row` > `.form-field` で組み、操作行は `.form-actions`（削除が左・保存が右）。
