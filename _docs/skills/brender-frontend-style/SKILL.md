---
name: brender-frontend-style
description: >
  Brender のフロントエンドの見た目。テーマ（theme.js・useTheme・data-theme のダーク/ライト/システム）、
  CSS のカラー変数（--fg・--bg 系）とアクセントカラー、レイアウトのルール（.page・.tab-content・.form-actions）、
  設定フォームの組み方（.form-row・.form-field・FieldLabel）、左右分割（.ws-detail-split・.file-split）、
  役割ごとのボタンの色（.btn-green・.btn-danger・.btn-run など）を扱う。
  _cmd/brender/frontend/public/style.css・src/lib/theme.js を変更するとき、フォームやボタンを足すとき、
  色・余白・スクロール・テーマに関する作業のときは必ずこのSkillを参照すること。
---

# Brender フロントエンドの見た目（テーマ・CSS）

共通の決まりは `_cmd/brender/frontend/AGENTS.md`、種別ごとの色（`--entity-accent`）は Skill `brender-frontend-pages` を参照。パスは `_cmd/brender/frontend/` から。

## テーマシステム (`src/lib/theme.js`)

アプリはダーク / ライト / システム設定準拠の 3 モードをサポートする。

### 設定・保存
- localStorage キー: `brender-theme`（値: `'system'` | `'dark'` | `'light'`、未設定は `'system'`）
- `system` モードは `window.matchMedia('(prefers-color-scheme: light)')` で OS 設定を自動追従
- アプリ起動時に `main.jsx` 内の `initTheme()` が `html` 要素への属性付与を行う

### テーマ適用の仕組み
- ライトモード: `document.documentElement.setAttribute('data-theme', 'light')`
- ダークモード（デフォルト）: `data-theme` 属性なし

### `useTheme` フック
```js
import { useTheme } from '../../lib/theme'
const { preference, changeTheme } = useTheme()
// preference: 'system' | 'dark' | 'light'
// changeTheme('light')  → localStorage 保存 + 即時適用
```

### 設定画面
設定 → 「基本設定」タブ → 言語セレクトの下にテーマセレクト。i18n キーは `settings.theme` / `settings.themes.{system|dark|light}`。

## CSS Conventions (`frontend/public/style.css`)

### カラー変数システム

CSS Custom Properties でダーク/ライトを切り替える。**色をハードコードせず変数を使うこと。**

| 変数 | ダーク | ライト | 用途 |
|---|---|---|---|
| `--fg` | `255, 255, 255` | `0, 0, 0` | 前景 RGB チャンネル（rgba の第1引数に使う） |
| `--bg` | `#1a1a1a` | `#f2f2f2` | メイン背景 |
| `--bg-panel` | `#111111` | `#e4e4e4` | サイドバー・タイトルバー |
| `--bg-deep` | `#111` | `#d0d0d0` | サムネイル・画像ビューア等の深い背景 |
| `--bg-card` | `#222` | `#eaeaea` | カード・タイル背景 |
| `--bg-input` | `#1e1e1e` | `#ffffff` | フォーム入力・セレクト・ダイアログ |
| `--bg-popup` | `#2a2a2a` | `#f8f8f8` | ポップアップ・オートコンプリート |
| `--bg-overlay` | `rgba(26,26,26,0.78)` | `rgba(240,240,240,0.88)` | ワークスペース一覧のオーバーレイ |
| `--bg-log-btn` | `rgba(30,30,30,0.92)` | `rgba(235,235,235,0.95)` | ログビューア浮遊ボタン |

**前景色の使い方:**
```css
/* ✅ 正しい */
color: rgba(var(--fg), 0.87);
border: 1px solid rgba(var(--fg), 0.12);
background: rgba(var(--fg), 0.06);

/* ❌ ハードコード禁止 */
color: rgba(255,255,255,0.87);
background: #1a1a1a;
```

**アクセントカラー（テーマ非依存・固定値）:**
- 青（ナビ・フォーカス）: `#4a7cdc`
- 緑（保存・完了）: `#27ae60`
- 赤（削除・エラー）: `#c0392b`
- オレンジ（実行ボタン）: `#d15904` / hover `#e86a10`

