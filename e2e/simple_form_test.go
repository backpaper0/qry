package e2e

import (
	"net"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp/kb"
)

func TestSubmitReturnsAnswersAsJSON(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？", "好きな言語は？")

	page := openPage(t, qry.url())
	page.fill("名前は？", "うらがみ")
	page.fill("好きな言語は？", "Go")
	page.click("button", "送信")

	got := qry.wait()
	if got.ExitCode != 0 {
		t.Errorf("終了コード = %d, want 0", got.ExitCode)
	}
	want := `{
  "status": "submitted",
  "answers": [
    {
      "id": "q1",
      "question": "名前は？",
      "type": "text",
      "text": "うらがみ"
    },
    {
      "id": "q2",
      "question": "好きな言語は？",
      "type": "text",
      "text": "Go"
    }
  ]
}
`
	if got.Stdout != want {
		t.Errorf("stdout = %s\nwant %s", got.Stdout, want)
	}
}

func TestAnswerTextIsReturnedAsWritten(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "<型> & 名前は？")

	page := openPage(t, qry.url())
	page.fill("<型> & 名前は？", "  1 行目 <b> & \"引用\" \\n\r\n\r\n3 行目\t🍣\n ")
	page.click("button", "送信")

	got := qry.wait()
	for _, want := range []string{
		`"question": "<型> & 名前は？"`,
		`"text": "  1 行目 <b> & \"引用\" \\n\n\n3 行目\t🍣\n "`,
	} {
		if !strings.Contains(got.Stdout, want) {
			t.Errorf("stdout に %s がない:\n%s", want, got.Stdout)
		}
	}
}

// U+2028 と U+2029 も、ほかの文字と同じようにそのまま返す。文中の「\u2028」という文字の並びは変えない。
func TestLineSeparatorsAreReturnedAsWritten(t *testing.T) {
	t.Parallel()
	const separators = "a\u2028b\u2029c \\u2028 \\\u2029 \\\\u2029"
	qry := startQuestions(t, "名前は？ "+separators)

	page := openPage(t, qry.url())
	// 質問文は Markdown として表示が変わるので、ラベルで探さず Tab キーで入力欄に移る。
	page.press(kb.Tab)
	page.typeText(separators)
	page.click("button", "送信")

	got := qry.wait()
	// JSON では「\」が「\\」になるだけ。
	const want = "a\u2028b\u2029c \\\\u2028 \\\\\u2029 \\\\\\\\u2029"
	for _, field := range []string{`"question": "名前は？ ` + want + `"`, `"text": "` + want + `"`} {
		if !strings.Contains(got.Stdout, field) {
			t.Errorf("stdout に %q がない:\n%q", field, got.Stdout)
		}
	}
}

func TestUnansweredQuestionsAreNotSubmitted(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？", "所属は？")

	page := openPage(t, qry.url())
	page.fill("名前は？", "うらがみ")
	page.fill("所属は？", " \n　\t\n")
	page.click("button", "送信")
	page.fill("所属は？", "開発部")
	page.click("button", "送信")

	got := qry.wait()
	if got.ExitCode != 0 || !strings.Contains(got.Stdout, "開発部") {
		t.Errorf("空白だけの回答が送信された: %+v", got)
	}
}

func TestSubmittedPageShowsOnlyCompletionMessage(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")

	page := openPage(t, qry.url())
	page.fill("名前は？", "うらがみ")
	page.click("button", "送信")

	want := "送信しました。このタブを閉じて、ターミナルに戻ってください。"
	page.waitText(want)
	assertOnlyText(t, page, want)
}

// assertOnlyText は、画面に want だけが見えていることを確かめる。
func assertOnlyText(t *testing.T, p *page, want string) {
	t.Helper()
	if got := strings.TrimSpace(p.text()); got != want {
		t.Errorf("画面 = %q, want %q", got, want)
	}
}

// ブラウザは、使うかもしれない接続を先に開いておくことがある。
func TestSubmitExitsImmediatelyDespiteIdleConnection(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")
	conn, err := net.Dial("tcp", host(t, qry.url()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	page := openPage(t, qry.url())
	page.fill("名前は？", "うらがみ")
	page.click("button", "送信")

	submitted := time.Now()
	qry.wait()
	if elapsed := time.Since(submitted); elapsed > 3*time.Second {
		t.Errorf("送信から終了まで %v かかった", elapsed)
	}
}

func TestQuestionNumbers(t *testing.T) {
	t.Parallel()
	t.Run("複数の質問は番号と総数を添えて縦に並ぶ", func(t *testing.T) {
		t.Parallel()
		page := openPage(t, startQuestions(t, "名前は？", "所属は？").url())

		assertInOrder(t, page.text(), "質問 1 / 2", "名前は？", "質問 2 / 2", "所属は？")
	})
	t.Run("質問が 1 件なら番号を出さない", func(t *testing.T) {
		t.Parallel()
		page := openPage(t, startQuestions(t, "名前は？").url())

		page.waitText("名前は？")
		if text := page.text(); strings.Contains(text, "質問 1") {
			t.Errorf("番号が出ている:\n%s", text)
		}
	})
}

func TestHTMLInQuestionIsShownAsText(t *testing.T) {
	t.Parallel()
	question := `<img src=x onerror="document.title='実行された'"><script>document.title='実行された'</script>`
	page := openPage(t, startQuestions(t, question).url())

	page.waitText(question)
	if got := eval[string](page, "document.title"); got != "qry の質問票" {
		t.Errorf("タブ名 = %q, want %q", got, "qry の質問票")
	}
}

func TestPageFollowsOSColorScheme(t *testing.T) {
	t.Parallel()
	page := openPage(t, startQuestions(t, "名前は？").url())

	const background = "getComputedStyle(document.body).backgroundColor"
	page.setColorScheme("light")
	light := eval[string](page, background)
	page.setColorScheme("dark")
	if dark := eval[string](page, background); dark == light {
		t.Errorf("背景色が OS の配色で変わらない: %s", dark)
	}
}

func TestNarrowPageDoesNotScrollHorizontally(t *testing.T) {
	t.Parallel()
	page := openPage(t, startQuestions(t, "https://example.com/"+strings.Repeat("long", 40), "所属は？").url())

	page.setWidth(360)
	if got := eval[int](page, "document.documentElement.scrollWidth"); got > 360 {
		t.Errorf("幅 360px の画面の内容の幅 = %dpx", got)
	}
}

func host(t *testing.T, rawURL string) string {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	return u.Host
}
