package e2e

import (
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

const (
	reconnecting      = "qry との接続が切れました。再接続しています…"
	maybeExited       = "qry が終了した可能性があります。ターミナルを確認してください。入力した内容は、この画面からコピーできます。"
	submitUnconfirmed = "送信できたか確認できませんでした"
	cancelUnconfirmed = "キャンセルできたか確認できませんでした"
	endedUnknown      = "このセッションは終了しました。終了の理由は確認できませんでした。"
)

func (p *page) waitTextGone(text string) {
	p.t.Helper()
	eventually(p.t, "画面から「"+text+"」が消える", func() bool {
		return !strings.Contains(p.text(), text)
	})
}

func assertStillWaiting(t *testing.T, qry *process) {
	t.Helper()
	select {
	case <-qry.exited:
		t.Fatalf("回答していないのに qry が終了した: %+v", qry.wait())
	default:
	}
}

func TestAnsweringContinuesAcrossDisconnection(t *testing.T) {
	t.Parallel()
	for name, disconnect := range map[string]func(*relay){
		"切断":      (*relay).cut,
		"エラーなしの断": (*relay).stall,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			qry := startQuestions(t, "名前は？")
			relay := startRelay(t, qry.url())
			page := openPage(t, relay.url())
			page.fill("名前は？", "うら")

			disconnect(relay)
			page.find("alert", "")
			page.waitText(reconnecting)

			page.typeText("がみ")
			for _, button := range []string{"送信", "キャンセル"} {
				if !page.disabled("button", button) {
					t.Errorf("接続が切れているのに「%s」を押せる", button)
				}
			}
			page.press(kb.Enter, chromedp.ModifierCtrl)
			if text := page.text(); strings.Contains(text, submitUnconfirmed) || page.has("button", "送信中…") {
				t.Errorf("接続が切れているのに送信した:\n%s", text)
			}

			relay.resume()
			page.waitTextGone(reconnecting)
			assertStillWaiting(t, qry)
			page.click("button", "送信")
			page.waitText("送信しました。")
			if got := qry.wait(); got.ExitCode != 0 || !strings.Contains(got.Stdout, `"うらがみ"`) {
				t.Errorf("切断の前後の入力が返らない: %+v", got)
			}
		})
	}
}

// 何もしていないだけの接続を、切れたとみなさない。
func TestIdleConnectionIsNotReportedAsLost(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")
	page := openPage(t, qry.url())
	page.find("button", "送信")

	eval[bool](page, `(new MutationObserver(() => { window.bannerChanged = true })
		.observe(document.querySelector('[role="alert"]'), { childList: true }), true)`)
	// 画面が切れたと判断するまでの 10 秒より長く待つ。
	time.Sleep(12 * time.Second)
	if eval[bool](page, "window.bannerChanged === true") {
		t.Errorf("つながっているのに帯が出た:\n%s", page.text())
	}
}

func TestCancelConfirmationClosesWhenConnectionIsLost(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")
	relay := startRelay(t, qry.url())
	page := openPage(t, relay.url())
	page.fill("名前は？", "書きかけ")
	page.click("button", "キャンセル")
	page.find("dialog", cancelConfirmation)

	relay.cut()
	page.waitText(reconnecting)
	if page.has("dialog", cancelConfirmation) {
		t.Error("キャンセルできないのに、確認が残っている")
	}
}

func TestLongDisconnectionSuggestsQryMayHaveExited(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")
	relay := startRelay(t, qry.url())
	page := openPageWithClock(t, relay.url())
	page.fill("名前は？", "うらがみ")
	relay.cut()
	page.waitText(reconnecting)

	page.advanceClock(25 * time.Second)
	if strings.Contains(page.text(), maybeExited) {
		t.Error("30 秒たつ前に、終了した可能性を伝えている")
	}
	page.advanceClock(5 * time.Second)
	page.waitText(maybeExited)
	page.waitText(reconnecting)

	// その後も打ち切らずに再接続する。
	page.advanceClock(time.Hour)
	relay.resume()
	page.waitTextGone(maybeExited)
	page.click("button", "送信")
	page.waitText("送信しました。")
	qry.wait()
}

func TestReconnectingToAnotherQryEndsTab(t *testing.T) {
	t.Parallel()
	port := freePort(t)
	first := start(t, command{Args: []string{"--port", port, "名前は？"}})
	page := openPage(t, first.url())
	page.fill("名前は？", "うらがみ")

	// 終わり方を伝える間もなく終わる。
	first.cmd.Process.Kill()
	first.wait()
	page.waitText(reconnecting)
	second := start(t, command{Args: []string{"--port", port, "名前は？"}})
	second.url()

	page.waitText(endedUnknown)
	if text := page.text(); strings.Contains(text, reconnecting) {
		t.Errorf("終わったのに再接続中と出ている:\n%s", text)
	}
	if page.has("button", "送信") {
		t.Error("終わったのに送信ボタンが残っている")
	}
	// 別の qry がその後どう終わっても、このタブの理由は変わらない。
	submitAnswer(t, second)
	if text := page.text(); !strings.Contains(text, endedUnknown) {
		t.Errorf("別の qry の終わり方を表示している:\n%s", text)
	}
}

