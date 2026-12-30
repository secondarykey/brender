---
name: brender-render-pipeline
description: >
  Brender のレンダリングパイプラインの詳細仕様。非同期レンダリング実行（Enqueue・同時実行制御・
  MaxConcurrentJobs）、起動時キューリカバリ（RecoverStaleQueues・interrupted/recovering ステータス）、
  ProcessingWriter による Blender 標準出力のリアルタイムパース（Blender 4.x/5.x、Cycles/EEVEE/Workbench
  のエンジン別フレーム検出・タイル/サンプル進捗・ETA 計算）、進捗トラッキング（exec/progress.go）、
  進捗バー計算式（queueProgress.js）・終わったジョブの見せ方、サムネイル自動生成（api/thumbnail.go）、CLI ターミナル表示を扱う。
  api/queue*.go・api/schedule.go・api/job*.go・api/thumbnail.go・exec/writer.go・exec/progress.go・_cmd/brender-tool/・
  QueuePage.jsx・finishedJobs.js・useQueueItem.js を変更するとき、またはキュー・レンダリング進捗・ジョブステータス・リカバリ・
  サムネイルに関する作業のときは必ずこのSkillを参照すること。
---

# Brender レンダリングパイプライン詳細

Queue/Job のステータス一覧・データモデルは Skill `brender-data-model` を参照。このSkillは実装の詳細仕様を扱う。

## サムネイル自動生成 (`api/thumbnail.go`)

ファイル登録時（`AddProjectFile`）に非同期で `CreateDefaultWorkspace` を呼び出す。サムネイル専用のものは作らず、「既定のワークスペースを作って、そこで Test 出力をした」形にする。

**フロー**:
1. ワークスペース「Default」を既定の設定で作成（`model.CreateWorkspace`。画面の「新規作成」と同じもの）
2. そこで `TestEnqueue`（開始 0・終了 -1 = シーンのフレーム範囲 → 中間フレーム `(start+end)/2` を 1 枚、サンプル 8）を投入。そのワークスペースの Test ジョブとして履歴に残る。ジョブ名は「ファイル名 Default (Test)(フレーム-フレーム)」（全ジョブ共通で `jobName` がファイル名を頭に付ける）
3. ファイルのサムネイルが要るとき、`thumbnail.jpg` が無ければ `model.GetLatestTestJobByFile`（そのファイルの、どのワークスペースかを問わない最新の完了した Test ジョブ）の出力を `convertToJPEG` で 640×360 JPEG に変換して保存する
4. エラーはログ出力のみ（ファイル登録をブロックしない）

**変換ロジック** (`convertToJPEG`):
- キャンバス 640×360（黒背景）
- 元画像をアスペクト比保持でキャンバスに収まる最大サイズに縮小（長辺基準 `min(W/srcW, H/srcH)`）
- 中央配置、JPEG quality 85

**パス解決** (`thumbnailPath`): サムネイル種別（プロジェクト/ファイル/ワークスペース）ごとの `thumbnail.jpg` のパスを返す共通ヘルパー。無ければ完了ジョブ出力から生成する。取得・設定（`Set*From*` の元の画像）・HTTP 配信で共用する。

**書き込みと排他**: ジョブが終わると、ワークスペースの一覧とパネルなどが同じサムネイルを同時に取りに来る。`thumbnail.jpg` は「有れば完成している」とみなされるので、直接書かない。
- 無いときに作るのは `ensureThumbnail`、設定で置き換えるのは `saveThumbnail`。どちらもパスごとのロック（`lockThumbnail`）を取る。同時に来た分は最初の1つが作り、ほかは待って使う
- `writeJPEG` が一時ファイル（`thumbnail-*.tmp`）に書き終えてから置き換える。Windows では読んでいる間は置き換えられないので、少し待ってやり直す
- `thumbnailRef` の base64 の読み取りも同じロックを取る（置き換えの瞬間は開けない）

