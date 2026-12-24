package e2e

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

// startReadingStdin は、質問票を渡し終えずに stdin を開いたままにして qry を起動する。
// 返るときには、qry は stdin を読み始めている。
func startReadingStdin(t *testing.T, args ...string) *process {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	cmd := exec.Command(qryBinary, append(args, "-f", "-")...)
	cmd.Stdin = r
	qry := startCmd(t, cmd, command{})
	r.Close()

	w.SetWriteDeadline(time.Now().Add(waitLimit))
	// パイプに入り切らない量なので、書き終えられたら qry が読んでいると分かる。
	if _, err := w.WriteString(strings.Repeat(" ", 1<<20) + `{"questions": [`); err != nil {
		t.Fatalf("qry が stdin を読まない: %v", err)
	}
	return qry
}

func TestTimeoutWhileReadingStdin(t *testing.T) {
	t.Parallel()
	const limit = 2 * time.Second
	started := time.Now()
	got := startReadingStdin(t, "--timeout", limit.String()).wait()
	elapsed := time.Since(started)

	assertTimedOut(t, got)
	if got.Stderr != "" {
		t.Errorf("stderr = %q, want 空", got.Stderr)
	}
	if elapsed < limit {
		t.Errorf("制限時間より早く終わった: %v", elapsed)
	}
}

func TestInterruptionWhileReadingStdin(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		signal   syscall.Signal
		exitCode int
	}{
		"SIGINT":  {syscall.SIGINT, 130},
		"SIGTERM": {syscall.SIGTERM, 143},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			qry := startReadingStdin(t)
			qry.signal(tt.signal)
			assertInterrupted(t, qry.wait(), tt.exitCode, name)
		})
	}
}

// オプションの誤りは、stdin が閉じるのを待たずに知らせる。
func TestInvalidOptionIsReportedWithoutWaitingForStdin(t *testing.T) {
	t.Parallel()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	defer r.Close()
	cmd := exec.Command(qryBinary, "-f", "-", "--timeout", "25")
	cmd.Stdin = r
	if got := startCmd(t, cmd, command{}).wait(); got.ExitCode != 2 || !strings.Contains(got.Stderr, "--timeout") {
		t.Errorf("結果 = %+v, want 終了コード 2 と --timeout の誤り", got)
	}
}
