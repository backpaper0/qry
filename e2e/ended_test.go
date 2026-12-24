package e2e

import (
	"errors"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

const (
	endedBySubmit = "このセッションは終了しました。別のタブで送信済みです。"
	endedByCancel = "このセッションは終了しました。別のタブでキャンセルされました。"
)

func TestOtherTabShowsThatSessionWasEnded(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		end      func(*page)
		want     string
		exitCode int
	}{
		"送信": {
			end: func(p *page) {
				p.fill("名前は？", "うらがみ")
				p.click("button", "送信")
			},
			want:     endedBySubmit,
			exitCode: 0,
		},
		"キャンセル": {
			end:      func(p *page) { p.click("button", "キャンセル") },
			want:     endedByCancel,
			exitCode: 3,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			qry := startQuestions(t, "名前は？")
			waiting := openPage(t, qry.url())
			waiting.fill("名前は？", "書きかけ")

			tt.end(openPage(t, qry.url()))

			waiting.find("alert", "")
			waiting.waitText(tt.want)
			if text := waiting.text(); strings.Contains(text, "コピーできます") {
				t.Errorf("回答が決まったのに、コピーを勧めている:\n%s", text)
			}
			if got := qry.wait(); got.ExitCode != tt.exitCode {
				t.Errorf("終了コード = %d, want %d", got.ExitCode, tt.exitCode)
			}
		})
	}
}

const (
	endedByInterruption = "このセッションは終了しました。qry が中断されたため、回答は送信されていません。"
	copyHint            = "入力した内容は、この画面からコピーできます。"
)

func TestInterruptionIsReportedToCallerAndTabs(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		signal   syscall.Signal
		exitCode int
	}{
		"SIGINT":  {syscall.SIGINT, 130},
		"SIGTERM": {syscall.SIGTERM, 143},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			qry := startQuestions(t, "名前は？")
			written := openPage(t, qry.url())
			written.fill("名前は？", "書きかけ")
			empty := openPage(t, qry.url())
			empty.find("textbox", "名前は？")

			qry.signal(tt.signal)

			assertInterrupted(t, qry.wait(), tt.exitCode, name)
			written.waitText(endedByInterruption)
			written.waitText(copyHint)
			empty.waitText(endedByInterruption)
			if text := empty.text(); strings.Contains(text, copyHint) {
				t.Errorf("入力がないのに、コピーを勧めている:\n%s", text)
			}
		})
	}
}

func assertInterrupted(t *testing.T, got result, exitCode int, signalName string) {
	t.Helper()
	if got.ExitCode != exitCode {
		t.Errorf("終了コード = %d, want %d", got.ExitCode, exitCode)
	}
	if got.Stdout != "" {
		t.Errorf("stdout = %q, want 空", got.Stdout)
	}
	if want := "中断されました（" + signalName + "）。回答は送信されていません。\n"; !strings.HasSuffix(got.Stderr, want) {
		t.Errorf("stderr = %q, want 末尾が %q", got.Stderr, want)
	}
}

const mixedForm = `{"questions": [
	{"type": "text", "question": "名前は？"},
	{"type": "single", "question": "どの DB を使いますか？", "options": ["PostgreSQL", "SQLite"]},
	{"type": "multiple", "question": "必要な機能は？", "options": ["検索", "通知"], "other": false}
]}`

func TestEndedTabKeepsAnswersReadOnly(t *testing.T) {
	t.Parallel()
	qry := startJSON(t, mixedForm)
	page := openPage(t, qry.url())
	page.fill("名前は？", "書きかけ")
	page.fill("その他の内容", "MySQL")
	page.click("checkbox", "検索")

	qry.signal(syscall.SIGINT)
	page.waitText(endedByInterruption)

	for _, name := range []string{"送信", "キャンセル", "未回答の質問 1 へ移動"} {
		if page.has("button", name) {
			t.Errorf("終わった後も「%s」ボタンが残っている", name)
		}
	}

	// 入力しても選び直しても変わらない。
	page.fill("名前は？", "追記")
	page.fill("その他の内容", "追記")
	page.press(kb.Enter)
	page.press(kb.Enter, chromedp.ModifierCtrl)
	page.click("radio", "SQLite")
	page.click("checkbox", "検索")
	page.click("checkbox", "通知")

	page.click("textbox", "名前は？")
	if got := eval[string](page, `(() => { document.activeElement.select(); return getSelection().toString(); })()`); got != "書きかけ" {
		t.Errorf("選択してコピーできる文章 = %q, want %q", got, "書きかけ")
	}
	got := eval[[]bool](page, `[...document.querySelectorAll("input:is([type=radio], [type=checkbox])")].map((input) => input.checked)`)
	if want := []bool{false, false, true, true, false}; !slices.Equal(got, want) {
		t.Errorf("選択 = %v, want %v", got, want)
	}
	if got := eval[string](page, `document.querySelector("input[type=text]").value`); got != "MySQL" {
		t.Errorf("その他の内容 = %q, want %q", got, "MySQL")
	}
}

