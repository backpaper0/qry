package e2e

import (
	"os"
	"strings"
	"syscall"
	"testing"
)

func TestReloadKeepsInput(t *testing.T) {
	t.Parallel()
	qry := startJSON(t, `{"questions": [
		{"type": "text", "question": "名前は？"},
		{"type": "single", "question": "どの DB を使いますか？", "options": ["PostgreSQL", "SQLite"]},
		{"type": "multiple", "question": "必要な機能は？", "options": ["検索", "通知", "印刷"]},
		{"type": "single", "question": "いつ始めますか？", "options": ["今週", "来週"]},
		{"type": "text", "question": "ほかに制約は？"}
	]}`)
	page := openPage(t, qry.url())
	page.fill("名前は？", "うらがみ\n  <b>\"太一\"</b>")
	page.click("radio", "SQLite")
	page.click("checkbox", "通知")
	page.click("checkbox", "印刷")
	page.within("group", "必要な機能は？").fill("その他の内容", "CSV 出力")
	// 「その他」に書いてから、選択肢に選び直す。
	start := page.within("radiogroup", "いつ始めますか？")
	start.fill("その他の内容", "来月")
	start.click("radio", "今週")

	page.reload()

	page.find("button", "未回答の質問 5 へ移動")
	for _, name := range []string{"未回答の質問 1 へ移動", "未回答の質問 2 へ移動", "未回答の質問 3 へ移動", "未回答の質問 4 へ移動"} {
		if page.has("button", name) {
			t.Errorf("復元した質問に「%s」が出ている", name)
		}
	}
	// 選んでいない「その他」に書いた内容も残っている。
	page.within("radiogroup", "いつ始めますか？").click("radio", "その他")
	page.fill("ほかに制約は？", "なし")
	page.click("button", "送信")

	assertSubmitted(t, qry.wait(), `{
  "status": "submitted",
  "answers": [
    {
      "id": "q1",
      "question": "名前は？",
      "type": "text",
      "text": "うらがみ\n  <b>\"太一\"</b>"
    },
    {
      "id": "q2",
      "question": "どの DB を使いますか？",
      "type": "single",
      "selected": [
        "SQLite"
      ],
      "other": null
    },
    {
      "id": "q3",
      "question": "必要な機能は？",
      "type": "multiple",
      "selected": [
        "通知",
        "印刷"
      ],
      "other": "CSV 出力"
    },
    {
      "id": "q4",
      "question": "いつ始めますか？",
      "type": "single",
      "selected": [],
      "other": "来月"
    },
    {
      "id": "q5",
      "question": "ほかに制約は？",
      "type": "text",
      "text": "なし"
    }
  ]
}
`)
}

func TestOtherSessionOnSamePortDoesNotGetInput(t *testing.T) {
	t.Parallel()
	c := command{Args: []string{"--port", freePort(t), "名前は？"}}
	first := start(t, c)
	page := openPage(t, first.url())
	page.fill("名前は？", "前のセッションの内容")
	assertStored(t, page, "前のセッションの内容", true)
	first.signal(syscall.SIGTERM)
	first.wait()

	second := start(t, c)
	second.url()
	page.reload()

	page.waitText("未回答")
	if got := eval[string](page, `document.querySelector("textarea").value`); got != "" {
		t.Errorf("前のセッションの内容が入力欄に出ている: %q", got)
	}
	assertStored(t, page, "前のセッションの内容", false)
	page.fill("名前は？", "新しい内容")
	page.click("button", "送信")
	if got := second.wait(); !strings.Contains(got.Stdout, `"text": "新しい内容"`) {
		t.Errorf("stdout に新しい内容だけが入っていない: %s", got.Stdout)
	}
}

func TestInputIsForgottenAndTabClosesFreelyAfterFinishing(t *testing.T) {
	t.Parallel()
	for name, finish := range map[string]func(*page){
		"送信": func(p *page) { p.click("button", "送信") },
		"キャンセル": func(p *page) {
			p.click("button", "キャンセル")
			p.click("button", "キャンセルする")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			page := openPage(t, startQuestions(t, "名前は？").url())
			page.fill("名前は？", "うらがみ")
			assertStored(t, page, "うらがみ", true)

			finish(page)
			page.waitText("このタブを閉じて、ターミナルに戻ってください。")

			assertStored(t, page, "うらがみ", false)
			if page.confirmsLeaving() {
				t.Error("終わった後に離脱の確認が出た")
			}
		})
	}
}

// assertStored は、text がタブの sessionStorage に残っているかを確かめる。
//
// 保存先を直接見るのは、消えたことが画面には現れないため。セッションが終わると同じ ID の画面は二度と
// 開けず、別のセッションの画面は、消さずに残していても復元しない。
func assertStored(t *testing.T, p *page, text string, want bool) {
	t.Helper()
	stored := eval[string](p, "JSON.stringify(Object.values(sessionStorage))")
	if got := strings.Contains(stored, text); got != want {
		t.Errorf("sessionStorage に %q がある = %v, want %v: %s", text, got, want, stored)
	}
}

func TestClosingTabWithInputAsksForConfirmation(t *testing.T) {
	t.Parallel()
	const form = `{"questions": [
		{"type": "text", "question": "名前は？"},
		{"type": "single", "question": "どの DB を使いますか？", "options": ["PostgreSQL"]}
	]}`
	for name, tt := range map[string]struct {
		input func(*page)
		want  bool
	}{
		"未入力": {func(*page) {}, false},
		"文章":  {func(p *page) { p.fill("名前は？", "書きかけ") }, true},
		"選択":  {func(p *page) { p.click("radio", "PostgreSQL") }, true},
		"再読み込みで復元した内容": {func(p *page) {
			p.fill("名前は？", "書きかけ")
			p.reload()
			p.click("textbox", "名前は？")
		}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			page := openPage(t, startJSON(t, form).url())
			page.click("textbox", "名前は？")
			tt.input(page)
			if got := page.confirmsLeaving(); got != tt.want {
				t.Errorf("離脱の確認が出た = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestClosingEndedTabWithInputAsksForConfirmation(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		end    func(*testing.T, *process)
		reason string
	}{
		"中断": {func(_ *testing.T, qry *process) { qry.signal(os.Interrupt) }, endedByInterruption},
		"別のタブで送信": {func(t *testing.T, qry *process) {
			other := openPage(t, qry.url())
			other.fill("名前は？", "うらがみ")
			other.click("button", "送信")
		}, endedBySubmit},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			qry := startQuestions(t, "名前は？")
			written, empty := openPage(t, qry.url()), openPage(t, qry.url())
			written.click("textbox", "名前は？")
			written.fill("名前は？", "書きかけ")
			empty.click("textbox", "名前は？")

			tt.end(t, qry)

			written.waitText(tt.reason)
			if !written.confirmsLeaving() {
				t.Error("入力が残っているのに、離脱の確認が出ない")
			}
			empty.waitText(tt.reason)
			if empty.confirmsLeaving() {
				t.Error("入力がないのに、離脱の確認が出た")
			}
		})
	}
}
