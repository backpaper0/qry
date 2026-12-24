package e2e

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

const cancelledJSON = "{\n  \"status\": \"cancelled\"\n}\n"

func TestCancelWithoutInputEndsWithoutConfirmation(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")

	page := openPage(t, qry.url())
	page.click("button", "キャンセル")

	want := "キャンセルしました。このタブを閉じて、ターミナルに戻ってください。"
	page.waitText(want)
	if got := strings.TrimSpace(page.text()); got != want {
		t.Errorf("画面 = %q, want %q", got, want)
	}
	assertCancelled(t, qry.wait())
}

func assertCancelled(t *testing.T, got result) {
	t.Helper()
	if got.ExitCode != 3 {
		t.Errorf("終了コード = %d, want 3", got.ExitCode)
	}
	if got.Stdout != cancelledJSON {
		t.Errorf("stdout = %q, want %q", got.Stdout, cancelledJSON)
	}
}

const cancelConfirmation = "回答せずに終了しますか？ 入力した内容は破棄されます。"

func TestCancelWithInputAsksForConfirmation(t *testing.T) {
	t.Parallel()
	const form = `{"questions": [
		{"type": "single", "question": "どの DB を使いますか？", "options": ["PostgreSQL"]},
		{"type": "multiple", "question": "必要な機能は？", "options": ["検索"], "other": false},
		{"type": "text", "question": "ほかに制約は？"}
	]}`
	for name, input := range map[string]func(*page){
		"自由記述": func(p *page) { p.fill("ほかに制約は？", "書きかけ") },
		"単一選択": func(p *page) { p.click("radio", "PostgreSQL") },
		"複数選択": func(p *page) { p.click("checkbox", "検索") },
		"その他の内容だけ": func(p *page) {
			p.fill("その他の内容", "書きかけ")
			p.click("radio", "PostgreSQL")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			qry := startJSON(t, form)

			page := openPage(t, qry.url())
			input(page)
			page.click("button", "キャンセル")
			page.find("dialog", cancelConfirmation)
			page.click("button", "キャンセルする")

			page.waitText("キャンセルしました。このタブを閉じて、ターミナルに戻ってください。")
			assertCancelled(t, qry.wait())
		})
	}
}

func TestCancelConfirmationReturnsToAnswers(t *testing.T) {
	t.Parallel()
	for name, back := range map[string]func(*page){
		"Esc": func(p *page) { p.do(chromedp.KeyEvent(kb.Escape)) },
		// 初期フォーカスが「回答に戻る」にある。
		"Enter":      func(p *page) { p.do(chromedp.KeyEvent(kb.Enter)) },
		"「回答に戻る」を押す": func(p *page) { p.click("button", "回答に戻る") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			qry := startQuestions(t, "名前は？")

			page := openPage(t, qry.url())
			page.fill("名前は？", "うらがみ")
			page.click("button", "キャンセル")
			page.find("dialog", cancelConfirmation)
			back(page)
			eventually(t, "確認が閉じる", func() bool { return !page.has("dialog", cancelConfirmation) })

			page.click("button", "送信")
			if got := qry.wait(); got.ExitCode != 0 || !strings.Contains(got.Stdout, "うらがみ") {
				t.Errorf("回答に戻って送信した結果 = %+v", got)
			}
		})
	}
}

// 2 つのタブで、送信とキャンセルをほぼ同時に行う。
func TestOnlyFirstOfSubmitAndCancelTakesEffect(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")
	submitting := openPage(t, qry.url())
	submitting.fill("名前は？", "うらがみ")
	submitting.find("button", "送信")
	cancelling := openPage(t, qry.url())
	cancelling.find("button", "キャンセル")

	at := time.Now().Add(500 * time.Millisecond).UnixMilli()
	pressAt := func(p *page, name string) {
		eval[bool](p, fmt.Sprintf(`setTimeout(() => {
			[...document.querySelectorAll("button")].find((b) => b.textContent === %q).click();
		}, %d - Date.now()) > 0`, name, at))
	}
	pressAt(submitting, "送信")
	pressAt(cancelling, "キャンセル")

	got := qry.wait()
	winner, loser, message := submitting, cancelling, "送信しました。"
	if got.ExitCode == 3 {
		winner, loser, message = cancelling, submitting, "キャンセルしました。"
		assertCancelled(t, got)
	} else {
		assertSubmitted(t, got, `{
  "status": "submitted",
  "answers": [
    {
      "id": "q1",
      "question": "名前は？",
      "type": "text",
      "text": "うらがみ"
    }
  ]
}
`)
	}
	winner.waitText(message)
	if text := loser.text(); strings.Contains(text, "しました。") {
		t.Errorf("受け付けられなかったタブに完了と出ている:\n%s", text)
	}
}

// バーにキャンセルボタンが加わっても、狭い画面で未回答の番号が押しつぶされない。
func TestNarrowBarShowsAllUnansweredNumbers(t *testing.T) {
	t.Parallel()
	page := openPage(t, startQuestions(t, "質問A", "質問B", "質問C", "質問D", "質問E", "質問F").url())
	page.setWidth(360)
	page.find("button", "キャンセル")

	hidden := eval[[]string](page, `[...document.querySelectorAll("button")].filter((button) => {
		const { left, right, top, bottom } = button.getBoundingClientRect();
		return [top + 1, bottom - 1].some((y) => !button.contains(document.elementFromPoint((left + right) / 2, y)));
	}).filter((button) => button.closest("dialog") === null).map((button) => button.textContent)`)
	if len(hidden) > 0 {
		t.Errorf("隠れて押せないボタンがある: %q", hidden)
	}
}