**返す形は2つ。決めるのは `thumbnailRef` だけ**（呼び出し元で分けない。サービスに分かれ道を書かない）:
- `GetFileThumbnail` / `GetProjectThumbnail` / `GetWorkspaceThumbnail`（ctx で権限を見る）と `Set*Thumbnail*` は、どれも最後に `thumbnailRef(ctx, path, ...)` を通す
- **base64**（ウィンドウ。`api.FromBrowser(ctx)` が false）: `imageToBase64` でデータURIを返す。
- **URL 配信**（ブラウザ）: `/thumbnail?project_id=...&file_id=...&v={mtime の ns}` を返し、実体は REST の `GET /thumbnail`（`api.ServeThumbnailPath`、認証+アクセス権限チェック+`Last-Modified` による 304）が配信する。base64 の 33% 肥大を避け、ブラウザキャッシュを効かせる。`v` で再生成時にキャッシュを更新する（秒だと同じ秒に2回設定したときに古い画像が出るので ns）。存在しなければ空文字（フロントはプレースホルダ表示のまま `queue:changed` で再取得）。
- フロントの `ProjectApi.getFileThumbnail` はどちらのモードでも文字列（データURI or URL）を返すため、`<img src>` にそのまま渡せる（消費側コードはモード非依存）。

**隠しワークスペース（`is_system`）は廃止**: 以前はサムネイル用のワークスペースを `IsSystem=true` で作って一覧から隠していたため、ワークスペースもジョブも画面から辿れず浮いていた。起動時の `model.migrateSystemWorkspaces` が `workspaces.is_system` 列を消し、既存分を普通のワークスペースとして一覧に出す（列が無ければ何もしない）。そこにあったのも Test ジョブなので、ファイルのサムネイルはそのまま辿れる。

## Async rendering flow (`api/queue*.go`・`api/schedule.go`)

ファイルの分け方: 一覧・キャンセルは `queue.go`、設定の解決と確認（`RenderPreview`・`fileOverrides`・`resolveRenderBase`・`PreviewRender`）は `queue_preview.go`、投入は `queue_enqueue.go`、終わったジョブの再実行は `queue_rerun.go`、実行と終了（`executeQueue`・`finishJob`・`applyAutoLock`）は `queue_run.go`、起動の判定（`schedule`・`runQueue`）は `schedule.go`、Blender の kill と `shuttingDown` は `queue_process.go`、起動時のリカバリは `queue_recover.go`。ジョブの側は、一覧・更新・削除・ロックが `job.go`、出力ファイル（画像・zip・ログ・削除）が `job_files.go`、出力データの掃除と容量の実測が `job_clean.go`（動画作成は `movie.go`）。

`Enqueue()` → `PreviewRender()` でパラメータ解決 → `enqueuePreview()` → `enqueueJob()` でジョブ作成・キュー投入。
ID・出力先・重複チェック・`schedule()` は `enqueueJob(ctx, job)` に集めてある。投入の入口（通常・Test・サンプル比較・再実行）を足すときも、設定だけを入れた `Job` を作ってこれに渡す。
画面の確認ダイアログからは `PreviewRender()` → `EnqueueWithPreview(preview)`。`preview` は画面から戻ってくるので信用せず、サーバで `PreviewRender()` し直して確認した内容（`sameRenderSettings`）と違えば `ErrPreviewChanged` で断り、サーバで作った方で `enqueuePreview()` する（Skill `brender-access-control`）。
スクリプトのテンプレート（`exec/_assets/*.tmpl`）へ文字列を埋めるときは `{{ py .X }}` を使う（シーン名・カメラ名で Python を差し込まれないように）。

**パラメータ解決** (`resolveRenderBase` / `fileOverrides`):
- Blender/シーン/エンジン/カメラの解決は「固定フラグ付きファイル指定 → 呼び出し側の指定（ワークスペース or テスト params）→ ファイル指定 → シーンのデフォルト」の優先順位。
- このフォールバックは `resolveRenderBase()` に集約されており、`PreviewRender()` と `TestEnqueue()` が共用する（`fileOverrides` がファイルの固定フラグ+値を保持し、`resolveScene/Engine/Camera/BlenderID` メソッドで各項目を解決）。優先順位を変える場合はここ一箇所を直す。

