---
name: brender-data-model
description: >
  Brender のデータモデルの詳細。Environment・WorkDir・Project・ProjectFile・Workspace・Job・Queue の
  フィールドの意味と決まり、Job の Status・DataStatus・JobType の値、Queue の Status、廃止したフィールド、
  UUID の発行ルール（v4 / v7）、作業ディレクトリの中の出力の置き場所
  （projectID/fileID/workspaceID/jobID）を扱う。
  model/ 配下・api/work_dir_move.go を変更するとき、テーブルや列を足す・消すとき、ジョブのステータスや
  データ状態を扱うとき、出力ファイルのパスを組み立てるときは必ずこのSkillを参照すること。
---

# Brender データモデル

キューの実行・リカバリの流れは Skill `brender-render-pipeline`、ユーザ・権限・監査カラムは Skill `brender-access-control`、DB ファイルの場所と接続の設定は Skill `brender-runtime` を参照。

## 階層

`BlenderInstall` + `WorkDir` → `Project` + `ProjectFile` (`.blend` files) → `Workspace` (render settings) → `Job` (history) / `Queue` (active execution)

`Environment` はシステム全体の設定（`ProjectRoot` はデフォルト参照用のみ）。出力先は `Project.WorkDirID` → `WorkDir.Path` で解決する。

## モデルごとの決まり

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

## UUID 発行ルール

| エンティティ | 関数 | バージョン |
|---|---|---|
| ProjectID / ProjectFileID / WorkspaceID | `uuid.NewRandom()` | v4 |
| QueueID / JobID | `uuid.NewV7()` | v7（時刻順ソート可） |

## ディレクトリ構造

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
