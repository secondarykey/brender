# brender-tool の使い方

`brender-tool` は、.blend ファイルを 1 つ渡すと Blender を裏で動かしてレンダリングするコマンドです。Blender の画面は開かず、進み具合と終わる予定の時刻をターミナルに表示します。

プロジェクトやキューの管理はしません。設定を残したり、いくつも予約したりしたいときは、デスクトップアプリの `brender` を使ってください。`brender-tool` だけでも使えます。

## 準備

`brender-tool` は [Releases](https://github.com/secondarykey/brender/releases) の zip に入っています。Blender は別に入れておいてください。

下の例は、`brender-tool` のあるフォルダを PATH に入れてある場合の書き方です。zip を展開したフォルダでそのまま試すときは、`.\brender-tool` と書きます。

使う Blender は、次の順で決まります。

1. `-b` で指定した Blender
2. 環境変数 `BRENDER_BLENDER` に書いた Blender
3. PATH にある `blender`

いつも同じ Blender を使うなら、環境変数に入れておくと `-b` を省けます。PowerShell では次のように書きます（開いているターミナルの中だけで有効です）。

```powershell
$env:BRENDER_BLENDER = "C:\Program Files\Blender Foundation\Blender 5.2\blender.exe"
```

## レンダリングする

.blend に保存してある設定のまま、アクティブなシーンをレンダリングします。画像の保存先も .blend の設定のとおりです。

```powershell
brender-tool scene.blend
```

保存先を決めて、1〜100 フレームだけをレンダリングします。

```powershell
brender-tool -s 1 -e 100 -o D:/render/out/ scene.blend
```

- オプションは .blend ファイルより前に書きます。
- 画像の形式は、.blend の設定にかかわらず PNG になります。
- コマンドはレンダリングが終わるまで戻りません。終わると `Success!` と表示します。Blender がエラーで終わったときの終了コードは 1 です。

## オプション

| オプション | 内容 | 省いたとき |
|---|---|---|
| `-b <パス>` | 使う Blender | 「準備」の順で決まる |
| `-o <フォルダ>` | 画像の保存先。Blender の出力を記録した `render.log` も作る | .blend の設定（`render.log` は作らない） |
| `-s <番号>` | 開始フレーム | アクティブなシーンの開始フレーム |
| `-e <番号>` | 終了フレーム | アクティブなシーンの終了フレーム |
| `-S <名前>` | シーン | アクティブなシーン |
| `-E <名前>` | レンダーエンジン（`CYCLES` など） | .blend の設定 |
| `-w` | Workbench でレンダリングする（`-E` より優先） | — |
| `-v` | 進み具合の代わりに、Blender の出力をそのまま表示する | — |

次の 3 つは、表示だけをして終わります。

| オプション | 内容 |
|---|---|
| `-scenes` | .blend にあるシーンと、そのフレームの範囲（`*` がアクティブなシーン） |
| `-engines` | その Blender で使えるレンダーエンジン（.blend の指定は不要） |
| `-version` | `brender-tool` の版 |

```powershell
brender-tool -scenes scene.blend
brender-tool -engines
```

## 注意すること

**`-o` は絶対パスで書き、最後に `/` を付ける**

- 最後の `/` が無いと、フォルダ名がファイル名の頭に付きます。`D:/render/out` と書くと、画像は `D:/render/out0001.png` になります。
- Windows で相対パスを書くと、画像が今いるフォルダではなく `C:\` の下に保存されることがあります。

**`-S` でシーンを選ぶときは、`-s` と `-e` も書く**

省くと、選んだシーンではなく、アクティブなシーンのフレームの範囲でレンダリングします。範囲は `-scenes` で調べられます。

```powershell
brender-tool -S Second -s 10 -e 12 -o D:/render/second/ scene.blend
```

シーンの名前が間違っていてもエラーにはならず、別のシーンがレンダリングされることがあります。

## 進み具合の見かた

| 表示 | 内容 |
|---|---|
| `Start Time` | コマンドが Blender を動かし始めた時刻 |
| `Rendering Start Time` | レンダリングが始まった時刻 |
| `Expected End Time` | 終わる予定の時刻と、残り時間 |
| `Now Frame` | 今のフレームと、進んだ割合 |
| `Frame Average Time` | 1 フレームにかかった時間の平均 |
| `Latest Saved File` | 最後に保存した画像 |
| `Total Time` | 始めてからの時間 |

その下に、Blender の出力の最新の行が出ます。

## うまく動かないとき

- `-o` を付けたときは、保存先の `render.log` に Blender の出力が残っています。
- `-v` を付けると、Blender の出力をその場で見られます。
- `brender-tool` 自身のログは、一時フォルダの `brender/logs/brender-tool_<日付>.log` にあります（Windows では `%TEMP%\brender\logs`）。