**再実行** (`RerunJob`。サービスは `Queue.Rerun`、画面はキュー画面の「キュー」「実行履歴」の「再実行」):
- 終わったジョブに**残っている設定**で新しいジョブを作る。ワークスペース・ファイルの今の設定（固定フラグを含む）は使わないので `resolveRenderBase()` は通さない。確認ダイアログも出さない
- .blend は今のファイルを読む（場所も `ProjectFile` の今のパス）。もとのジョブと出力には触らない
- 断るもの: runner 未満・終わっていない・ワークスペースが無い・使った Blender の登録が無い・シーンが .blend に無い・同じワークスペースのジョブがキューにある
- 写す項目は `copyJobSettings()`（起動時のリカバリと共用）。`Job` にレンダリングの設定の項目を足したら、ここにも足す

**サンプル数の確認** (`exec.CheckSamples`):
- Workbench のサンプル数は決まった値（5・8・11・16・32）しか使えず、ほかの値は Python の `TypeError` になる。`enqueueJob()` が `Samples` と `SamplesList` を確かめ、使えない値があれば投入の前に断る（通常・Test・サンプル比較・再実行のどれも通る）
- サンプル比較の画面の既定のリストは、実際に使われるエンジンで変わる（`workspaceForm.js` の `effectiveEngine`・`defaultSamplesList`）。使える値を変えるときは両方を直す

**同時実行制御**:
- `getMaxConcurrentJobs()` が `model.GetEnv().MaxConcurrentJobs` を読む（デフォルト 1、0 以下も 1 扱い）。設定画面の Blender タブで変更可能。
- **キューを起動する入口は `schedule()` だけ**。実行上限の空きの数だけ、待ち（`waiting`/`recovering`）を古い順（キュー ID = UUID v7 の順）に `MarkQueueStarting()`（DB で status を running に変更）してから、`scheduleMu` を放して `go runQueue()`（= `dispatchQueue`。テストで差し替える）で起動する。`shuttingDown` 中は何もしない
- 呼ぶところ: 投入（待ちに入れてから呼ぶので、空きがあっても先に待っているジョブを追い越さない）・`finishJob`・`CancelQueue`・`SetMaxConcurrentJobs`（上限を上げたらすぐ起動）・`UpdateWorkDir`（lock を外したらすぐ起動）・`StartRecoveredQueues`。空きが増える・起動できるジョブが増える処理を足したら、そこからも呼ぶ
- lock 中の作業ディレクトリのジョブは飛ばして後ろを起動する（先頭で全部を止めない）
- 同一ワークスペースの重複投入禁止: `ExistsQueueByWorkspace` で事前チェック。ダブルクリック等の競合を防ぐため、この重複チェックから `CreateQueue` までを `enqueueMu sync.Mutex` で直列化する（`scheduleMu` とは別ロック、順序が交差しないためデッドロックしない）。出力先の基底パスは `enqueueMu` を取ったあとに `writableProjectBaseDir` で読む（データの移動中・作業ディレクトリのロック中は断る。取る前に読むと、読んだあとに移動が終わって旧パスへ出力してしまう）。移動の側も `enqueueMu` を取ってから「キューが無いこと」を確かめて移動中の印を付ける（`api/work_dir_move.go`）。

**`executeQueue` の流れ**:
1. `ProcessingWriter` 作成、`exec.RegisterProgress` 登録
2. `render.log` を出力ディレクトリに作成（stdout/stderr を MultiWriter で書き込む）
3. `b.RunWithPID()` で Blender 起動
4. `model.UpdateQueueRunning(id, pid)` で PID・開始時刻を記録
5. `errCh` から完了を待ち、`finishJob()` を呼ぶ

サンプル比較（`executeSamplesComparison`）も流れは同じ。違いは、`-P` のスクリプト（`samples_comparison.tmpl`）の中で値ごとに `bpy.ops.render.render()` を呼ぶこと。`-S` は渡さないので、`scene=` でシーンを渡す（渡さないと、.blend を保存したときに開いていたシーンが別の場所に出力され、ジョブは画像なしで成功になる）。

**スクリプトのエラー**: Blender は `-P` のスクリプトが Python のエラーで落ちても終了コード 0 で終わり、通常のレンダリングはそのまま続く。
- ジョブの実行では `b.ExitOnScriptError` を立てる（`--python-exit-code 1` が `-P` より前に入る。引数は順に処理されるので、後ろに置くと効かない）。落ちたジョブは `error` になる
- 理由は `exec.ScriptErrorWriter` が標準エラー出力の Traceback から拾い、`Job.ErrorMsg` に「スクリプトのエラー: TypeError: ...」と残す。アドオンも Traceback を出すので、渡したスクリプトのファイル名が出てくるものだけを見る
- `RunTool()` では立てない（取れた結果で成否を決めている）