func TestEndedReasonStaysAtTopWhileScrolling(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, slices.Repeat([]string{"質問"}, 12)...)
	page := openPage(t, qry.url())
	page.setWidth(360)
	eval[bool](page, `(scrollTo(0, document.body.scrollHeight), true)`)

	qry.signal(syscall.SIGTERM)
	page.waitText(endedByInterruption)

	if !page.inView("alert", "") {
		t.Error("スクロールした位置から、終わった理由が見えない")
	}
	if width := eval[int](page, "document.documentElement.scrollWidth"); width > 360 {
		t.Errorf("横にはみ出している: %d", width)
	}
}

func TestCancelConfirmationClosesWhenSessionEnds(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")
	page := openPage(t, qry.url())
	page.fill("名前は？", "書きかけ")
	page.click("button", "キャンセル")
	page.find("dialog", cancelConfirmation)

	qry.signal(syscall.SIGINT)

	page.waitText(endedByInterruption)
	if page.has("dialog", cancelConfirmation) {
		t.Error("終わった後も、キャンセルの確認が残っている")
	}
}

// qry は、開いているすべてのタブに理由を伝えてから終わる。
func TestEveryOpenTabReceivesReason(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")
	var tabs []*page
	for range 5 {
		tabs = append(tabs, openPage(t, qry.url()))
	}

	tabs[0].click("button", "キャンセル")

	qry.wait()
	tabs[0].waitText("キャンセルしました。")
	for _, tab := range tabs[1:] {
		tab.waitText(endedByCancel)
	}
}

// 画面を読み込んでいる途中でセッションが終わったタブにも、理由が伝わる。
func TestTabOpenedAsSessionEndsReceivesReason(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")
	page := openPage(t, "about:blank")
	resume := page.holdRequest("*/assets/main.js", qry.url())

	qry.signal(syscall.SIGTERM)
	// 終わり始めてからスクリプトを読み込ませる。qry はこのタブを待っているので、終わりの合図は外からは見えない。
	time.Sleep(200 * time.Millisecond)
	resume()

	page.waitText(endedByInterruption)
	assertInterrupted(t, qry.wait(), 143, "SIGTERM")
}

func TestClosingTabDoesNotEndSession(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")
	closed := openPage(t, qry.url())
	closed.fill("名前は？", "閉じたタブ")
	closed.close()

	submitAnswer(t, qry)
	if got := qry.wait(); !strings.Contains(got.Stdout, "うらがみ") {
		t.Errorf("開き直したタブの回答が返らない: %+v", got)
	}
}

// 送信と中断がほぼ同時でも、呼び出し元が受け取る結果と画面の表示は食い違わない。
func TestOnlyFirstOfSubmitAndInterruptionTakesEffect(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")
	page := openPage(t, qry.url())
	page.fill("名前は？", "うらがみ")
	page.find("button", "送信")

	eval[bool](page, `(setTimeout(() => document.querySelector("form").requestSubmit(), 50), true)`)
	time.Sleep(50 * time.Millisecond)
	// 送信が先に受け付けられ、もう終了していることもある。
	if err := qry.cmd.Process.Signal(syscall.SIGINT); err != nil && !errors.Is(err, os.ErrProcessDone) {
		t.Fatal(err)
	}

	got := qry.wait()
	if got.ExitCode == 0 {
		page.waitText("送信しました。")
		if !strings.Contains(got.Stdout, "うらがみ") || strings.Contains(got.Stderr, "中断") {
			t.Errorf("送信で終わった結果に中断が混ざっている: %+v", got)
		}
		return
	}
	assertInterrupted(t, got, 130, "SIGINT")
	page.waitText(endedByInterruption)
}
