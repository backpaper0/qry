package e2e

import (
	"math/rand/v2"
	"net"
	"strconv"
	"strings"
	"testing"
)

func TestPortCanBeFixed(t *testing.T) {
	t.Parallel()
	port, other := freePort(t), freePort(t)
	for name, c := range map[string]command{
		"--port":                 {Args: []string{"--port", port, "名前は？"}},
		"QRY_PORT":               {Args: []string{"名前は？"}, Env: []string{"QRY_PORT=" + port}},
		"--port を QRY_PORT より優先": {Args: []string{"--port", port, "名前は？"}, Env: []string{"QRY_PORT=" + other}},
	} {
		// 同じポートを使うので並列にしない。前の qry は t.Run の終わりに止まる。
		t.Run(name, func(t *testing.T) {
			qry := start(t, c)
			if got, want := qry.url(), "http://127.0.0.1:"+port+"/"; got != want {
				t.Errorf("URL = %q, want %q", got, want)
			}
		})
	}
}

// freePort は、使われていないポートの番号を返す。
//
// 並列に動くほかのテストの qry に取られないよう、OS が自動で割り当てる範囲（Linux の既定では
// 32768 から）の外から選ぶ。
func freePort(t *testing.T) string {
	t.Helper()
	for range 100 {
		port := strconv.Itoa(20000 + rand.IntN(10000))
		listener, err := net.Listen("tcp4", "127.0.0.1:"+port)
		if err == nil {
			listener.Close()
			return port
		}
	}
	t.Fatal("空いているポートが見つかりません")
	return ""
}

func TestInvalidPortIsUsageError(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"0", "65536", "-1", "http", "80a", "99999999999999999999"} {
		for source, c := range map[string]command{
			"--port":   {Args: []string{"--port=" + value, "名前は？"}},
			"QRY_PORT": {Args: []string{"名前は？"}, Env: []string{"QRY_PORT=" + value}},
		} {
			t.Run(source+"="+value, func(t *testing.T) {
				t.Parallel()
				got := run(t, c)
				if got.ExitCode != 2 {
					t.Errorf("終了コード = %d, want 2", got.ExitCode)
				}
				if got.Stdout != "" {
					t.Errorf("stdout = %q, want 空", got.Stdout)
				}
				if !strings.Contains(got.Stderr, source) || !strings.Contains(got.Stderr, value) {
					t.Errorf("stderr に誤りの場所と値がない: %q", got.Stderr)
				}
			})
		}
	}
}

func TestPortWithoutValueIsUsageError(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"空の値": {[]string{"--port=", "名前は？"}, "--port には 1 から 65535 までの番号を指定してください"},
		"値なし": {[]string{"名前は？", "--port"}, "--port に値を指定してください"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := run(t, command{Args: c.args})
			if got.ExitCode != 2 {
				t.Errorf("終了コード = %d, want 2", got.ExitCode)
			}
			if !strings.Contains(got.Stderr, c.want) {
				t.Errorf("stderr に %q がない: %q", c.want, got.Stderr)
			}
		})
	}
}

func TestFixedPortInUseIsRuntimeError(t *testing.T) {
	t.Parallel()
	port := freePort(t)
	waiting := start(t, command{Args: []string{"--port", port, "先の質問"}})
	page := openPage(t, waiting.url())

	got := run(t, command{Args: []string{"--port", port, "後の質問"}})
	if got.ExitCode != 1 {
		t.Errorf("終了コード = %d, want 1", got.ExitCode)
	}
	if got.Stdout != "" {
		t.Errorf("stdout = %q, want 空", got.Stdout)
	}
	for _, want := range []string{"ポート " + port + " は使用中です", "別の qry が回答待ちの可能性があります"} {
		if !strings.Contains(got.Stderr, want) {
			t.Errorf("stderr に %q がない: %q", want, got.Stderr)
		}
	}

	page.fill("先の質問", "答え")
	page.click("button", "送信")
	if got := waiting.wait(); got.ExitCode != 0 {
		t.Errorf("先に起動した qry の終了コード = %d, want 0", got.ExitCode)
	}
}
