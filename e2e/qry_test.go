package e2e

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	// waitLimit は、起こるはずのことを待つ上限。遅い CI でも足りる長さにする。
	waitLimit    = 20 * time.Second
	pollInterval = 20 * time.Millisecond

	openedLogEnv = "QRY_E2E_OPENED_LOG"
)

// command は qry の 1 回の起動。使わない項目は省略できる。
type command struct {
	Args  []string
	Stdin string
	// Env は "名前=値" の形で追加する環境変数。
	Env []string
	// Path は qry に渡す PATH。省略すると、URL を記録するだけの偽の起動コマンドだけが見える。
	// 本物のブラウザを開かないよう、テストを動かしている環境の PATH は渡さない。
	Path string
}

// process は起動した qry。テストが終わるまでに終了していなければ止める。
type process struct {
	t         *testing.T
	cmd       *exec.Cmd
	stdout    *output
	stderr    *output
	openedLog string
	exited    chan struct{}
}

// result は終了した qry から呼び出し元が受け取るもの。
type result struct {
	ExitCode int
	Stdout   string
	Stderr   string
}

// startQuestions は、簡易形式で qry を起動する。
func startQuestions(t *testing.T, questions ...string) *process {
	t.Helper()
	return start(t, command{Args: questions})
}

func start(t *testing.T, c command) *process {
	t.Helper()
	cmd := exec.Command(qryBinary, c.Args...)
	cmd.Stdin = strings.NewReader(c.Stdin)
	return startCmd(t, cmd, c)
}

func startCmd(t *testing.T, cmd *exec.Cmd, c command) *process {
	t.Helper()
	p := &process{
		t:         t,
		cmd:       cmd,
		stdout:    &output{},
		stderr:    &output{},
		openedLog: filepath.Join(t.TempDir(), "opened"),
		exited:    make(chan struct{}),
	}
	path := c.Path
	if path == "" {
		path = recordingOpenerDir
	}
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "QRY_") && !strings.HasPrefix(kv, "PATH=") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, "PATH="+path, openedLogEnv+"="+p.openedLog)
	cmd.Env = append(cmd.Env, c.Env...)
	cmd.Stdout = p.stdout
	cmd.Stderr = p.stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("qry を起動できません: %v", err)
	}
	go func() {
		defer close(p.exited)
		cmd.Wait()
	}()
	t.Cleanup(func() {
		cmd.Process.Kill()
		<-p.exited
		if t.Failed() {
			t.Logf("qry %q\nstdout:\n%s\nstderr:\n%s", c.Args, p.stdout, p.stderr)
		}
	})
	return p
}

// run は、ユーザーの操作なしで終わるはずの qry を起動し、終了を待つ。
func run(t *testing.T, c command) result {
	t.Helper()
	return start(t, c).wait()
}

var urlLine = regexp.MustCompile(`(?m)^質問票: (http://(?:[0-9.]+|\[[0-9a-f:]+\]):[0-9]+/)$`)

// url は、stderr に案内された質問票の URL を返す。
func (p *process) url() string {
	p.t.Helper()
	var url string
	p.eventually("stderr に質問票の URL が出る", func() bool {
		m := urlLine.FindStringSubmatch(p.stderr.String())
		if m != nil {
			url = m[1]
		}
		return m != nil
	})
	return url
}

// openedURL は、偽の起動コマンドに渡された URL を返す。
func (p *process) openedURL() string {
	p.t.Helper()
	var opened string
	p.eventually("ブラウザの起動コマンドが呼ばれる", func() bool {
		b, err := os.ReadFile(p.openedLog)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			p.t.Fatal(err)
		}
		opened = string(b)
		return strings.HasSuffix(opened, "\n")
	})
	return strings.TrimSuffix(opened, "\n")
}

// wait は qry の終了を待つ。
func (p *process) wait() result {
	p.t.Helper()
	select {
	case <-p.exited:
	case <-time.After(waitLimit):
		p.t.Fatal("qry が終了しません")
	}
	return result{
		ExitCode: p.cmd.ProcessState.ExitCode(),
		Stdout:   p.stdout.String(),
		Stderr:   p.stderr.String(),
	}
}

// signal は、qry を外から止めるときのシグナルを送る。
func (p *process) signal(sig os.Signal) {
	p.t.Helper()
	if err := p.cmd.Process.Signal(sig); err != nil {
		p.t.Fatal(err)
	}
}

func (p *process) eventually(what string, ok func() bool) {
	p.t.Helper()
	eventually(p.t, what, func() bool {
		exited := false
		select {
		case <-p.exited:
			exited = true
		default:
		}
		if ok() {
			return true
		}
		if exited {
			p.t.Fatalf("起こる前に qry が終了しました: %s", what)
		}
		return false
	})
}

// eventually は、ok が true になるまで待つ。ならなければテストを失敗させる。
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(waitLimit)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("待っても起こりません: %s", what)
		}
		time.Sleep(pollInterval)
	}
}

// output は、qry が書いている途中でも読める出力先。
type output struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (o *output) Write(b []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.Write(b)
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.String()
}
