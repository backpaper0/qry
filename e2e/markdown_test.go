package e2e

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

const gfmSample = "~~廃案~~ と [資料](https://example.com/doc) と https://example.com/auto\n\n" +
	"| 案 | 費用 |\n|---|---:|\n| fail-open | 100 |\n\n" +
	"- [x] 調査\n- [ ] 実装\n\n" +
	"```go\nif a < b {\n\treturn\n}\n```\n"

func TestMarkdownIsFormatted(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]command{
		"簡易形式の質問文":         {Args: []string{gfmSample}},
		"構造化形式の質問文":        {Args: []string{"-f", "-"}, Stdin: toJSON(t, map[string]any{"questions": []any{textQuestion(gfmSample)}})},
		"質問票の description": {Args: []string{"-f", "-"}, Stdin: toJSON(t, map[string]any{"description": gfmSample, "questions": []any{textQuestion("名前は？")}})},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			page := openPage(t, start(t, c).url())

			page.find("link", "資料")
			page.find("link", "https://example.com/auto")
			page.find("columnheader", "案")
			page.find("cell", "fail-open")
			page.find("image", "完了")
			page.find("image", "未完了")
			if got := eval[string](page, "document.querySelector('del').innerText"); got != "廃案" {
				t.Errorf("取り消し線 = %q", got)
			}
			if got, want := eval[string](page, "document.querySelector('pre').innerText"), "if a < b {\n\treturn\n}\n"; got != want {
				t.Errorf("コードブロック = %q, want %q", got, want)
			}
			// 表の配置は、style 属性を使えない CSP の下でも効く。
			if got := eval[string](page, "getComputedStyle(document.querySelectorAll('td')[1]).textAlign"); got != "right" && got != "-webkit-right" {
				t.Errorf("右寄せの列の配置 = %q", got)
			}
		})
	}
}

// 選択肢の質問で、質問文のタスクリストが回答に混ざらないことを確かめる。
func TestTaskListInQuestionIsNotAnAnswer(t *testing.T) {
	t.Parallel()
	const question = "次はどれ？\n\n- [x] 調査\n"
	qry := startJSON(t, toJSON(t, map[string]any{"questions": []any{
		map[string]any{"type": "multiple", "question": question, "options": []string{"実装", "試験"}},
	}}))

	page := openPage(t, qry.url())
	page.click("checkbox", "試験")
	page.click("button", "送信")

	assertSubmitted(t, qry.wait(), `{
  "status": "submitted",
  "answers": [
    {
      "id": "q1",
      "question": "次はどれ？\n\n- [x] 調査\n",
      "type": "multiple",
      "selected": [
        "試験"
      ],
      "other": null
    }
  ]
}
`)
}

func TestMarkdownIsReturnedAsWritten(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "**DB** は <b>どれ</b>？ [資料](https://example.com/?a=1&b=2)")

	page := openPage(t, qry.url())
	page.fill("DB は <b>どれ</b>？ 資料", "SQLite")
	page.click("button", "送信")

	assertInOrder(t, qry.wait().Stdout, `"question": "**DB** は <b>どれ</b>？ [資料](https://example.com/?a=1&b=2)"`)
}

func TestTitleAndOptionsArePlainText(t *testing.T) {
	t.Parallel()
	page := openPage(t, startJSON(t, `{
		"title": "**題** <b>1</b>",
		"questions": [{"type": "single", "question": "どれ？", "options": [
			{"label": "**案** <b>2</b>", "description": "[説明](https://example.com) <b>3</b>"}
		]}]
	}`).url())

	page.find("heading", "**題** <b>1</b>")
	page.find("radio", "**案** <b>2</b>")
	page.waitText("[説明](https://example.com) <b>3</b>")
}