**例外:** `.movie-info-overlay` はビデオ背景が常に黒のため `rgba(255,255,255,0.88)` をライトモードでも維持（`html[data-theme="light"]` で明示的に上書き）。

### レイアウトルール
- `.page:has(.tab-nav)` → flex column, overflow hidden; `.tab-content` → flex:1, min-height:0, overflow-y:auto (タブコンテンツのみスクロール、ヘッダ固定)
- `.page` without tabs → overflow-y:auto (ページ全体スクロール)
- `.form-actions` → `justify-content: space-between` (削除ボタン左・保存ボタン右)
- `#app, #root` must both have `width/height: 100%` for the height chain to work

### フォームレイアウト
設定フォームは以下のクラスを使う（`workspace/WorkspaceSettingsForm` 等が基準）：

```jsx
<div className="form" style={{ maxWidth: 640 }}>
  <div className="form-row">                    {/* 横並び行: display:flex; gap:16px */}
    <div className="form-field" style={{ flex: 2 }}>   {/* 縦並びフィールド: flex-direction:column; gap:6px */}
      <label className="form-label">ラベル</label>     {/* 0.85rem, 60%白 */}
      <input className="form-input" style={{ width: '100%' }} />  {/* height:36px, 角丸 */}
    </div>
    <div className="form-field" style={{ flex: 1 }}>
      <label className="form-label">ラベル</label>
      <select className="form-select" />
    </div>
  </div>
</div>
```

- `form-field` を単独で使う場合も同じ（`form-row` は省略可）
- `textarea` には `textarea.form-input { height: auto; padding: 8px 10px }` が適用される。`minHeight` と `resize: vertical` をインラインで指定する
- `input` / `textarea` は `width: 100%` を付けてカラム幅いっぱいに広げる（デフォルトは `width` 未指定）
- `.form-hint` — 補足テキスト（11px, #888）
- ラベルに「（未設定時 = 値）」や固定値を添えるときは `FieldLabel`（`src/components/FieldLabel.jsx`）を使う。1行に収めて入りきらない分は「…」にし、全文は `title` で出す（横並びの欄でラベルだけ折り返すと入力の位置がずれる）
- `.form-actions` — `justify-content: space-between`（削除ボタン左・保存ボタン右）

### 左右分割レイアウト (`.ws-detail-split`)
プロジェクト設定・ファイル設定・実行結果で使用（ファイル画面のワークスペース一覧/中身の分割は別物で `.file-split` > `.ws-rail` + `.ws-pane`）：
```css
.ws-detail-split  { display: flex; gap: 32px; flex: 1; min-height: 0; overflow: hidden; }
.ws-detail-left   { flex: 3; min-width: 0; overflow-y: auto; }   /* 約60% */
.ws-detail-right  { flex: 2; min-width: 0; overflow-y: auto; }   /* 約40% */
```
- `.page:has(.ws-detail-split)` → `display: flex; flex-direction: column; overflow: hidden`
- `.tab-content:has(.ws-detail-split)` → `overflow: hidden; display: flex`
- デフォルト比率は左 3 / 右 2。左が狭くていい場合はインラインで `style={{ flex: 2 }}` / `style={{ flex: 3 }}` で上書きする

### ボタンスタイル（色は役割で統一）
| 役割 | クラス | 色 |
|---|---|---|
| 表示系・ナビゲーション | `.btn` | 青 `#4a7cdc` |
| 更新系（保存・作成など主要操作） | `.btn-green` | 緑 `#27ae60` |
| 更新系（非主要・ツール用途） | `.btn-outline` | 透明＋白枠 |
| 削除 | `.btn-danger` | 赤 `#c0392b` |
| Blender 実行（レンダリング・ファイルを開く） | `.btn-run` | オレンジ `#d15904` |
| ダイアログのキャンセル等 | `.btn-ghost` | 透明 |

- `.btn-sm` は色クラスと併用する大きさ修飾（高さ 28px）
- `.btn-outline-active` は選択モード等のトグル ON 状態用（青枠）
- タブ (`.tab-btn`)・パンくず (`.breadcrumb-link`)・ページネーション (`.pagination-btn`)・表示切替トグル (`.file-view-btn`)・サイドバー (`.nav-item`)・タイトルバー (`.titlebar-btn`) はアクションボタンではないため色規約の対象外
