// Package e2e は、ビルドした qry バイナリをプロセスの外側から確かめる。
//
// 呼び出し元の役は qry_test.go の補助（起動、stdout・stderr・終了コード）、
// ユーザーの役は page_test.go の補助（ヘッドレスの Chrome の操作）が担う。
package e2e

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/chromedp/chromedp"

	// go test は、ここで import したコードが変わらない限り前回の結果を使い回す。
	// qry は別プロセスで動かすため、import しておかないと変更が見落とされる。
	_ "github.com/backpaper0/qry/internal/cli"
)

var (
	// qryBinary はテスト対象のバイナリ。
	qryBinary string
	// recordingOpenerDir は、渡された URL を記録するだけの偽の起動コマンドを置いた PATH。
	recordingOpenerDir string
	// failingOpenerDir は、0 以外で終了する偽の起動コマンドを置いた PATH。
	failingOpenerDir string
	// browserContext は全テストで共有する Chrome。タブは openPage で作る。
	browserContext context.Context
)

func TestMain(m *testing.M) {
	code, err := setUpAndRun(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e:", err)
		code = 1
	}
	os.Exit(code)
}

func setUpAndRun(m *testing.M) (int, error) {
	dir, err := os.MkdirTemp("", "qry-e2e-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(dir)

	qryBinary = filepath.Join(dir, "qry")
	if err := buildQry(".", qryBinary); err != nil {
		return 0, err
	}
	recordingOpenerDir = filepath.Join(dir, "recording-opener")
	if err := writeOpener(recordingOpenerDir, `printf '%s\n' "$1" >> "$`+openedLogEnv+`"`); err != nil {
		return 0, err
	}
	failingOpenerDir = filepath.Join(dir, "failing-opener")
	if err := writeOpener(failingOpenerDir, "exit 3"); err != nil {
		return 0, err
	}

	closeBrowser, err := startBrowser()
	if err != nil {
		return 0, err
	}
	defer closeBrowser()

	return m.Run(), nil
}

// buildQry は、dir を含むモジュールの qry をビルドして path に置く。
func buildQry(dir, path string) error {
	args := []string{"build", "-o", path}
	cgo := "CGO_ENABLED=0"
	if raceEnabled {
		args = append(args, "-race")
		cgo = "CGO_ENABLED=1"
	}
	cmd := exec.Command("go", append(args, "github.com/backpaper0/qry")...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), cgo)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("qry をビルドできません: %w\n%s", err, out)
	}
	return nil
}

// writeOpener は、macOS と Linux のブラウザ起動コマンドの偽物を dir に作る。
//
// 並列に動くテストの中で実行ファイルを作ると、ほかのテストの fork と重なって
// "text file busy" になることがあるので、TestMain から呼ぶ。
func writeOpener(dir, script string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, name := range []string{"open", "xdg-open"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			return err
		}
	}
	return nil
}

func startBrowser() (func(), error) {
	path, err := findChrome()
	if err != nil {
		return nil, err
	}
	// 開くのは自分で起動した qry の画面だけなので、sandbox の使えない環境でも動くように外す。
	opts := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(path), chromedp.NoSandbox)
	allocator, cancelAllocator := chromedp.NewExecAllocator(context.Background(), opts...)
	ctx, cancel := chromedp.NewContext(allocator)
	closeBrowser := func() {
		cancel()
		cancelAllocator()
	}
	if err := chromedp.Do(ctx); err != nil {
		closeBrowser()
		return nil, fmt.Errorf("Chrome (%s) を起動できません: %w", path, err)
	}
	browserContext = ctx
	return closeBrowser, nil
}

// findChrome は、見つからないときにスキップせずエラーを返す。
// 画面のテストが動かないまま成功したように見えるのを防ぐため。
func findChrome() (string, error) {
	if path := os.Getenv("QRY_TEST_CHROME"); path != "" {
		return path, nil
	}
	for _, name := range []string{
		"google-chrome",
		"google-chrome-stable",
		"chromium",
		"chromium-browser",
		"chrome-headless-shell",
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
	} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", errors.New("Chrome が見つかりません。環境変数 QRY_TEST_CHROME に実行ファイルのパスを指定してください")
}
