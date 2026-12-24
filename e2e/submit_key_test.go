package e2e

import (
	"context"
	"strings"
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestSubmitWithKeyboard(t *testing.T) {
	t.Parallel()
	for name, modifier := range map[string]chromedp.Modifier{"Ctrl": chromedp.ModifierCtrl, "⌘": chromedp.ModifierMeta} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			qry := startQuestions(t, "名前は？")
			page := openPage(t, qry.url())

			// どこにもフォーカスがなくても、送信ボタンと同じように未回答を示す。
			page.press(kb.Enter, modifier)
			page.waitText("回答を入力してください")
			page.typeText("うらがみ")
			page.press(kb.Enter, modifier)

			got := qry.wait()
			if got.ExitCode != 0 || !strings.Contains(got.Stdout, `"text": "うらがみ"`) {
				t.Errorf("入力欄から送信できない: %+v", got)
			}
		})
	}
}

func TestEnterAloneDoesNotSubmitText(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")
	page := openPage(t, qry.url())

	page.fill("名前は？", "1 行目")
	page.press(kb.Enter)
	page.typeText("2 行目")
	page.press(kb.Enter, chromedp.ModifierCtrl)

	if got := qry.wait(); !strings.Contains(got.Stdout, `"text": "1 行目\n2 行目"`) {
		t.Errorf("Enter だけで改行できない: %+v", got)
	}
}

func TestSubmitKeyIsIgnoredDuringIMEComposition(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")
	page := openPage(t, qry.url())

	page.fill("名前は？", "東京と")
	page.compose("おおさか")
	page.press(kb.Enter, chromedp.ModifierCtrl)
	page.typeText("大阪")
	page.press(kb.Enter, chromedp.ModifierCtrl)

	if got := qry.wait(); !strings.Contains(got.Stdout, `"text": "東京と大阪"`) {
		t.Errorf("変換中の内容が送信された: %+v", got)
	}
}

func TestSubmitKeyIsShownForOS(t *testing.T) {
	t.Parallel()
	for platform, want := range map[string]string{
		"MacIntel":     "⌘ + Enter",
		"Linux x86_64": "Ctrl + Enter",
		"Win32":        "Ctrl + Enter",
	} {
		t.Run(platform, func(t *testing.T) {
			t.Parallel()
			url := startQuestions(t, "名前は？").url()
			page := openPage(t, "about:blank")
			page.do(func(ctx context.Context, _ *chromedp.Target) (chromedp.Void, error) {
				_, err := chromedp.Call(ctx, emulation.SetUserAgentOverride, emulation.SetUserAgentOverrideParams{UserAgent: "test", Platform: platform})
				return chromedp.Void{}, err
			})
			page.navigate(url)

			page.waitText(want)
			if text := page.text(); strings.Count(text, "+ Enter") != 1 {
				t.Errorf("キー操作の案内が 1 つでない:\n%s", text)
			}
		})
	}
}

func TestSubmitKeyIsIgnoredWhileConfirmingCancel(t *testing.T) {
	t.Parallel()
	for name, modifier := range map[string]chromedp.Modifier{"Ctrl": chromedp.ModifierCtrl, "⌘": chromedp.ModifierMeta} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			qry := startQuestions(t, "名前は？")
			page := openPage(t, qry.url())

			page.fill("名前は？", "うらがみ")
			page.click("button", "キャンセル")
			page.find("dialog", cancelConfirmation)
			page.press(kb.Enter, modifier)

			// 送信されず、フォーカスのある「回答に戻る」も押されない。
			page.click("button", "キャンセルする")
			assertCancelled(t, qry.wait())
		})
	}
}
