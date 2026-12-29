# Brender

Blender のレンダリングを、まとめて予約して順番に任せられます。.blend ファイルごとに解像度やフレームの範囲などの設定を残しておけるので、「前と同じ設定でもう一度」もボタンひとつです。

<!-- 画像がほしい: ワークスペースの一覧とレンダリングの進み具合が見えている画面(公開してよいシーンで) -->

## こんなことができます

- **まとめて予約する** — いくつものレンダリングをキューに入れると、順番に実行します。途中で終わってしまった分は、次に起動したときにやり直します
- **設定を使い分ける** — 1 つの .blend に、解像度・フレームの範囲・サンプル数・エンジンの違う設定をいくつも持てます
- **本番の前に試す** — 1 フレームだけのテストや、サンプル数を変えた見比べができます
- **できた画像を動画にする** — 連番の画像から、そのまま動画を作れます
- **ファイルを整理する** — .blend をプロジェクトごとにまとめ、サムネイルで見分けられます
- **別の PC に任せる** — サーバモードで動かし、ブラウザから操作できます

<!-- 画像がほしい: サンプル数の比較の画面 -->

> **サーバモードは Experimental（実験的機能）です。**
> 検証が十分ではないため動作が不安定になる可能性があります。運用環境での利用は推奨しません。

## 2 つの使い方

用途に合わせて選べます。どちらも同じ zip に入っています。

- **`brender`** — レンダリングの管理まで行うデスクトップアプリです。上に挙げたことは、すべてこちらでできます
- **`brender-tool`** — Blender を裏で動かして、レンダリングだけを行うコマンドです。.blend を 1 つ渡すと、進み具合と終わる予定の時刻をターミナルに表示します。管理は要らない、スクリプトから呼びたい、というときに向いています

```powershell
brender-tool -s 1 -e 100 -o D:/render/out/ scene.blend
```

オプションや Blender の指定のしかたは [brender-tool の使い方](_docs/brender-tool.md) にあります。

## 使いはじめる

[Releases](https://github.com/secondarykey/brender/releases) の zip を展開して、`brender` を起動します（今は Windows 版だけです）。Blender は別に入れておいてください。
初回起動で OS に止められたとき(Windows の「Windows によって PC が保護されました」など)の手順は [INSTALL.md](INSTALL.md) にあります。
リリースの zip には次の 2 つが入っています。

- `brender`（デスクトップアプリ。macOS は `brender.app`）
- `brender-tool`（レンダリングだけを行うコマンド）

## くわしい説明

- [インストールと初回起動](INSTALL.md)
- [brender-tool の使い方](_docs/brender-tool.md)
- [サーバモード](_docs/server-mode.md)

## 開発者から

開発者はBlenderに関しては素人です。
こういうのがあった方が使いやすいということがあれば言ってください。

## Why "Brender"?

The name is pronounced "B-RENDA".
In Japanese, "Renda" (連打) means "rapid-fire" or "repeatedly hitting a button."
It represents the idea of managing and triggering renders at a rapid-fire pace!

## ライセンス

[MIT License](LICENSE)
