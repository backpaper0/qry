package e2e

import (
	"net"
	"os/exec"
	"strings"
	"testing"
)

func TestBrowserIsOpenedWithQuestionnaireURL(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")

	if got, want := qry.openedURL(), qry.url(); got != want {
		t.Errorf("ブラウザに渡された URL = %q, want %q", got, want)
	}
}

func TestListensOnlyOn127001(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "名前は？")

	_, port, _ := net.SplitHostPort(host(t, qry.url()))
	// すべてのアドレスで待ち受けていれば、Linux では 127.0.0.2 にもつながる。
	conn, err := net.Dial("tcp", net.JoinHostPort("127.0.0.2", port))
	if err == nil {
		conn.Close()
		t.Error("127.0.0.1 以外でも待ち受けている")
	}
}

func TestUsageErrors(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		args []string
		want string
	}{
		"引数なし":       {nil, "質問がありません"},
		"未知のオプション":   {[]string{"--unknown", "名前は？"}, "--unknown というオプションはありません"},
		"オプションの値の誤り": {[]string{"--no-open=x", "名前は？"}, "--no-open の値は true か false にしてください: \"x\""},
		"名前のないオプション": {[]string{"--=x", "名前は？"}, "--=x はオプションとして解釈できません"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := assertInputError(t, command{Args: tt.args}); !strings.Contains(got.Stderr, tt.want) {
				t.Errorf("stderr に %q がない: %q", tt.want, got.Stderr)
			}
		})
	}
}

func TestQuestionAfterDoubleDashMayStartWithHyphen(t *testing.T) {
	t.Parallel()
	page := openPage(t, startQuestions(t, "--", "-v の意味は？").url())
	page.find("textbox", "-v の意味は？")
}

func TestServerStartFailureIsRuntimeError(t *testing.T) {
	t.Parallel()
	if raceEnabled {
		t.Skip("-race でビルドした qry は、開けるファイルの数を絞ると起動できない")
	}
	// ソケットを作れないよう、開けるファイルの数を標準入出力の 3 つまでに絞る。
	cmd := exec.Command("/bin/sh", "-c", `ulimit -n 3 && exec "$0" "$@"`, qryBinary, "名前は？")
	got := startCmd(t, cmd, command{}).wait()

	if got.ExitCode != 1 {
		t.Errorf("終了コード = %d, want 1", got.ExitCode)
	}
	if got.Stdout != "" {
		t.Errorf("stdout = %q, want 空", got.Stdout)
	}
	if !strings.Contains(got.Stderr, "サーバーを起動できません") {
		t.Errorf("stderr に理由がない: %q", got.Stderr)
	}
}
