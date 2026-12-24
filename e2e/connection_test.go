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

// 応答を待つ間に接続切れの帯が出ていても、完了後はメッセージだけになる。
func TestCompletionHidesDisconnectionBanner(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		act  func(*page)
		want string
	}{
		"送信": {
			func(p *page) { p.fill("名前は？", "うらがみ"); p.click("button", "送信") },
			"送信しました。このタブを閉じて、ターミナルに戻ってください。",
		},
		"キャンセル": {
			func(p *page) { p.click("button", "キャンセル") },
			"キャンセルしました。このタブを閉じて、ターミナルに戻ってください。",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			relay := startRelay(t, startQuestions(t, "名前は？").url())
			page := openPage(t, relay.url())
			resume := page.holdRequestBy("*/api/*", func() { tt.act(page) })
			relay.cut()
			page.waitText(reconnecting)

			// 次に接続し直す前に、応答だけが届く。
			relay.resume()
			resume()

			page.waitText(tt.want)
			assertOnlyText(t, page, tt.want)
		})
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

// 残り時間は、切れている間もブラウザの時計で減り、つなぎ直すと qry に合わせ直す。
func TestRemainingTimeIsCorrectedAfterReconnecting(t *testing.T) {
	t.Parallel()
	qry := start(t, command{Args: []string{"--timeout", "25m", "名前は？"}})
	relay := startRelay(t, qry.url())
	page := openPage(t, "about:blank")
	page.runBeforeLoad(`
		const now = performance.now.bind(performance);
		let skew = 0;
		performance.now = () => now() + skew;
		window.skipMinutes = (minutes) => { skew += minutes * 60000; };
	`)
	page.navigate(relay.url())
	page.remaining()

	for range 2 {
		relay.cut()
		page.waitText(reconnecting)
		eval[bool](page, `(skipMinutes(10), true)`)
		eventually(t, "切れている間も残り時間が減る", func() bool { return page.remaining().Text == "残り 15 分" })

		relay.resume()
		page.waitTextGone(reconnecting)
		eventually(t, "qry の残り時間に戻る", func() bool { return page.remaining().Text == "残り 25 分" })
	}
}

// 別の qry につながったタブでも、送信していない入力は離脱の確認で守り、新しい質問票には持ち込まない。
func TestInputIsProtectedWhenAnotherQryIsDetected(t *testing.T) {
	t.Parallel()
	first, second := startQuestions(t, "名前は？"), startQuestions(t, "名前は？")
	relay := startRelay(t, first.url())
	// 閉じるのをやめた直後のタブは、Chrome で再読み込みが終わらないことがあるので、タブを分ける。
	closing, reloading := openPage(t, relay.url()), openPage(t, relay.url())
	for _, page := range []*page{closing, reloading} {
		page.click("textbox", "名前は？")
		page.typeText("書きかけ")
	}

	relay.cut()
	for _, page := range []*page{closing, reloading} {
		page.waitText(reconnecting)
	}
	relay.retarget(t, second.url())
	relay.resume()

	for _, page := range []*page{closing, reloading} {
		page.waitText(endedUnknown)
		if got := eval[string](page, `document.querySelector("textarea").value`); got != "書きかけ" {
			t.Errorf("終わったタブに入力が残っていない: %q", got)
		}
	}
	if !closing.confirmsLeaving() {
		t.Error("入力が残っているのに、離脱の確認が出ない")
	}
	reloading.reload()
	reloading.find("button", "送信")
	if got := eval[string](reloading, `document.querySelector("textarea").value`); got != "" {
		t.Errorf("前のセッションの入力が、別の質問票に現れた: %q", got)
	}
}
