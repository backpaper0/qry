// Package cli は、引数を解釈してセッションを 1 つ動かし、結果を終了コードに変換する。
package cli

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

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
	exitCancelled    = 3
	exitTimedOut     = 4
	// 中断では、シェルの慣習に合わせてシグナルの番号を足した値（SIGINT は 130、SIGTERM は 143）にする。
	exitInterruptedBase = 128
)

// exitCodes は、結果の JSON を出す終わり方ごとの終了コード。
var exitCodes = map[session.Status]int{
	session.Submitted: exitSubmitted,
	session.Cancelled: exitCancelled,
	session.TimedOut:  exitTimedOut,
}

// interruptions は、中断として扱うシグナルと、メッセージに出す名前。
var interruptions = map[syscall.Signal]string{
	syscall.SIGINT:  "SIGINT",
	syscall.SIGTERM: "SIGTERM",
}

// exposedText は、ほかのマシンからも届きうるアドレスで待ち受けているときの案内。引数はそのアドレス。
// QRY_HOST を設定したまま忘れていても気づけるようにする。
const exposedText = "%s で待ち受けています。ほかのマシンからも開けることがあります。\n"

// openFailedText は、ブラウザを開けなかったときの案内。
const openFailedText = "ブラウザを開けませんでした。上の URL をブラウザで開いてください。\n"

// forwardingText は、openFailedText に続けるポート転送の案内。引数は、ポートの番号と待ち受けているアドレス。
// ループバック以外で待ち受けているときは、ユーザーが別の経路で開くつもりなので出さない。
const forwardingText = `qry がリモートで動いている場合は、手元のマシンでポートを転送してから開いてください:
  ssh -L %d:%s <接続先>
ポートを固定するには --port または環境変数 QRY_PORT を指定します。
`

// Run は qry を実行し、終了コードを返す。
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	// 制限時間は起動時から数えるので、質問票を読むのを待つ間も含める。
	started := time.Now()
	opts, err := parseOptions(args)
	if errors.Is(err, pflag.ErrHelp) {
		fmt.Fprint(stdout, helpText)
		return 0
	}
	if err != nil {
		return usageError(stderr, err)
	}
	if opts.version {
		fmt.Fprintln(stdout, versionText())
		return 0
	}
	var deadline time.Time
	if opts.timeout > 0 {
		deadline = started.Add(opts.timeout)
	}
	sess := session.New(deadline)
	finishOnInterruption(sess)
	q, err := waitQuestionnaire(sess, opts, stdin)
	if err != nil {
		return usageError(stderr, err)
	}
	outcome, err := runSession(sess, q, opts, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "エラー: %v\n", err)
		return exitRuntimeError
	}
	if outcome.Status == session.Interrupted {
		fmt.Fprintf(stderr, "中断されました（%s）。回答は送信されていません。\n", interruptions[outcome.Signal])
		return exitInterruptedBase + int(outcome.Signal)
	}
	if err := result.Write(stdout, outcome); err != nil {
		fmt.Fprintf(stderr, "エラー: 結果を出力できません: %v\n", err)
		return exitRuntimeError
	}
	return exitCodes[outcome.Status]
}

func usageError(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "エラー: %v\n使い方は qry --help で確かめられます。\n", err)
	return exitUsageError
}

// finishOnInterruption は、シグナルが届いたらセッションを中断で終える。
// 先に別の終わり方を受け付けていれば、そちらが有効になる。
func finishOnInterruption(sess *session.Session) {
	// 受け取るのはやめない。終わった後に届いたシグナルで、結果を出す前に止まらないようにするため。
	signals := make(chan os.Signal, 1)
	for sig := range interruptions {
		signal.Notify(signals, sig)
	}
	go func() {
		sig := <-signals
		sess.Finish(session.Outcome{Status: session.Interrupted, Signal: sig.(syscall.Signal)})
	}()
}

// waitQuestionnaire は、質問票を読み終えるかセッションが終わるまで待つ。stdin が閉じなくても、
// 時間切れと中断で終われるようにする。先にセッションが終わったときは、空の質問票を返す。
func waitQuestionnaire(sess *session.Session, opts options, stdin io.Reader) (questionnaire.Questionnaire, error) {
	type loaded struct {
		questionnaire questionnaire.Questionnaire
		err           error
	}
	done := make(chan loaded, 1)
	go func() {
		q, err := opts.loadQuestionnaire(stdin)
		done <- loaded{q, err}
	}()
	select {
	case l := <-done:
		return l.questionnaire, l.err
	case <-sess.Done():
		return questionnaire.Questionnaire{}, nil
	}
}

// runSession は、質問票をブラウザに出し、セッションが終わるまで待つ。
func runSession(sess *session.Session, q questionnaire.Questionnaire, opts options, stderr io.Writer) (session.Outcome, error) {
	select {
	case <-sess.Done():
		// 質問票を読む間に終わった。もう答えられないので、画面は開かない。
		return sess.Outcome(), nil
	default:
	}
	srv, err := server.Start(q, sess, opts.host, opts.port)
	if errors.Is(err, syscall.EADDRINUSE) && opts.port != 0 {
		return session.Outcome{}, fmt.Errorf("ポート %d は使用中です。別の qry が回答待ちの可能性があります", opts.port)
	}
	if errors.Is(err, syscall.EADDRNOTAVAIL) {
		return session.Outcome{}, fmt.Errorf("%s で待ち受けられません。このマシンのアドレスを指定してください", opts.host)
	}
	if err != nil {
		return session.Outcome{}, fmt.Errorf("サーバーを起動できません: %w", err)
	}
	defer srv.Stop()

	fmt.Fprintf(stderr, "質問票: %s\n", srv.URL())
	if !opts.host.IsLoopback() {
		fmt.Fprintf(stderr, exposedText, opts.host)
	}
	opened := make(chan error, 1)
	if !opts.noOpen {
		go func() { opened <- browser.Open(srv.URL()) }()
	}

	for {
		select {
		case <-sess.Done():
			return sess.Outcome(), nil
		case err := <-srv.Failed():
			return session.Outcome{}, fmt.Errorf("サーバーが止まりました: %w", err)
		case err := <-opened:
			// 手元で開けばよいので、開けなくても待ち続ける。
			if err != nil {
				fmt.Fprint(stderr, openFailedText)
				if opts.host.IsLoopback() {
					target := net.JoinHostPort(opts.host.String(), strconv.Itoa(srv.Port()))
					fmt.Fprintf(stderr, forwardingText, srv.Port(), target)
				}
			}
		}
	}
}
