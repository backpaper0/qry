package e2e

import (
	"fmt"
	"net"
	"strings"
	"testing"
)

func TestHostCanBeChanged(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		args, env []string
		// urlHost は、案内される URL のホスト。
		urlHost string
		// exposed は、待ち受けていると案内されるアドレス。空なら案内は出ない。
		exposed string
	}{
		"既定":                     {nil, nil, "127.0.0.1", ""},
		"空の QRY_HOST":            {nil, []string{"QRY_HOST="}, "127.0.0.1", ""},
		"--host":                 {[]string{"--host", "0.0.0.0"}, nil, "127.0.0.1", "0.0.0.0"},
		"QRY_HOST":               {nil, []string{"QRY_HOST=0.0.0.0"}, "127.0.0.1", "0.0.0.0"},
		"--host を QRY_HOST より優先": {[]string{"--host", "127.0.0.1"}, []string{"QRY_HOST=0.0.0.0"}, "127.0.0.1", ""},
		"IPv6 のすべてのアドレス":         {[]string{"--host", "::"}, nil, "127.0.0.1", "::"},
		"IPv6 のループバック":           {[]string{"--host", "::1"}, nil, "::1", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if strings.Contains(strings.Join(tt.args, " "), "::") {
				requireIPv6(t)
			}
			qry := start(t, command{Args: append(tt.args, "名前は？"), Env: tt.env})
			got, port, err := net.SplitHostPort(host(t, qry.url()))
			if err != nil || got != tt.urlHost {
				t.Errorf("URL = %q, want ホストが %q", qry.url(), tt.urlHost)
			}
			if got, want := qry.openedURL(), qry.url(); got != want {
				t.Errorf("ブラウザに渡された URL = %q, want %q", got, want)
			}

			want := "質問票: http://" + net.JoinHostPort(tt.urlHost, port) + "/\n"
			if tt.exposed != "" {
				want += tt.exposed + " で待ち受けています。ほかのマシンからも開けることがあります。\n"
			}
			// 案内された URL の画面から、回答まで終えられる。
			if got := submitAnswer(t, qry); got.Stderr != want {
				t.Errorf("stderr = %q, want %q", got.Stderr, want)
			}
		})
	}
}

func TestWildcardHostListensOnAllAddresses(t *testing.T) {
	t.Parallel()
	requireIPv6(t)
	external := externalIPv4(t)
	for value, ipv6 := range map[string]bool{"0.0.0.0": false, "::": true} {
		t.Run(value, func(t *testing.T) {
			t.Parallel()
			qry := start(t, command{Args: []string{"--host", value, "名前は？"}})
			_, port, _ := net.SplitHostPort(host(t, qry.url()))
			for address, want := range map[string]bool{"127.0.0.1": true, external: true, "::1": ipv6} {
				if got := connects(address, port); got != want {
					t.Errorf("%s につながるか = %t, want %t", address, got, want)
				}
			}
		})
	}
}

func TestSpecificHostIsUsedInURL(t *testing.T) {
	t.Parallel()
	external := externalIPv4(t)
	qry := start(t, command{Args: []string{"--host", external, "名前は？"}})
	got, port, _ := net.SplitHostPort(host(t, qry.url()))
	if got != external {
		t.Errorf("URL = %q, want ホストが %q", qry.url(), external)
	}
	if connects("127.0.0.1", port) {
		t.Error("指定していない 127.0.0.1 でも待ち受けている")
	}
	want := external + " で待ち受けています。ほかのマシンからも開けることがあります。\n"
	if got := submitAnswer(t, qry); !strings.HasSuffix(got.Stderr, want) {
		t.Errorf("stderr に %q がない: %q", want, got.Stderr)
	}
}

