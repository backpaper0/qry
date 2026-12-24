package e2e

import (
	"strings"
	"testing"
	"time"
)

const (
	timedOutJSON   = "{\n  \"status\": \"timed_out\"\n}\n"
	endedByTimeout = "このセッションは終了しました。制限時間を過ぎたため、回答は送信されていません。"
)

func assertTimedOut(t *testing.T, got result) {
	t.Helper()
	if got.ExitCode != 4 {
		t.Errorf("終了コード = %d, want 4", got.ExitCode)
	}
	if got.Stdout != timedOutJSON {
		t.Errorf("stdout = %q, want %q", got.Stdout, timedOutJSON)
	}
}

func TestInvalidTimeoutIsUsageError(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"", "0", "0s", "-1m", "25", "25分", "abc", "9999999999h"} {
		t.Run(value, func(t *testing.T) {
			t.Parallel()
			got := assertInputError(t, command{Args: []string{"--timeout=" + value, "名前は？"}})
			if want := `--timeout には 25m や 90s のように、0 より長い時間を指定してください: "` + value + `"`; !strings.Contains(got.Stderr, want) {
				t.Errorf("stderr に %q がない: %q", want, got.Stderr)
			}
		})
	}
}

// 制限時間は起動時から数え、操作や再読み込みでは延びない。
func TestTimeoutCountsFromStart(t *testing.T) {
	t.Parallel()
	const limit = 4 * time.Second
	started := time.Now()
	qry := start(t, command{Args: []string{"--timeout", limit.String(), "名前は？"}})
	page := openPage(t, qry.url())
	page.fill("名前は？", "書きかけ")
	page.navigate(qry.url())
	page.fill("名前は？", "書き直し")
	lastInput := time.Now()

	got := qry.wait()
	ended := time.Now()

	assertTimedOut(t, got)
	if elapsed := ended.Sub(started); elapsed < limit {
		t.Errorf("制限時間より早く終わった: %v", elapsed)
	}
	if ended.Sub(lastInput) >= limit {
		t.Errorf("最後の操作から制限時間を数えている")
	}
}

// 質問票を渡し終える前に制限時間を過ぎていれば、答えられない画面は開かない。
func TestTimeoutIncludesReadingQuestionnaire(t *testing.T) {
	t.Parallel()
	qry := start(t, command{
		Args:  []string{"--timeout", "1ns", "-f", "-"},
		Stdin: `{"questions": [{"type": "text", "question": "名前は？"}]}`,
	})
	got := qry.wait()
	assertTimedOut(t, got)
	if strings.Contains(got.Stderr, "http://") {
		t.Errorf("時間切れの後に質問票を案内している: %q", got.Stderr)
	}
}

func TestTimedOutTabShowsReason(t *testing.T) {
	t.Parallel()
	qry := start(t, command{Args: []string{"--timeout", "6s", "名前は？"}})
	written := openPage(t, qry.url())
	written.fill("名前は？", "書きかけ")
	empty := openPage(t, qry.url())
	empty.find("textbox", "名前は？")

	assertTimedOut(t, qry.wait())

	written.waitText(endedByTimeout)
	written.waitText(copyHint)
	empty.waitText(endedByTimeout)
	if text := empty.text(); strings.Contains(text, copyHint) {
		t.Errorf("入力がないのに、コピーを勧めている:\n%s", text)
	}
}