`finishJob()` は完了時に `dirSize()` で出力ディレクトリ容量を計算して `Job.DiskSize` に保存、Queue レコードを削除後 `schedule()` → `notifyQueueChanged()` を呼ぶ。`shuttingDown` が立っているときは何もせずに戻る（Queue を `running` のまま残し、次回起動時のリカバリに任せる）。

容量はどこでも `dirSize()`（`api/job_files.go`）で数える。ログや動画も含めた全ファイルの合計で、ジョブを消したときに空く量と合う。ジョブの `DiskSize`・掃除の前の実測（`MeasureFilteredDiskSize`）・プロジェクトの容量（`GetProjectDiskSize`）が同じ数え方になるよう、自前で `WalkDir` しないこと。2026-11-17 より前に完了したジョブの `DiskSize` は画像だけの合計のまま。

**実行中キューの強制終了は2種類あり、`shuttingDown` を立てるのは終了時だけ**:
| 関数 | 呼び出し元 | `shuttingDown` | kill されたジョブの後始末 |
|---|---|---|---|
| `KillRunningQueues()` | アプリ終了時（`main.go` の `shutdown`。`application.Options.OnShutdown` から、どの終わり方でも呼ばれる） | 立てる | `finishJob` がスキップ → Queue が残り、次回起動時に `interrupted` + 再実行 |
| `KillRunningQueuesByUser(ctx)` | 利用者の操作（サービス `Queue.KillRunning`。ブラウザからも同じメソッド、admin 限定） | 立てない | 実行 goroutine の `finishJob` が `cancelled`（`JobDataCorrupted`、エラー文なし。`CancelQueue` と同じ扱い）で閉じ、Queue 削除・次の待機キュー起動まで通常どおり |

kill 部分は内部関数 `killRunningQueues()` に共通化している。利用者の強制終了では kill したキュー ID を `userKilledQueues`（`sync.Map`）に kill より先に記録し、`finishJob` がそれを見て `error` ではなく `cancelled` にする（kill できなかったキューは記録を外し、ジョブはそのまま走り続ける）。利用者の操作から `KillRunningQueues()` を呼ぶと `shuttingDown` が立ったままになり、再起動まで全ジョブの完了記録と次キューの起動が止まるので呼ばないこと。

## 起動時キューリカバリ (`api/queue_recover.go`)

アプリがクラッシュや強制終了した場合、Queue テーブルに `running` 状態のレコードが残る。次回起動時に `RecoverStaleQueues()` がこれを検出してリカバリする。

**フロー**（`main.go` の `initDB()` 直後に呼ばれる）:
1. `running` 状態の Queue を全件取得
2. 孤立プロセスが生きていれば `killQueueProcess()` で `Kill()` する（Mac では生存する場合がある）
3. 旧ジョブを `interrupted`（中断）ステータスで閉じる — 途中の render.log やフレーム出力が履歴として残る
4. 同じパラメータで新しい Job + Queue を `recovering` ステータスで作成（出力ディレクトリは新規）
5. `QueueChangedHook` 設定後に `StartRecoveredQueues()` でスケジューラを起動し、再実行を開始

**フロントエンドのバッジ表示**: `recovering` は「再実行待ち」（オレンジ）、`interrupted` は「中断」（紫）。

**プロセス生存の OS 差異**:
- Windows: 親プロセス終了時に子プロセス（Blender）も終了する
- Mac/Linux: 子プロセスは orphan として生存する（init に引き取られる）
- いずれの場合も stdout パイプは切断され再接続不可のため、新ジョブで再実行する

**PID 誤殺の防止** (`killQueueProcess` / `isBlenderProcess`):
保存済み PID は OS に再利用され別プロセスへ割り当てられている可能性がある。`Kill()` する前に gopsutil（`process.NewProcess`）で実行ファイルを検証し、記録された Blender パスと一致するか実行ファイル名に "blender" を含む場合のみ kill する。検証できない場合は kill をスキップ（無関係なプロセスの誤殺より orphan 残存を許容）。`RecoverStaleQueues` / `CancelQueue` / `killRunningQueues`（`KillRunningQueues` / `KillRunningQueuesByUser`）の3箇所で共通利用する。kill を実行できたかを `bool` で返す。