// 無効にすべき Markdown と、代わりに見えるべき文字。
var hostileMarkdown = []struct{ name, markdown, visible string }{
	{"javascript", "[押す](javascript:alert(1))", "押す"},
	{"大文字と小文字", "[押す](JaVaScRiPt:alert(1))", "押す"},
	{"数値参照", "[押す](&#106;avascript&#58;alert(1))", "押す"},
	{"16 進の参照", "[押す](&#x6A;avascript:alert(1))", "押す"},
	{"名前の参照", "[押す](javascript&colon;alert(1))", "押す"},
	{"二重の参照", "[押す](javascript&amp;colon;alert(1))", "押す"},
	{"スキームの中のタブ", "[押す](java&Tab;script:alert(1))", "押す"},
	{"スキームの中の改行", "[押す](<java&#10;script:alert(1)>)", "押す"},
	{"先頭の制御文字", "[押す](<&#1;javascript:alert(1)>)", "押す"},
	{"先頭の空白", "[押す](<&#32;javascript:alert(1)>)", "押す"},
	{"バックスラッシュ", `[押す](javascript\:alert(1))`, "押す"},
	{"vbscript", "[押す](vbscript:msgbox(1))", "押す"},
	{"data", "[押す](data:text/html,<script>alert(1)</script>)", "押す"},
	{"data の画像へのリンク", "[押す](data:image/png;base64,AAAA)", "押す"},
	{"blob", "[押す](blob:https://example.com/1)", "押す"},
	{"file", "[押す](file:///etc/passwd)", "押す"},
	{"ftp", "[押す](ftp://example.com/)", "押す"},
	{"独自のスキーム", "[押す](vscode://file/etc/passwd)", "押す"},
	{"相対 URL", "[押す](/api/submit)", "押す"},
	{"スキームのない URL", "[押す](//example.com/)", "押す"},
	{"ページ内", "[押す](#question-1-text)", "押す"},
	{"空の URL", "[押す]()", "押す"},
	{"参照リンク", "[押す][x]\n\n[x]: JAVASCRIPT:alert(1)", "押す"},
	{"参照リンクの省略形", "[押す]\n\n[押す]: java&#115;cript:alert(1) \"題\"", "押す"},
	{"自動リンクの javascript", "<javascript:alert(1)>", "javascript:alert(1)"},
	{"自動リンクの data", "<DATA:text/html,x>", "DATA:text/html,x"},
	{"URL の自動リンクの ftp", "ftp://example.com/a", "ftp://example.com/a"},
	{"data の画像", "![図](data:image/png;base64,iVBORw0KGgo=)", "図"},
	{"javascript の画像", "![図](javascript:alert(1))", "図"},
	{"ローカルの画像", "![図](./a.png)", "図"},
	{"参照の画像", "![図][x]\n\n[x]: DATA:image/svg+xml,<svg/onload=alert(1)>", "図"},
	{"代替テキストの中のリンク", "![[図](https://example.com)](data:image/png;base64,AAAA)", "図"},
	{"script", "<script>alert(1)</script>", "<script>alert(1)</script>"},
	{"文中の script", "前 <script>alert(1)</script> 後", "前 <script>alert(1)</script> 後"},
	{"イベント属性", "<img src=x onerror=alert(1)>", "<img src=x onerror=alert(1)>"},
	{"文中のイベント属性", "前 <b onclick=\"alert(1)\">太字</b> 後", "前 <b onclick=\"alert(1)\">太字</b> 後"},
	{"HTML のリンク", "<a href=\"javascript:alert(1)\">押す</a>", "<a href=\"javascript:alert(1)\">押す</a>"},
	{"閉じていないタグ", "<iframe src=\"javascript:alert(1)\"", "<iframe src=\"javascript:alert(1)\""},
	{"HTML のブロック", "<div>\n  **強調** &amp;\n</div>", "<div>\n  **強調** &amp;\n</div>"},
	{"コメント", "<!-- 注意\n<img src=x onerror=alert(1)>\n-->", "<!-- 注意\n<img src=x onerror=alert(1)>\n-->"},
	{"欄を閉じるタグ", "</div></section></form><script>alert(1)</script>", "</div></section></form><script>alert(1)</script>"},
	{"属性の構文", "# 見出し {onclick=alert(1)}", "見出し {onclick=alert(1)}"},
	{"表の中の HTML", "| a |\n|---|\n| <img src=x onerror=alert(1)> |", "<img src=x onerror=alert(1)>"},
	{"コードブロックの言語名", "```\"onclick=alert(1)\n中身\n```", "中身"},
}

