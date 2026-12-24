package e2e

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestPortForwardingIsGuidedWhenBrowserCannotBeOpened(t *testing.T) {
	t.Parallel()
	for name, path := range map[string]string{
		"起動コマンドがない": t.TempDir(),
		"0 以外で終了する": failingOpenerDir,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			qry := start(t, command{Args: []string{"名前は？"}, Path: path})
			_, port, _ := strings.Cut(host(t, qry.url()), ":")
			want := fmt.Sprintf(`質問票: http://127.0.0.1:%[1]s/
ブラウザを開けませんでした。上の URL をブラウザで開いてください。
qry がリモートで動いている場合は、手元のマシンでポートを転送してから開いてください:
  ssh -L %[1]s:127.0.0.1:%[1]s <接続先>
ポートを固定するには --port または環境変数 QRY_PORT を指定します。
`, port)
			qry.eventually("stderr にポート転送の案内が出る", func() bool {
				return qry.stderr.String() == want
			})

			// 案内を出した後も、回答を待ち続けている。
			submitAnswer(t, qry)
		})
	}
}

func submitAnswer(t *testing.T, qry *process) result {
	t.Helper()
	page := openPage(t, qry.url())
	page.fill("名前は？", "うらがみ")
	page.click("button", "送信")
	got := qry.wait()
	if got.ExitCode != 0 {
		t.Errorf("終了コード = %d, want 0", got.ExitCode)
	}
	return got
}

func TestNoOpenOnlyShowsURL(t *testing.T) {
	t.Parallel()
	qry := start(t, command{Args: []string{"--no-open", "名前は？"}})

	got := submitAnswer(t, qry)
	if want := "質問票: " + qry.url() + "\n"; got.Stderr != want {
		t.Errorf("stderr = %q, want %q", got.Stderr, want)
	}
	if _, err := os.Stat(qry.openedLog); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("ブラウザの起動コマンドが呼ばれた: %v", err)
	}
}

// リモートかどうかは推測せず、SSH で接続した環境でも同じように開く。
func TestBrowserIsOpenedOverSSH(t *testing.T) {
	t.Parallel()
	qry := start(t, command{
		Args: []string{"名前は？"},
		Env:  []string{"SSH_CONNECTION=192.0.2.1 50000 192.0.2.2 22", "SSH_TTY=/dev/pts/0"},
	})

	if got, want := qry.openedURL(), qry.url(); got != want {
		t.Errorf("ブラウザに渡された URL = %q, want %q", got, want)
	}
	if got, want := submitAnswer(t, qry).Stderr, "質問票: "+qry.url()+"\n"; got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
}
