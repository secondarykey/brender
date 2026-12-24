---
name: brender-runtime
description: >
  Brender の実行環境まわりの仕組み。ログ（log/ パッケージ・出し先・レベル）、起動設定ファイル
  （config/・~/.brender/brender.ini の log_dir / db_path とキーの足し方）、DB ファイルの場所と SQLite の接続設定（WAL）、
  Temp ディレクトリと Blender 用 Python スクリプトの生成・掃除、システムモニタ（sysmon/・SysMon.Keep・nvidia-smi）、
  Windows で子プロセスのコンソールを隠す決まり（runCommand / HideConsole）を扱う。
  log/・config/・sysmon/・api/sysmon.go・model.Init・exec の createScript を変更するとき、ログの出力を
  足す・直すとき、外部コマンドを起動する処理を足すとき、brender.ini のキーを足すときは
  必ずこのSkillを参照すること。
---

# Brender 実行環境（ログ・設定ファイル・Temp・子プロセス）

## DB ファイル

The DB is stored at `~/.brender/brender.db` (SQLite, created automatically on first run). パスは `~/.brender/brender.ini` の `db_path` で上書き可（下の「起動設定ファイル」を参照）。`model.Init` は DSN に `_pragma=journal_mode(WAL)` / `synchronous(NORMAL)` を付与し、サーバモードの同時アクセス時の `database is locked` を避ける（glebarez ドライバは接続ごとに `busy_timeout=5000ms` を既定で適用）。WAL 有効時は `brender.db-wal` / `-shm` が併設される。

## ログ (`log/`)

土台は `github.com/wenteasy/log`。作り方の決まりごとの正は wenteasy/log の README「使う側のやり方（自分の log パッケージを作る）」（ライブラリとしても使われる形）。

- **brender のコードは `brender/log` の関数でログを出す**（標準の `log`・`slog`・wenteasy/log を直接使わない）。`log.Info("msg", "key", v)` は slog と同じキーと値の形、printf は `log.Infof(...)`。混ぜない（`Info` に書式を渡すと整形されず `!BADKEY` になる）
- **wenteasy/log を import するのは `log/` の中だけ。** brender を使う人に見せるのは `slog.Level` と `*slog.Logger`（`log.SetLogger` / `log.Logger`）だけ
- **出口を組む（`log.Init` / `slog.SetDefault`）のは `_cmd/brender` と `_cmd/brender-tool` の main だけ。** `exec/`・`api/` などからは呼ばない。ログが書けなくてもアプリは止めない（`Init` は出せる出口で組み、理由を error で返す）
- ⚠️ `log/log.go` の `output` は公開関数から直接呼ぶ（間に関数を挟むと、記録される位置が全部 `log` パッケージになる）。歯止めは `log/log_test.go` の `TestCallerIsTheCaller`
- 出し先: デスクトップは `brender_<日付>.log`（`wails3 dev` は Info からでターミナルにも出す、配る exe は Notice から）、brender-tool は `brender-tool_<日付>.log`（ファイルだけ、`-v` で Debug）。dev かどうかは `-tags production` の有無（`_cmd/brender/devmode_*.go`）で見分ける。Wails 自身のログも `application.Options.Logger: log.Logger()` で同じ出口へ
- 設定画面のレベル変更は `log.SetLevel`（`Init` で組んだ出口にだけ効く。`SetLogger` で別の Logger を渡したときは効かない）。GORM のログは `log.NewDBLogger()` で `logger=db` の印付き

## 起動設定ファイル (`config/`, `~/.brender/brender.ini`)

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

## Temp ディレクトリ構成

```
{TempDir}/brender/
  logs/                  ← アプリログ（brender_YYYYMMDD.log / brender-tool_YYYYMMDD.log、日次・追記。2 日より古いものは .log.gz、100 日分を残す）。brender.ini の log_dir で変更可
  scripts/               ← Blender 用 Python 生成スクリプト
    tool_*.py            ← シーン/エンジン解析（getToolPythonFile でプロセス内1回キャッシュ）
    run_*.py             ← レンダリング実行（毎回生成）
    samples_*.py         ← サンプル比較（毎回生成）
```
スクリプトは生成のみで削除しない（クリーンアップ方針）。常駐するサーバモードでの無制限な蓄積を防ぐため、起動時に `api.ClearScripts()`（→ `exec.ClearScripts()`）が `scripts/` を一掃する。生成は `exec.createScript(tmplName, pattern, dto)` に集約。テンプレートに文字列を埋めるときは `{{ py .X }}`（Python の文字列リテラルにする。シーン名・カメラ名でコードを差し込まれないように）。

## システムモニタ (`sysmon/`, `api/sysmon.go`)

CPU・メモリ・GPU の使用率を `system:stats` イベントで配る。GPU は `nvidia-smi` で取る（NVIDIA のみ。見つからなければ GPU の行は出さず、起動もしない）。**キューページの `SystemStats` が表示しているあいだだけ動く**: 画面が 10 秒ごとに `SysMon.Keep` を呼び（隠れているあいだは呼ばない）、`sysmon.Keep` が 5 秒ごとに収集、15 秒 Keep が来なければ自分で止まる。期限で止まるので、サーバモードで複数のブラウザが見ていても数を数えずに済む。

## 子プロセスはコンソールを隠す（Windows）

配る exe は `-H windowsgui` でコンソールを持たないので、コンソールアプリを素の `exec.Command` で起動すると、そのたびに窓が一瞬開く。`exec/` の `runCommand` を使うか `exec.HideConsole(cmd)` を通す（`sysmon/` は model に依存させないよう、同じ設定の `hideConsole` を自分で持つ）。`wails3 dev` は親のコンソールを共有するので窓が出ず、dev では気づけない。