func TestHostileMarkdownIsNeutralized(t *testing.T) {
	t.Parallel()
	var questions []any
	for _, h := range hostileMarkdown {
		questions = append(questions, textQuestion(h.markdown))
	}
	// 1 つの画面に並べ、入力欄の直前に出る質問文を順に調べる。
	page := openPage(t, startJSON(t, toJSON(t, map[string]any{"questions": questions})).url())
	page.find("button", "送信")
	type rendered struct {
		Text    string
		Active  []string
		OnEvent []string
	}
	got := eval[[]rendered](page, `[...document.querySelectorAll("textarea")].map((field) => {
		const text = document.getElementById(field.getAttribute("aria-labelledby"));
		const all = [...text.querySelectorAll("*")];
		return {
			Text: text.innerText,
			Active: all.filter((e) => e.matches("a, img, script, iframe, svg, form, input, [href], [src]")).map((e) => e.outerHTML),
			OnEvent: all.flatMap((e) => e.getAttributeNames()).filter((name) => name.startsWith("on")),
		};
	})`)
	if len(got) != len(hostileMarkdown) {
		t.Fatalf("質問の数 = %d, want %d", len(got), len(hostileMarkdown))
	}
	for i, h := range hostileMarkdown {
		t.Run(h.name, func(t *testing.T) {
			if len(got[i].Active) > 0 || len(got[i].OnEvent) > 0 {
				t.Errorf("%s が有効になっている: %q %q", h.markdown, got[i].Active, got[i].OnEvent)
			}
			if !strings.Contains(got[i].Text, h.visible) {
				t.Errorf("%s の表示 = %q, want %q", h.markdown, got[i].Text, h.visible)
			}
		})
	}
}

// 有効なリンクの URL と題名から、属性を差し込めないことを確かめる。
func TestAllowedLinksCannotInjectAttributes(t *testing.T) {
	t.Parallel()
	page := openPage(t, startQuestions(t, strings.Join([]string{
		`[a](https://example.com/"onclick="alert(1) "題\" onclick=\"alert(1)")`,
		`[b](<https://example.com/&quot; onclick=&quot;alert(1)>)`,
		`<https://example.com/"onclick="alert(1)>`,
		`https://example.com/"onclick="alert(1)`,
		`![c](https://qry.invalid/"onerror="alert(1) "題\" onerror=\"alert(1)")`,
		`![" onerror="alert(1)](https://qry.invalid/a.png)`,
	}, "\n\n")).url())

	page.find("button", "送信")
	got := eval[[]string](page, `[...document.querySelectorAll("a, img")].flatMap((e) => e.getAttributeNames()).filter((name) => name.startsWith("on"))`)
	if len(got) > 0 {
		t.Errorf("イベント属性が付いている: %q", got)
	}
	if got := eval[int](page, `document.querySelectorAll("a, img").length`); got == 0 {
		t.Error("リンクも画像も出ていない")
	}
}