// 切れたことに気づく前に送信しても、同じポートの別の qry の回答にはならない。
func TestAnswersAreNotAcceptedByAnotherQry(t *testing.T) {
	t.Parallel()
	for name, act := range map[string]func(*page){
		"送信":    func(p *page) { p.click("button", "送信") },
		"キャンセル": func(p *page) { p.click("button", "キャンセル"); p.click("button", "キャンセルする") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			first, second := startQuestions(t, "名前は？"), startQuestions(t, "名前は？")
			relay := startRelay(t, first.url())
			page := openPage(t, relay.url())
			page.fill("名前は？", "うらがみ")

			relay.stallEvents()
			relay.retarget(t, second.url())
			act(page)

			page.waitText(endedUnknown)
			assertStillWaiting(t, second)
		})
	}
}

func TestLostRequestCanBeSentAgain(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		act         func(*page)
		unconfirmed string
		completed   string
		exitCode    int
	}{
		"送信": {
			act:         func(p *page) { p.click("button", "送信") },
			unconfirmed: submitUnconfirmed,
			completed:   "送信しました。",
			exitCode:    0,
		},
		"キャンセル": {
			act:         func(p *page) { p.click("button", "キャンセル"); p.click("button", "キャンセルする") },
			unconfirmed: cancelUnconfirmed,
			completed:   "キャンセルしました。",
			exitCode:    3,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			qry := startQuestions(t, "名前は？")
			relay := startRelay(t, qry.url())
			page := openPage(t, relay.url())
			page.fill("名前は？", "うらがみ")

			relay.stall()
			tt.act(page)
			if name == "送信" {
				page.find("button", "送信中…")
			}
			eventually(t, "応答を待つ間は入力できない", func() bool {
				return page.disabled("textbox", "名前は？") && page.disabled("button", "キャンセル")
			})

			page.waitText(tt.unconfirmed)
			page.waitText(reconnecting)
			if page.disabled("textbox", "名前は？") {
				t.Error("応答がなかった後、入力に戻れない")
			}

			relay.resume()
			page.waitTextGone(reconnecting)
			// つながるのが早くても見落とさないよう、確認できなかったことは残す。
			page.waitText(tt.unconfirmed)
			assertStillWaiting(t, qry)

			tt.act(page)
			page.waitText(tt.completed)
			if got := qry.wait(); got.ExitCode != tt.exitCode {
				t.Errorf("終了コード = %d, want %d", got.ExitCode, tt.exitCode)
			}
		})
	}
}

func TestAcceptedSubmitWithLostResponseIsReportedAsUnconfirmed(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")
	relay := startRelay(t, qry.url())
	page := openPageWithClock(t, relay.url())
	page.fill("名前は？", "うらがみ")

	relay.loseResponses()
	page.click("button", "送信")
	if got := qry.wait(); got.ExitCode != 0 || !strings.Contains(got.Stdout, "うらがみ") {
		t.Fatalf("回答が届いていない: %+v", got)
	}

	page.waitText(submitUnconfirmed)
	page.waitText(reconnecting)
	page.advanceClock(30 * time.Second)
	page.waitText(maybeExited)
	page.waitText(submitUnconfirmed)
}

// 応答だけが失われ、終了の通知は届いたとき、自分の送信を「別のタブで送信済み」と取り違えない。
func TestOwnSubmitIsRecognizedWithoutResponse(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")
	page := openPage(t, qry.url())
	page.fill("名前は？", "うらがみ")

	page.failResponse("*/api/submit*")
	page.click("button", "送信")

	page.waitText("送信しました。このタブを閉じて、ターミナルに戻ってください。")
	if got := qry.wait(); got.ExitCode != 0 {
		t.Errorf("終了コード = %d, want 0", got.ExitCode)
	}
}

func TestInputIsRestoredWithFocusAfterLostSubmit(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")
	relay := startRelay(t, qry.url())
	page := openPage(t, relay.url())
	page.fill("名前は？", "うら")

	relay.stall()
	page.press(kb.Enter, chromedp.ModifierCtrl)
	page.waitText(submitUnconfirmed)

	page.typeText("がみ")
	if got := eval[string](page, `document.querySelector("textarea").value`); got != "うらがみ" {
		t.Errorf("入力の続きから書けない: %q", got)
	}
}

func TestDisconnectionBannerFitsNarrowScreen(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")
	relay := startRelay(t, qry.url())
	page := openPageWithClock(t, relay.url())
	page.setWidth(360)
	page.fill("名前は？", "うらがみ")
	relay.cut()
	page.waitText(reconnecting)
	page.advanceClock(30 * time.Second)
	page.waitText(maybeExited)
	if width := eval[int](page, "document.documentElement.scrollWidth"); width > 360 {
		t.Errorf("横にはみ出している: %d", width)
	}
}
