# Brender

brender 

Blenderファイルを管理しながら、レンダリングを非同期実行するシステムです。
端末のみでの実行ですが、サーバ実行を可能にして別端末で実行できるようにする予定です。

サーバモードではレンダリングを他の端末(サーバ)で実行することを可能にします。
サーバモードでも利用方法は一緒になりますが、
管理するBlenderファイルは相対パスで管理することになっており、
ZIPファイルでアップロードして利用するような実行方式になります。

> **サーバモードは Experimental（実験的機能）です。**
> 検証が十分ではないため動作が不安定になる可能性があります。運用環境での利用は推奨しません。

## 配布物

リリースの zip には次の 2 つが入っています。

- `brender`（デスクトップアプリ。macOS は `brender.app`）
- `brender-tool`（コマンドラインからレンダリングする CLI。`brender-tool -version` で版を表示）

## インストールと初回起動

初回起動で OS に止められたとき(Windows の「Windows によって PC が保護されました」など)の手順は [INSTALL.md](INSTALL.md) にあります。

## Caution

開発者はBlenderに関しては素人です。
こういうのがあった方が使いやすいということがあれば言ってください。

## Why "Brender"?

The name is pronounced "B-RENDA".
In Japanese, "Renda" (連打) means "rapid-fire" or "repeatedly hitting a button."
It represents the idea of managing and triggering renders at a rapid-fire pace!
