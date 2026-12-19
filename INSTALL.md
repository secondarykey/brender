# インストールと初回起動

brender は GitHub の Releases から zip で配布しています(今は Windows 版だけです)。インストーラはありません。展開した場所からそのまま起動します。zip にはデスクトップアプリの `brender` と、コマンドラインからレンダリングする `brender-tool` が入っています。

どの OS 版も、OS の発行元の署名(Windows のコード署名、macOS の Developer ID と公証)をしていません。そのため初回の起動で OS に止められます。下の手順で一度許可すれば、次からはそのまま起動できます。

## Windows

Windows 10 / 11 で動きます。画面の表示に WebView2 ランタイムを使います。Windows 11 には最初から入っています。Windows 10 で起動しないときは、[Microsoft の WebView2 のページ](https://developer.microsoft.com/microsoft-edge/webview2/)から「Evergreen Bootstrapper」を入れてください。

**初回起動の警告(SmartScreen)**

初めて起動すると「Windows によって PC が保護されました」と出ることがあります。発行元の署名が無いためで、ファイルは壊れていません。

1. 「詳細情報」を押す
2. 「実行」を押す

zip を展開する前に、zip のプロパティの「全般」の下にある「許可する」にチェックを入れて「OK」を押しておくと、この警告は出ません。PowerShell なら `Unblock-File .\brender-*.zip` でも同じです。

Windows 11 の「スマート アプリ コントロール」がオンのときは、署名の無いアプリは警告ではなくブロックされ、上の手順では起動できません。

## macOS(今は配布していません)

macOS 12 以降で動きます。.app と brender-tool は universal(Apple Silicon・Intel の両方)です。

**初回起動の警告(Gatekeeper)**

ダウンロードしたファイルには隔離属性(`com.apple.quarantine`)が付きます。そのまま起動すると「"brender" は壊れているため開けません。ゴミ箱に入れる必要があります。」と出ます。ファイルは壊れていません。

.app を「アプリケーション」フォルダに移してから、ターミナルで隔離属性を外してください。

```sh
xattr -dr com.apple.quarantine /Applications/brender.app
xattr -d com.apple.quarantine brender-tool   # brender-tool を使う場合
```

## Linux(今は配布していません)

x86_64 の Ubuntu 24.04 / Debian 13 以降で動きます(Ubuntu 24.04 でビルドしているため、それより古い glibc では起動しません)。

**要るパッケージ**

画面の表示に GTK 4 と WebKitGTK 6.0 を使います。

```sh
# Debian / Ubuntu
sudo apt install libgtk-4-1 libwebkitgtk-6.0-4
```

Fedora・RHEL 系は `gtk4` / `webkitgtk6.0`、Arch は `gtk4` / `webkitgtk-6.0` です。

**Ubuntu 23.10 以降で起動時にエラーになるとき(AppArmor)**

WebKitGTK は表示の処理をサンドボックスで隔離しますが、Ubuntu 23.10 以降は AppArmor で許可されたアプリにしかそれを認めていません。そのため、そのままでは起動時にエラーになることがあります。