func TestAllowedLinks(t *testing.T) {
	t.Parallel()
	page := openPage(t, startQuestions(t, strings.Join([]string{
		"[大文字](HTTPS://example.com/A)",
		"[参照][x]",
		"[メール](mailto:a@example.com)",
		"<b@example.com>",
		"c@example.com",
		"www.example.com",
		"<http://localhost:8080/>",
		"[日本語](https://example.com/資料?a=1&b=2)",
		"\n[x]: http://example.com/x",
	}, "\n\n")).url())

	page.find("link", "日本語")
	got := eval[[]string](page, "[...document.links].map((a) => a.textContent + ' ' + a.href)")
	want := []string{
		"大文字 https://example.com/A",
		"参照 http://example.com/x",
		"メール mailto:a@example.com",
		"b@example.com mailto:b@example.com",
		"c@example.com mailto:c@example.com",
		"www.example.com http://www.example.com/",
		"http://localhost:8080/ http://localhost:8080/",
		"日本語 https://example.com/%E8%B3%87%E6%96%99?a=1&b=2",
	}
	if !slices.Equal(got, want) {
		t.Errorf("リンク = %q\nwant %q", got, want)
	}
}

func TestLinksOpenInNewTabAndImagesAreShown(t *testing.T) {
	t.Parallel()
	type visit struct{ path, referer string }
	visits := make(chan visit, 10)
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewGray(image.Rect(0, 0, 3000, 2))); err != nil {
		t.Fatal(err)
	}
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/a.png":
			w.Header().Set("Content-Type", "image/png")
			w.Write(picture.Bytes())
		case "/favicon.ico":
			http.NotFound(w, r)
		default:
			visits <- visit{r.URL.Path, r.Referer()}
		}
	}))
	t.Cleanup(site.Close)
	question := fmt.Sprintf("![図](%s/a.png)\n\n[資料](%[1]s/link)\n\n<%[1]s/auto>", site.URL)
	qry := startQuestions(t, question)

	page := openPage(t, qry.url())
	page.setWidth(360)
	page.find("image", "図")
	eventually(t, "画像が読み込まれる", func() bool {
		return eval[int](page, "document.images[0].naturalWidth") == 3000
	})
	assertFitsWidth(t, page, 360)
	for name, path := range map[string]string{"資料": "/link", site.URL + "/auto": "/auto"} {
		// 新しいタブが前に出ると元のタブは操作できないので、リンクごとに開き直す。
		page := openPage(t, qry.url())
		page.click("link", name)
		select {
		case got := <-visits:
			if got != (visit{path, ""}) {
				t.Errorf("開いたページ = %+v, want %s（Referer なし）", got, path)
			}
		case <-time.After(waitLimit):
			t.Fatalf("リンク %s が開かない", name)
		}
		if got := eval[string](page, "location.href"); got != qry.url() {
			t.Errorf("質問票のタブが %s に移動した", got)
		}
	}
}

func TestWideCodeAndTablesScrollInsideThemselves(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("long", 40)
	markdown := "```\n" + long + " " + long + "\n```\n\n" +
		"| " + long + " | b |\n|---|---|\n| " + long + " | " + long + " |\n\n" +
		"`" + long + "`\n\nhttps://example.com/" + long + "\n\n> - " + long + "\n\n<div>" + long + "</div>"
	page := openPage(t, startJSON(t, toJSON(t, map[string]any{
		"description": markdown,
		"questions":   []any{textQuestion(markdown)},
	})).url())

	page.setWidth(360)
	page.find("button", "送信")
	assertFitsWidth(t, page, 360)
	// 画面からはみ出した部分は、コードと表の中だけで横スクロールして読める。
	got := eval[[]string](page, `[...document.querySelectorAll("main *")]
		.filter((e) => e.scrollWidth > e.clientWidth && getComputedStyle(e).overflowX === "auto" && e.tagName !== "TEXTAREA")
		.map((e) => e.querySelector("table") ? "表" : e.querySelector("code") ? "コード" : e.outerHTML)`)
	if want := []string{"コード", "表", "コード", "表"}; !slices.Equal(got, want) {
		t.Errorf("横スクロールする部分 = %q, want %q", got, want)
	}
}

func assertFitsWidth(t *testing.T, page *page, width int) {
	t.Helper()
	if got := eval[int](page, "document.documentElement.scrollWidth"); got > width {
		t.Errorf("幅 %dpx の画面の内容の幅 = %dpx", width, got)
	}
}
