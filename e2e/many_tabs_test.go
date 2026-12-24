package e2e

import (
	"strings"
	"syscall"
	"testing"
)

// ブラウザは、同じホストへの HTTP/1.1 の接続を 6 本までしか同時に開かない。それより多くのタブを開く。
const manyTabs = 9

// openManyTabs は、同じブラウザの manyTabs 個のタブで url を開く。操作できるのは最後のタブだけ。
func openManyTabs(t *testing.T, url string) []*page {
	t.Helper()
	tabs := []*page{openPage(t, url)}
	for len(tabs) < manyTabs {
		tabs = append(tabs, tabs[0].openTab(url))
	}
	return tabs
}

func TestSubmitWorksWithManyTabsInSameBrowser(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")
	tabs := openManyTabs(t, qry.url())
	others, last := tabs[:manyTabs-1], tabs[manyTabs-1]

	last.fill("名前は？", "うらがみ")
	last.click("button", "送信")

	last.waitText("送信しました。")
	if got := qry.wait(); got.ExitCode != 0 || !strings.Contains(got.Stdout, "うらがみ") {
		t.Errorf("回答が返らない: %+v", got)
	}
	for _, tab := range others {
		tab.waitText(endedBySubmit)
	}
}

func TestInterruptionIsReportedToManyTabsInSameBrowser(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")
	tabs := openManyTabs(t, qry.url())

	qry.signal(syscall.SIGTERM)

	assertInterrupted(t, qry.wait(), 143, "SIGTERM")
	for _, tab := range tabs {
		tab.waitText(endedByInterruption)
	}
}

// 接続切れの後も、タブの数によらずすべてのタブが復帰し、終了を受け取る。
func TestManyTabsInSameBrowserReconnect(t *testing.T) {
	t.Parallel()
	for name, disconnect := range map[string]func(*relay){
		"切断":      (*relay).cut,
		"エラーなしの断": (*relay).stall,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			qry := startQuestions(t, "名前は？")
			relay := startRelay(t, qry.url())
			tabs := openManyTabs(t, relay.url())
			for _, tab := range tabs {
				tab.find("button", "送信")
			}

			disconnect(relay)
			for _, tab := range tabs {
				tab.waitText(reconnecting)
			}
			relay.resume()
			for _, tab := range tabs {
				tab.waitTextGone(reconnecting)
			}

			tabs[manyTabs-1].click("button", "キャンセル")
			assertCancelled(t, qry.wait())
			for _, tab := range tabs[:manyTabs-1] {
				tab.waitText(endedByCancel)
			}
		})
	}
}
