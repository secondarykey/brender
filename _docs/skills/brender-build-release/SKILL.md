---
name: brender-build-release
description: >
  Brender の版上げ・ビルド・インストール・配布物・リリースの手順と決まり。_cmd/build.go のサブコマンド
  （version・versionup・sync・check・install・dist・audit）、版の表示（ldflags・+DEV・+Local）、
  個人の値（_cmd/local.env の DEPLOY_DEST）、main への PR のマージで動く release.yml（タグ・release ラベル・
  リリースの下書き）、CI が使う Go・wails3・Node の版のピン留め（.github/variables）を扱う。
  _cmd/build.go・_cmd/brender/version・_cmd/brender/build/・.github/ を変更するとき、package-lock.json の
  差分を扱うとき、または版上げ・インストール・リリース・CI に関する作業のときは必ずこのSkillを参照すること。
---

# Brender ビルド・版上げ・リリース

開発中の起動（`wails3 dev`）・バインディング生成・テストのコマンドはルートの `AGENTS.md` を参照。

## 版の表示

版の表示は、ビルドのときに `_cmd/build.go ldflags` が埋め込む（`build/<OS>/Taskfile.yml` の `BUILD_INFO`。main.go の `displayVersion()`）。`wails3 dev` は「次の版+DEV」、`build.go install`（`wails3 build LOCAL=true`）は「次の版+Local」、リリース（素の `wails3 build`・CI）は `version` のまま。次の版は `v`+`version` のタグがあれば patch +1、無ければ `version` のまま（minor を上げてまだ出していないときに +1 しない）。印のあるビルド（`VersionInfo.label` が空でない）だけ、タイトルバーに版を出す。コミットはログにだけ出す。`isDev`（`-tags production` の有無）は DevTools・ログの出し方にだけ使う。

## 版上げ・インストール・配布物（`_cmd/build.go`）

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

- **版の正**は `_cmd/brender/version`。`versionup`・`sync` が `build/config.yml`・`frontend/package.json`・`package-lock.json`（版の 2 か所だけ）に写し、`wails3 update build-assets` で各 OS のファイル（info.json・Info.plist など）を作り直す。build-assets がビルド情報でないファイル（`build/Taskfile.yml` など）を書き換えたら元に戻す（build-assets が失敗したときも）
- `versionup` は GitHub のタグを取ってから版を決め、ビルド情報のファイルだけをコミットする。ビルド情報のファイルに記録していない変更があれば止まる。**タグは打たない**（CI が打つ）
- `versionup` が途中で失敗したら（build-assets の失敗・コミットのフックなど）、書き換えたビルド情報を元に戻す。直してから同じ引数でやり直せる。Ctrl+C で止めたときは戻らないので、`git status` を見て `git checkout -- <パス>` で戻す
- `versionup minor`・`major` は、今の版をまだ出していなければ（タグ無し）最後に出した版から数える。もうそこまで上がっていれば今の版のまま（0.5.2 を出したあと `minor` を 2 回動かしても 0.6.0）。その先にしたいなら `X.Y.Z` で指定する
- `build/Taskfile.yml` の `generate:bindings` には `sources`・`generates` を書かず、ビルドのたびに作り直す（書くとアプリのディレクトリの中の Go しか見ず、ルートの `model/`・`api/` だけを変えたときに古い bindings のまま飛ばされる）。`run: once` は macOS の universal（arm64・amd64 を並列にビルド）で同時に 2 回作り直さないため
- 版を上げるのはリリースを決める人だけでよい。版を上げない PR はマージしても何も起きない
- `install` は `wails3 build LOCAL=true` → brender-tool の `go build`（`CGO_ENABLED=0`・`-X main.version=`）→ 起動中のものを止める → `bin/*` をコピー。版は上げない
- `dist` は brender（macOS は universal の .app）と brender-tool を作り、`dist/brender-<版>_<OS>_<ARCH>.zip` にする。CI と手元で同じ手順
- `package-lock.json` は `wails3 build`（中の npm install）が書き換えることがある。`versionup`・`audit` は lock に記録していない変更があると止まるので、意図した変更ならコミット、ビルドで書き換わっただけなら `git checkout -- <パス>` で戻す。依存の脆弱性の修正は `audit` でやる（そのコミットだけに lock の変更が入る）
- 個人の値は Git 管理外の `_cmd/local.env` に書く（`DEPLOY_DEST=D:/Program Files/brender`。アプリごとなら `DEPLOY_DEST_BRENDER=`）。worktree ではメインのチェックアウトのものを読む
- アプリ・追加の exe・CI がタグを打つかは、`build.go` の先頭の表（★）で決める

## リリース（`.github/workflows/release.yml`）

`main` への PR をマージすると release.yml が動く。

- 版が上がっている（`v`+版のタグがまだ無い）→ `build.go check` でビルド情報を確かめてから、そのタグを打つ。PR に `release` のラベルが無ければタグだけ
- `release` のラベルがある → 続けて `build.go dist` で配布物を作り、リリースの下書きを作る
- 版が上がっていない → 何もしない。`release` のラベルがあるのに版が上がっていないときはエラーにする
- 打ってあるタグをあとからリリースするときは、Actions の画面で Release を選び、タグを指定して動かす（workflow_dispatch）
- タグもリリースも `GITHUB_TOKEN` で作る（同じワークフローの中でビルドまで動かすので PAT は要らない）

brender-tool の扱い: リリースの zip（release.yml）にはデスクトップアプリと一緒に入る（`CGO_ENABLED=0` でビルド。macOS は arm64+amd64 を `lipo` で universal にしてアドホック署名）。

## Go・Wails・Node のバージョンのピン留め（`.github/variables`）

CI が使う Go・wails3 CLI・Node のバージョンは `.github/variables` の `GO_VERSION`・`WAILS_VERSION`・`NODE_VERSION` で固定する（ワークフローに版を直書きしない）。`.github/workflows/release.yml` の各ジョブが Setup Go より前に `cat .github/variables >> "$GITHUB_ENV"` で読み込む。`GO_VERSION` は手元の `go version` にパッチまで合わせる（`go-version-file: go.mod` は使わない。`go` 行は最低限要る版で、CI の版とは役目が違う）。`NODE_VERSION` は理由が無ければ最新の LTS のメジャーだけを書く。ファイルには `KEY=VALUE` 以外の行（`#` コメント）を書かない（`$GITHUB_ENV` が読めずに落ちる）。バージョン整合性チェックはリポジトリ固有のツールを持たず、Skill `wails3`（`references/advanced.md`）の一般化された手順を使う。