## イベント配信フック (`api/*.go` の `XxxHook` + `main.go` の `emit`)

`api` 層は各種イベントを `var XxxHook func(...)` の関数変数で公開する（`QueueChangedHook` / `BlenderWarningHook` / `MigrationHook` / `MovieCreatedHook` / `WorkDirChangeDirHook` / `SystemStatsHook`）。キューの件数が変化したとき（Enqueue・finishJob・CancelQueue 後）に `QueueChangedHook` が呼ばれる、といった具合。

`main.go` はこれらのフックを**単一の `emit(name, data)` クロージャ**にまとめて設定する。`emit` は Wails Event へ送り、サーバモードなら SSE broker（`rest.SSEBroker.Emit`）へも配る：
```go
emit := func(name string, data any) {
    application.Get().Event.Emit(name, data)
    if broker != nil { broker.Emit(name, data) }
}
api.QueueChangedHook = func(count int64) { emit("queue:changed", count) }
// ...他のフックも同様に emit を通す
```
新しいイベントを足すときも `emit` を経由すれば、Wails と SSE の両トランスポートへ確実に届く（フックごとに SSE ラップを書くと漏れる）。`broker` はフック設定より前に生成しておく。

## Job deletion (`api/job.go`)

`DeleteJob(id)` — ジョブの `OutputDir` を `os.RemoveAll` で削除してから DB レコードを削除する（ディレクトリが存在する場合のみ）。

## ProcessingWriter (`exec/writer.go`)

Parses Blender's stdout/stderr in real time. Thread-safe — `Result()` returns a `ProcessingResult` snapshot.

**Blender output format compatibility:**
- Blender 4.x (`formatLegacy`): `Fra:N Mem:... | Time:... | ...`
- Blender 5.x (`formatStructured`): `HH:MM.SS  category  | Fra: N | Mem: ... | detail`

**Engine-specific frame detection:**
- **Cycles / EEVEE**: `Fra: N` segment → `parseLog()` → resets sub-frame state, sets `everSawFra=true`
- **Workbench**: `Rendering frame N` segment → `parseWorkbenchFrame()` (no `Fra:` lines at all)
- **EEVEE**: outputs BOTH `Rendering frame N` (frame transition) AND `Fra: N | Rendering M/K samples`

**Sub-frame progress tracking (`NowTile`, `TotalTiles`, `NowSample`, `TotalSamples`):**
- Cycles (tiles): `Rendered N/M Tiles, Sample P/Q` — completed tiles + sample within current tile
- Cycles (no tiles): `Sample N/M`
- EEVEE: `Rendering N / M samples`
- Workbench: no sub-frame data

**`frameActive` / `everSawFra` flags:**
- `everSawFra`: sticky flag, set `true` on first `Fra:` line, never reset. Distinguishes Workbench (never set) from Cycles/EEVEE (set during frame 1 sync).
- `frameActive`: `false` during Cycles init/sync phase (before first sample), `true` once sub-frame data arrives. For Workbench, set `true` immediately in `parseWorkbenchFrame`. On EEVEE/Cycles frame transitions (`Rendering frame N` with `everSawFra=true`): resets samples but keeps `frameActive` as-is (no "準備中..." flicker between frames).
- Frontend uses `q.frame_active` to show "準備中..." vs frame number.

**ETA calculation:**
- Frame-complete ETA: `updateAverageTime()` — averages per-frame `Time:` values, scales by remaining frames.
- Sub-frame ETA: `updateExpectedFromSubFrame()` — called on each sample update; uses `elapsed / overallPct` where `overallPct = (framesDone + subPct) / totalFrames`. Provides ETA during long single-frame Cycles renders.

## Progress tracking (`exec/progress.go`)

`RegisterProgress(id, pw)` / `GetProgress(id)` / `UnregisterProgress(id)` — in-memory map keyed by Queue ID. `ListQueueItems()` in `api/queue.go` attaches live progress fields (`NowFrame`, `NowTile`, `TotalTiles`, `NowSample`, `TotalSamples`, `FrameActive`, `AverageSec`, `ExpectedAt`, `Log1`, `Log2`) to `QueueItem` for the frontend.

