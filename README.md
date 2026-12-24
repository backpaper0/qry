# qry

Pronounced "cry".

**Questions in, answers out.**

A lightweight, browser-based question interface for coding agents.

qry は、コーディングエージェントの質問をブラウザに表示し、回答をエージェントに返す CLI です。質問や選択肢が多いとき、表やコードを見ながら判断したいとき、まとまった文章で答えたいときに、ターミナルの会話より落ち着いて答えられます。

![qry の画面。検索方式の比較表の下に、単一選択、複数選択、自由記述の質問が並んでいる](docs/images/questionnaire.png)

## 導入

macOS と Linux（どちらも amd64 / arm64）で動きます。Windows では WSL の中で Linux 版を使ってください。次のどれか 1 つの方法で入れます。

### mise

```sh
mise use -g github:backpaper0/qry
```

mise は既定で、公開から 24 時間たっていない版を選びません。すぐに使いたいときは `github:backpaper0/qry@0.1.0` のように版を指定してください。

### curl

`/usr/local/bin` に入れる例です。

```sh
os=$(uname -s | tr '[:upper:]' '[:lower:]')
arch=$(uname -m | sed -e 's/x86_64/amd64/' -e 's/aarch64/arm64/')
sudo mkdir -p /usr/local/bin
curl -fsSL "https://github.com/backpaper0/qry/releases/latest/download/qry_${os}_${arch}.tar.gz" | sudo tar -xzo -C /usr/local/bin qry
```

### go install

Go 1.26 以上が必要です。`$(go env GOPATH)/bin`（`GOBIN` を設定していればそこ）に入るので、`PATH` に含めてください。

```sh
go install github.com/backpaper0/qry@latest
```

## 試す

自由記述の質問は、引数に並べるだけで出せます。

```sh
qry "この機能で解決したいことは何ですか？" "対象外にすることはありますか？"
```

ブラウザで回答して送信すると、結果の JSON が stdout に出ます。

選択肢や Markdown を使う質問は JSON で渡します。

```sh
qry -f - <<'JSON'
{
  "title": "検索機能の設計",
  "questions": [
    {
      "type": "single",
      "question": "どの DB を使いますか？",
      "options": [
        { "label": "PostgreSQL", "description": "本番と同じ構成", "recommended": true },
        "SQLite"
      ]
    }
  ]
}
JSON
```

JSON の書き方、結果の形式、終了コード、オプションは `qry --help` で確かめられます。

## エージェントから使う

### Claude Code

使いどきと結果の扱い方を伝える skill を、プラグインとして配布しています。qry 本体は含まれないので、上の方法で先に入れてください。Claude Code の中で次の 2 つを順に実行します。

```text
/plugin marketplace add backpaper0/qry
/plugin install qry@qry
```

質問が多いときなどに、Claude が自分で qry を使うようになります。`/qry:qry` で明示的に呼び出すこともできます。

### そのほかのエージェント

プロジェクトの `AGENTS.md` に、次のように書いてください。Claude Code でプラグインを使わないときは、同じ内容を `CLAUDE.md` に書きます。

```markdown
## ユーザーへの質問

次のどれかに当てはまるときは、`qry` コマンドで質問する。

- 質問が 5 問以上、または選択肢が 5 個以上ある
- 質問にコードブロック、表、長文の Markdown が必要
- まとまった文章で答えてほしい
- ユーザーが qry やブラウザでの回答を求めた

それ以外の短い確認と、無人実行（CI など）では使わない。

使う前に `qry --help` を読み、書き方と結果の扱い方はそれに従う。バックグラウンドで起動し、stderr に出る URL をユーザーに伝え、ポーリングせずに終了を待つ。
```

## リモート環境で使う

qry は、動いているマシンの `127.0.0.1` だけで待ち受けます。SSH の接続先などで動かすときは、手元のマシンにポートを転送してください。

1. リモートで、エージェントを起動する前にポートを固定します。シェルの設定ファイルに書いておくと、毎回の指定が要りません。

   ```sh
   export QRY_PORT=54321
   ```

2. 手元のマシンから、ポートを転送して接続します。

   ```sh
   ssh -L 54321:127.0.0.1:54321 <接続先>
   ```

3. エージェントが質問を出したら、手元のブラウザで `http://127.0.0.1:54321/` を開きます。

- 1 回だけ固定するときは、`QRY_PORT` の代わりに `--port 54321` を付けます。
- 固定したポートで同時に動かせる qry は 1 つだけです。使用中なら、2 つ目はエラーで終わります。
- リモートでブラウザを開こうとするのを止めるには `--no-open` を付けます。URL は常に stderr に出ます。
- コンテナで動かすときは、VS Code の Dev Containers の `forwardPorts` のように、コンテナの中の `127.0.0.1` に届く転送を使ってください。`docker run -p` だけでは届きません。

## 制限事項

- **同じホストの他のユーザーは、質問を読んだり回答したりできます。** qry に認証はありません。共用のマシンでは、見られて困る内容を質問に含めないでください。
- Windows ネイティブには対応していません。WSL を使ってください。
- 質問と回答は保存されません。回答は、結果として 1 回出力するだけです。

## ライセンス

[MIT](LICENSE)
