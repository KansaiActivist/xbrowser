# XBrowser Share (ブラウザー拡張機能)

他のブラウザーで「Xで共有」「Xでポスト」(`x.com/intent/post` など)を押したとき、
XBrowser の投稿画面を開く拡張機能です。

## 使い方

1. XBrowser の「設定」→「一般」→「他のブラウザーからの共有」をオンにします(`xbrowser://` を登録)。
2. この `extension` フォルダを、使っているブラウザーに読み込みます。
   - **Chrome / Edge**: `chrome://extensions`(Edge は `edge://extensions`)→「デベロッパー モード」をオン →
     「パッケージ化されていない拡張機能を読み込む」→ このフォルダを選ぶ。
   - **Firefox**: `manifest.firefox.json` の名前を `manifest.json` に変更(元のものは退避)してから、`about:debugging` →「このFirefox」→「一時的なアドオンを読み込む」→ `manifest.json` を選ぶ
     (Firefox は再起動すると外れます)。
3. 共有ボタンを押すと、ブラウザーが「XBrowser を開きますか?」と確認します。
   「常に許可」にすると、次からは確認なしで開きます。

## x.com を XBrowser で表示する

ツールバーの拡張機能アイコンを押して「x.com を開いたら XBrowser で表示する」をオンにします(初期状態はオフ)。
`x.com` / `twitter.com` を開くと XBrowser に渡します。ログイン連携(OAuth)・ログイン関連のページはブラウザーのまま開きます。
「ブラウザーで開く」を押したタブは、閉じるまでブラウザーのまま表示します。
拡張機能を更新したら、拡張機能の管理画面で再読み込みしてください。

## 動作

- 共有の対象は `x.com` / `twitter.com` の `/intent/post`、`/intent/tweet`、`/share` のページだけです。
- `text` `url` `hashtags` `via` `related` `in_reply_to` だけを引き継ぎ、`xbrowser://share?...` に変換します。
- 共有用のタブには「XBrowserで開く」ボタンの付いた小さなページを表示します。自動で開かない場合はボタンを押してください(ブラウザーはユーザー操作なしの外部アプリ起動を制限することがあります)。
  ブラウザーの確認ダイアログが消えるまでタブは閉じません。XBrowser を開いたあとブラウザーに戻ると、1.5秒後に自動で閉じます(「閉じる」ボタンでも閉じられます)。
- この拡張機能は通信を行いません。必要な権限は `webNavigation`(ページ移動の検知)と `storage`(設定の保存)です。
- 共有は、XBrowser が起動中なら表示中のタブで投稿画面を開きます。