## Frontend progress bar (`src/lib/queueProgress.js`・`src/components/QueueProgress.jsx`)

計算は `queueProgress.js`（`subFramePct` / `progressPct` / `elapsed` / `formatETA`）、バー・フレーム・ログの表示は `QueueProgress` に集めてある。キュー画面・実行結果（`job/JobProgress`）が共用し、ミニモニターは `subFramePct` を使う。ページ側に計算式を書かない。

```js
// Sub-frame progress 0.0–1.0（now_sample は処理中のサンプルなので 1 引く）
const sample = Math.max(0, q.now_sample - 1)
if (q.total_tiles > 0 && q.total_samples > 0)
  return (q.now_tile * q.total_samples + sample) / (q.total_tiles * q.total_samples)
if (q.total_samples > 0) return sample / q.total_samples
return 0
// Overall %（実行中は 99.99 で止め、100 にするのは completed だけ）
pct = ((framesDone + subFramePct(q)) / totalFrames) * 100
```
Log text (`q.log2`) is shown as-is from Blender output.

## 終わったジョブの見せ方（フロント）

Queue のレコードは終わると消えるので、待っていた画面から結果へ移れるようにしてある。

- **キュー画面** (`src/lib/finishedJobs.js`): 「キュー」タブを開いている間に一覧から消えたジョブを `addFinished` で覚え、`getJob` で終わりの状態を取って、同じ位置（ID 順）に行を残す。別の画面にいる間に終わったものは足さない。覚えるのはモジュールの変数なので、結果を見て戻っても残り、「完了分を消す」かアプリの終了・再読み込みで消える。タブを開くたびに `refreshFinished` で取り直し、取れないもの（削除済み・権限なし）は外す
- `addFinished`（`useSyncExternalStore`）と一覧の `setItems` は別々に描画される。その間に同じジョブを2行出さないよう、一覧の側から終わったものを除く
- 定期の取得と `queue:changed` の取得は重なる。古い返事で行を戻さないよう、通し番号で捨てる
- **実行結果** (`job/useQueueItem.js`): `job.status` が空（終わっていない）の間だけ `listItems` からそのジョブの分を取り、「レンダリング結果」タブの画像の場所に進捗を出す。キューから消えたら `getJob` で取り直し、画像に替わる
- JobPage の `job` は、ほかのジョブが終わったとき（`queue:changed`）にも新しいオブジェクトになる。タブの `useEffect` の依存に `job` をそのまま入れない（再生や選択が初めに戻る）。`job?.id`・`job?.status`・`job?.data_status` など要る値を入れる

## シーン・エンジンの取得

- `BlenderApi.getScenes({ installID, fileID })` — runs `exec.RunTool()` (Python `--tool` script) on the `.blend` file to extract scene names.
- `BlenderApi.getEngines({ installID })` — runs `blender -E help -b` and parses the engine list.
- Both fall back to `model.FirstBlender()` when `installID == 0`.

## RunTool 結果キャッシュ (`exec/toolcache.go`)

`RunTool()` の解析結果 `Tool` を `(cmd, filePath)` キー + ファイル更新時刻でインメモリキャッシュする。Blender 起動は数秒かかるため、同一 `.blend` への `ResolveScene` / `GetToolData` / `getScenes` 等の重複起動を排除する。特にファイル登録時のサムネイル生成（`GetToolData`（Packチェック）→ `CreateDefaultWorkspace` → `TestEnqueue` 内の `ResolveScene`）が1回の Blender 起動で済む。ファイルが編集されると mtime が変わり自動的にキャッシュミスになる。明示的な破棄は `exec.InvalidateToolCache(cmd, filePath)`。

## CLI のオプション (`_cmd/brender-tool/`)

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

## CLI terminal display (`_cmd/brender-tool/main.go`)

`runTerminalDisplay` polls `pw.Result()` every 200ms and calls `printTerminal` to render a fixed-height status block using ANSI cursor-up escape sequences. `exec.Terminal` handles line width and refresh. No JSON is output — the terminal display IS the output.