func TestGuideWhenBrowserCannotBeOpenedDependsOnHost(t *testing.T) {
	t.Parallel()
	const failed = "ブラウザを開けませんでした。上の URL をブラウザで開いてください。\n"
	t.Run("ループバック以外では ssh を案内しない", func(t *testing.T) {
		t.Parallel()
		qry := start(t, command{Args: []string{"--host", "0.0.0.0", "名前は？"}, Path: failingOpenerDir})
		want := "質問票: " + qry.url() + "\n0.0.0.0 で待ち受けています。ほかのマシンからも開けることがあります。\n" + failed
		qry.eventually("stderr に開けなかったことが出る", func() bool {
			return strings.Contains(qry.stderr.String(), failed)
		})
		// 終了まで待ち、後から ssh の案内が続かないことも確かめる。
		if got := submitAnswer(t, qry); got.Stderr != want {
			t.Errorf("stderr = %q, want %q", got.Stderr, want)
		}
	})
	t.Run("IPv6 のループバックへの転送を案内する", func(t *testing.T) {
		t.Parallel()
		requireIPv6(t)
		qry := start(t, command{Args: []string{"--host", "::1", "名前は？"}, Path: failingOpenerDir})
		_, port, _ := net.SplitHostPort(host(t, qry.url()))
		want := fmt.Sprintf("  ssh -L %[1]s:[::1]:%[1]s <接続先>\n", port)
		qry.eventually("stderr にポート転送の案内が出る", func() bool {
			return strings.Contains(qry.stderr.String(), want)
		})
	})
}

func TestInvalidHostIsUsageError(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"localhost", "example.com", "256.0.0.1", "127.0.0.1:80", "[::1]", "fe80::1%lo"} {
		for source, c := range map[string]command{
			"--host":   {Args: []string{"--host=" + value, "名前は？"}},
			"QRY_HOST": {Args: []string{"名前は？"}, Env: []string{"QRY_HOST=" + value}},
		} {
			t.Run(source+"="+value, func(t *testing.T) {
				t.Parallel()
				got := assertInputError(t, c)
				if !strings.Contains(got.Stderr, source) || !strings.Contains(got.Stderr, value) {
					t.Errorf("stderr に誤りの場所と値がない: %q", got.Stderr)
				}
			})
		}
	}
	t.Run("空の値", func(t *testing.T) {
		t.Parallel()
		got := assertInputError(t, command{Args: []string{"--host=", "名前は？"}})
		if want := "--host には"; !strings.Contains(got.Stderr, want) {
			t.Errorf("stderr に %q がない: %q", want, got.Stderr)
		}
	})
}

func TestUnavailableHostIsRuntimeError(t *testing.T) {
	t.Parallel()
	// 文書用のアドレスなので、どのマシンにも割り当てられていない。
	got := run(t, command{Args: []string{"--host", "192.0.2.1", "名前は？"}})
	if got.ExitCode != 1 {
		t.Errorf("終了コード = %d, want 1", got.ExitCode)
	}
	if got.Stdout != "" {
		t.Errorf("stdout = %q, want 空", got.Stdout)
	}
	if want := "192.0.2.1 で待ち受けられません"; !strings.Contains(got.Stderr, want) {
		t.Errorf("stderr に %q がない: %q", want, got.Stderr)
	}
}

func connects(address, port string) bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(address, port), waitLimit)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// requireIPv6 は、IPv6 を使えない環境ではテストを飛ばす。
func requireIPv6(t *testing.T) {
	t.Helper()
	listener, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skipf("IPv6 を使えない: %v", err)
	}
	listener.Close()
}

// externalIPv4 は、このマシンのループバック以外の IPv4 アドレスを返す。なければテストを飛ばす。
func externalIPv4(t *testing.T) string {
	t.Helper()
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	for _, addr := range addrs {
		if ipNet, ok := addr.(*net.IPNet); ok && ipNet.IP.To4() != nil && ipNet.IP.IsGlobalUnicast() {
			return ipNet.IP.String()
		}
	}
	t.Skip("ループバック以外の IPv4 アドレスがない")
	return ""
}
