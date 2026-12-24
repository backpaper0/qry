// Package cli は、引数を解釈してセッションを 1 つ動かし、結果を終了コードに変換する。
package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/pflag"

	"github.com/backpaper0/qry/internal/browser"
	"github.com/backpaper0/qry/internal/questionnaire"
	"github.com/backpaper0/qry/internal/result"
	"github.com/backpaper0/qry/internal/server"
	"github.com/backpaper0/qry/internal/session"
)

// 終了コード。呼び出し元はこの値で結果を区別する。
const (
	exitSubmitted    = 0
	exitRuntimeError = 1
	exitUsageError   = 2
)

// Run は qry を実行し、終了コードを返す。
func Run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseOptions(args)
	if errors.Is(err, pflag.ErrHelp) {
		fmt.Fprint(stdout, helpText)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "エラー: %v\n使い方は qry --help で確かめられます。\n", err)
		return exitUsageError
	}
	if opts.version {
		fmt.Fprintln(stdout, versionText())
		return 0
	}
	outcome, err := runSession(opts.questionnaire, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "エラー: %v\n", err)
		return exitRuntimeError
	}
	if err := result.Write(stdout, outcome); err != nil {
		fmt.Fprintf(stderr, "エラー: 結果を出力できません: %v\n", err)
		return exitRuntimeError
	}
	return exitSubmitted
}

// runSession は、質問票をブラウザに出し、セッションが終わるまで待つ。
func runSession(q questionnaire.Questionnaire, stderr io.Writer) (session.Outcome, error) {
	sess := session.New()
	srv, err := server.Start(q, sess)
	if err != nil {
		return session.Outcome{}, fmt.Errorf("サーバーを起動できません: %w", err)
	}
	defer srv.Stop()

	fmt.Fprintf(stderr, "質問票: %s\n", srv.URL())
	go browser.Open(srv.URL())

	select {
	case <-sess.Done():
		return sess.Outcome(), nil
	case err := <-srv.Failed():
		return session.Outcome{}, fmt.Errorf("サーバーが止まりました: %w", err)
	}
}
