package e2e

import (
	"regexp"
	"slices"
	"testing"
)

// remaining は、下部のバーに出ている残り時間。
type remaining struct {
	Text string
	// Warning は、残り時間の文字が警告色かどうか。
	Warning bool
}

// remaining は、残り時間が出るのを待って返す。
func (p *page) remaining() remaining {
	p.t.Helper()
	p.find("timer", "")
	var got remaining
	eventually(p.t, "残り時間が出る", func() bool {
		got = eval[remaining](p, `(() => {
			const timer = document.querySelector("[role=timer]");
			const probe = document.createElement("i");
			probe.style.color = "var(--warn)";
			document.body.append(probe);
			const warn = getComputedStyle(probe).color;
			probe.remove();
			return { Text: timer.innerText, Warning: getComputedStyle(timer).color === warn };
		})()`)
		return got.Text != ""
	})
	return got
}

func TestRemainingTimeAtFirst(t *testing.T) {
	t.Parallel()
	for timeout, want := range map[string]struct {
		text    string
		warning bool
	}{
		"25m":   {`^残り 25 分$`, false},
		"1h30m": {`^残り 90 分$`, false},
		"5m":    {`^残り 5 分$`, true},
		"3m":    {`^残り 3 分$`, true},
		"50s":   {`^残り [345][0-9] 秒$`, true},
	} {
		t.Run(timeout, func(t *testing.T) {
			t.Parallel()
			page := openPage(t, start(t, command{Args: []string{"--timeout", timeout, "名前は？"}}).url())
			got := page.remaining()
			if !regexp.MustCompile(want.text).MatchString(got.Text) || got.Warning != want.warning {
				t.Errorf("残り時間 = %+v, want %+v", got, want)
			}
			if announced := eval[string](page, `document.querySelector("[role=status]").textContent`); announced != "" {
				t.Errorf("節目でないのに読み上げる: %q", announced)
			}
		})
	}
}

func TestNoRemainingTimeWithoutTimeout(t *testing.T) {
	t.Parallel()
	page := openPage(t, startQuestions(t, "名前は？").url())
	page.waitText("未回答")
	if page.has("timer", "") {
		t.Error("無制限なのに残り時間の欄がある")
	}
}

func TestRemainingTimeMilestones(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		timeout       string
		before, after string
		beforeWarning bool
		announced     string
	}{
		"残り 5 分": {"5m8s", `^残り 6 分$`, `^残り 5 分$`, false, "残り 5 分"},
		"残り 1 分": {"1m8s", `^残り 2 分$`, `^残り [1-6][0-9] 秒$`, true, "残り 1 分"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			page := openPage(t, start(t, command{Args: []string{"--timeout", tt.timeout, "名前は？"}}).url())
			// 読み上げる場所に入った文を、すべて順に記録する。
			eval[bool](page, `(() => {
				window.announced = [];
				const live = document.querySelector("[role=status]");
				new MutationObserver(() => live.textContent && announced.push(live.textContent))
					.observe(live, { childList: true, characterData: true, subtree: true });
				return true;
			})()`)
			if got := page.remaining(); !regexp.MustCompile(tt.before).MatchString(got.Text) || got.Warning != tt.beforeWarning {
				t.Fatalf("節目の前の残り時間 = %+v", got)
			}

			after := regexp.MustCompile(tt.after)
			eventually(t, "節目を過ぎた表示になる", func() bool { return after.MatchString(page.remaining().Text) })

			if !page.remaining().Warning {
				t.Error("警告色になっていない")
			}
			if tt.announced == "残り 1 分" {
				// 秒の表示が変わっても、続けて読み上げない。
				shown := page.remaining().Text
				eventually(t, "秒の表示が変わる", func() bool { return page.remaining().Text != shown })
			}
			if got := eval[[]string](page, "announced"); !slices.Equal(got, []string{tt.announced}) {
				t.Errorf("読み上げ = %q, want %q だけ", got, tt.announced)
			}
		})
	}
}

// ブラウザの時計が qry とずれても（リモートでの利用やスリープ）、qry の残り時間に合わせ直す。
func TestRemainingTimeFollowsQryClock(t *testing.T) {
	t.Parallel()
	qry := start(t, command{Args: []string{"--timeout", "25m", "名前は？"}})
	page := openPage(t, "about:blank")
	page.runBeforeLoad(`
		const now = performance.now.bind(performance);
		let skew = 0;
		performance.now = () => now() + skew;
		window.advanceClock = (minutes) => { skew += minutes * 60000; };
		const wall = Date.now;
		Date.now = () => wall() + 3600000;
	`)
	page.navigate(qry.url())
	if got := page.remaining().Text; got != "残り 25 分" {
		t.Fatalf("時計がずれたブラウザの残り時間 = %q, want %q", got, "残り 25 分")
	}

	eval[bool](page, `(advanceClock(10), true)`)

	eventually(t, "ブラウザの時計で残り時間が減る", func() bool { return page.remaining().Text == "残り 15 分" })
	eventually(t, "qry の残り時間に戻る", func() bool { return page.remaining().Text == "残り 25 分" })
}

func TestRemainingTimeFitsNarrowScreen(t *testing.T) {
	t.Parallel()
	page := openPage(t, start(t, command{Args: append([]string{"--timeout", "25m"}, slices.Repeat([]string{"質問"}, 30)...)}).url())
	// 幅 360px の画面から、スクロールバーの分を除いた幅。
	page.setWidth(345)
	page.remaining()
	for _, name := range []string{"未回答の質問 1 へ移動", "キャンセル", "送信"} {
		if !page.inView("button", name) {
			t.Errorf("「%s」が見えない", name)
		}
	}
	if !page.inView("timer", "") {
		t.Error("残り時間が見えない")
	}
	if width := eval[int](page, "document.documentElement.scrollWidth"); width > 345 {
		t.Errorf("横にはみ出している: %d", width)
	}
	// Tab キーで移動した先が、高くなったバーに隠れない。
	if bar, padding := eval[float64](page, `document.querySelector("[role=timer]").parentElement.offsetHeight`),
		eval[float64](page, `parseFloat(getComputedStyle(document.documentElement).scrollPaddingBottom)`); bar > padding {
		t.Errorf("バーの高さ %v が scroll-padding-bottom %v を超えている", bar, padding)
	}
}
