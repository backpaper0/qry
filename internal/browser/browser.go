// Package browser は、ユーザーの既定のブラウザで質問票を開く。
package browser

import (
	"os/exec"
	"runtime"
	"syscall"
)

// Open は url を既定のブラウザで開き、起動コマンドが終わるまで待つ。
func Open(url string) error {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	cmd := exec.Command(name, url)
	// 起動コマンドがそのままブラウザになることがある。端末の Ctrl+C で
	// qry と一緒にブラウザまで止まらないよう、プロセスグループを分ける。
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd.Run()
}
