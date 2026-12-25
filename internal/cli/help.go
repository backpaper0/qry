package cli

// helpText は、質問票と結果の形式の唯一の説明。形式や終了コードを変えたら、ここも直す。
// 例の質問票はそのままシェルに貼り付けられるように、字下げしない。
const helpText = `qry - 質問票をブラウザに表示し、ユーザーの回答を JSON で stdout に返す

使い方:
  qry [オプション] "質問1" "質問2"   自由記述の質問を並べる
  qry [オプション] -f <path>         JSON の質問票を使う（- なら stdin から読む）

ユーザーが送信かキャンセルをするまで終了しないので、バックグラウンドで実行し、ポーリング
せずに終了を待つことを勧める。その間、回答に依存しない作業は進めてよい。

例:
qry -f - <<'EOF'
{
  "title": "検索機能の設計",
  "description": "商品検索を追加する。現在の件数は **約 10 万件**。",
  "questions": [
    {
      "id": "db",
      "type": "single",
      "question": "どの DB を使いますか？",
      "options": [
        { "label": "PostgreSQL", "description": "本番と同じ構成", "recommended": true },
        "SQLite"
      ]
    },
    {
      "id": "features",
      "type": "multiple",
      "question": "必要な機能は？",
      "options": ["全文検索", "絞り込み"]
    },
    { "type": "text", "question": "ほかに制約はありますか？" }
  ]
}
EOF

質問票のフィールド（* は必須で、空にできない。未知のフィールドはエラー。null は省略と同じ）:
  title          見出しとタブ名。プレーンテキスト
  description    質問全体に共通する背景。Markdown
  questions *    質問の配列。1 件以上
質問:
  id             回答との対応づけに使う。重複は不可。省略すると位置から q1, q2, … になる
  type *         text（自由記述）、single（単一選択）、multiple（複数選択）
  question *     質問文。Markdown
  options        選択肢の配列。1 件以上。single と multiple では必須、text では指定不可
  other          自由に書ける「その他」を最後に付けるか。既定は true。text では指定不可
選択肢（label だけなら、オブジェクトの代わりに文字列で書ける）:
  label *        プレーンテキスト。同じ質問の中での重複は不可。「その他」は other が false のときだけ可
  description    補足。プレーンテキスト
  recommended    true なら「推奨」と表示する（選択済みにはしない）。single では 1 つまで
Markdown では表、コードブロック、リンクなども使える。HTML は文字のまま表示される。改行は \n と
書く。段落の中の改行 1 つでは行が変わらないので、段落は空行（\n\n）で分ける。
ユーザーは全問に答えないと送信できない。

出力例（実際の改行の位置は異なる）:
{
  "status": "submitted",
  "answers": [
    { "id": "db", "question": "どの DB を使いますか？", "type": "single",
      "selected": ["PostgreSQL"], "other": null },
    { "id": "features", "question": "必要な機能は？", "type": "multiple",
      "selected": ["全文検索"], "other": "CSV 出力" },
    { "id": "q3", "question": "ほかに制約はありますか？", "type": "text", "text": "特になし" }
  ]
}
answers は質問票の順。selected は選ばれた label の配列で、single でも配列。「その他」だけなら空。
other は「その他」に書かれた文章で、選ばれなければ null。今後フィールドが増えても無視すること。

終了コードと対処（stdout には結果の JSON だけ、案内とエラーは stderr に出る）:
  0    送信          回答に従って進める
  1    実行時エラー  stdout なし。stderr の内容をユーザーに伝える
  2    入力エラー    stdout なし。stderr に従って直し、再実行する
  3    キャンセル    {"status": "cancelled"} だけ。同じ質問票を出し直さず、どう進めるかを会話で聞く
  4    タイムアウト  {"status": "timed_out"} だけ。拒否とみなさず、推測で補わず、会話で状況を伝える
  130  中断          stdout なし。SIGINT で止められた（SIGTERM なら 143）。対処は 4 と同じ

オプション:
  -f, --file <path>  質問票の JSON ファイル。- は stdin。質問を並べる形式とは併用不可
  --timeout <時間>   起動からの制限時間。25m、90s、1h30m のように単位を付ける。既定は無制限
  --port <番号>      ポートを固定する。環境変数 QRY_PORT より優先。既定は空いているポート
                     どちらもポート転送のためにユーザーが設定するもので、呼び出し元は通常指定しない
  --host <アドレス>  待ち受ける IP アドレス。環境変数 QRY_HOST より優先。既定は 127.0.0.1
                     コンテナや VM の外から開くためにユーザーが設定するもので、呼び出し元は通常
                     指定しない。0.0.0.0 などにすると、ほかのマシンからも回答できることがある
  --no-open          ブラウザを自動で開かない。URL は常に stderr に出る
  -h, --help         このヘルプを出す
  --version          版を出す
「-」で始まる質問は、-- の後に書く。
`
