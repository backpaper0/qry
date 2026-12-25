package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/netip"
	"os"
	"strconv"
	"syscall"
	"time"

	"github.com/spf13/pflag"

	"github.com/backpaper0/qry/internal/questionnaire"
)

// defaultHost は、同じマシンからしかつながらないアドレス。暗号化されない質問と回答が、
// ユーザーの指定なしに外へ出ないようにする。
var defaultHost = netip.MustParseAddr("127.0.0.1")

// options は、引数から決まる 1 回の起動の内容。
type options struct {
	// version が true なら、版を出すだけで終わる。
	version bool
	// structured なら、構造化形式の質問票を file から読む。そうでなければ texts を質問文とする。
	structured bool
	file       string
	texts      []string
	// host は待ち受けるアドレス。
	host netip.Addr
	// port は固定するポート。0 なら空いているポートを使う。
	port int
	// noOpen なら、ブラウザを自動で開かない。
	noOpen bool
	// timeout は制限時間。0 なら無制限。
	timeout time.Duration
}

// parseOptions は引数と環境変数を解釈する。返すエラーはすべて呼び出し元の誤り（終了コード 2）。
// 質問票はまだ読まない。
func parseOptions(args []string) (options, error) {
	flags := pflag.NewFlagSet("qry", pflag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.Usage = func() {}
	file := flags.StringP("file", "f", "", "")
	version := flags.Bool("version", false, "")
	host := flags.String("host", "", "")
	port := flags.String("port", "", "")
	noOpen := flags.Bool("no-open", false, "")
	timeout := flags.String("timeout", "", "")
	if err := flags.Parse(args); err != nil {
		return options{}, describeFlagError(err)
	}
	if *version {
		return options{version: true}, nil
	}
	opts := options{host: defaultHost, noOpen: *noOpen, structured: flags.Changed("file"), file: *file, texts: flags.Args()}
	if opts.structured && len(opts.texts) > 0 {
		return options{}, errors.New("質問を並べる形式と -f は併用できません。どちらか一方にしてください")
	}
	if opts.structured && opts.file == "" {
		return options{}, errors.New("-f にファイルのパスを指定してください")
	}
	if !opts.structured && len(opts.texts) == 0 {
		return options{}, errors.New("質問がありません")
	}
	var err error
	if flags.Changed("host") {
		opts.host, err = parseHost("--host", *host)
	} else if env := os.Getenv("QRY_HOST"); env != "" {
		opts.host, err = parseHost("環境変数 QRY_HOST", env)
	}
	if err != nil {
		return options{}, err
	}
	if flags.Changed("port") {
		opts.port, err = parsePort("--port", *port)
	} else if env := os.Getenv("QRY_PORT"); env != "" {
		opts.port, err = parsePort("環境変数 QRY_PORT", env)
	}
	if err != nil {
		return options{}, err
	}
	if flags.Changed("timeout") {
		opts.timeout, err = parseTimeout(*timeout)
	}
	if err != nil {
		return options{}, err
	}
	return opts, nil
}

// parseTimeout は、--timeout で指定された制限時間を解釈する。
func parseTimeout(value string) (time.Duration, error) {
	timeout, err := time.ParseDuration(value)
	if err != nil || timeout <= 0 {
		return 0, fmt.Errorf("--timeout には 25m や 90s のように、0 より長い時間を指定してください: %q", value)
	}
	return timeout, nil
}

// parseHost は、source で指定された待ち受けるアドレスを解釈する。ホスト名は、名前解決の結果しだいで
// 意図しないアドレスになりうるので受け付けない。ゾーン付きの IPv6 も、ブラウザの URL で使えないので同じ。
func parseHost(source, value string) (netip.Addr, error) {
	host, err := netip.ParseAddr(value)
	if err != nil || host.Zone() != "" {
		return netip.Addr{}, fmt.Errorf("%s には 127.0.0.1 や ::1 のような IP アドレスを指定してください（ホスト名とゾーン付きの IPv6 は不可）: %q", source, value)
	}
	return host.Unmap(), nil
}

// parsePort は、source で指定されたポートの番号を解釈する。
func parsePort(source, value string) (int, error) {
	port, err := strconv.ParseUint(value, 10, 16)
	if err != nil || port == 0 {
		return 0, fmt.Errorf("%s には 1 から 65535 までの番号を指定してください: %q", source, value)
	}
	return int(port), nil
}

// loadQuestionnaire は、オプションに従って質問票を用意する。返すエラーはすべて呼び出し元の誤り（終了コード 2）。
func (o options) loadQuestionnaire(stdin io.Reader) (questionnaire.Questionnaire, error) {
	if o.structured {
		return readQuestionnaire(o.file, stdin)
	}
	return questionnaire.FromTexts(o.texts)
}

// readQuestionnaire は、構造化形式の質問票を path から読む。「-」なら stdin から読む。
func readQuestionnaire(path string, stdin io.Reader) (questionnaire.Questionnaire, error) {
	var data []byte
	var err error
	if path == "-" {
		data, err = io.ReadAll(stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return questionnaire.Questionnaire{}, fmt.Errorf("質問票を読めません: %w", describeReadError(path, err))
	}
	return questionnaire.Parse(data)
}

// describeReadError は、ファイルを読めないよくある原因を日本語にする。
func describeReadError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%s がありません", path)
	case errors.Is(err, fs.ErrPermission):
		return fmt.Errorf("%s を読む権限がありません", path)
	case errors.Is(err, syscall.EISDIR):
		return fmt.Errorf("%s はディレクトリです", path)
	}
	return err
}

// describeFlagError は、pflag の英語のエラーを日本語にする。--help はそのまま返す。
func describeFlagError(err error) error {
	var unknown *pflag.NotExistError
	if errors.As(err, &unknown) {
		name := "--" + unknown.GetSpecifiedName()
		if short := unknown.GetSpecifiedShortnames(); short != "" {
			name = "-" + short
		}
		return fmt.Errorf("%s というオプションはありません。「-」で始まる質問は -- の後に書いてください", name)
	}
	var noValue *pflag.ValueRequiredError
	if errors.As(err, &noValue) {
		name := "--" + noValue.GetSpecifiedName()
		if noValue.GetSpecifiedShortnames() != "" {
			name = "-" + noValue.GetSpecifiedName()
		}
		return fmt.Errorf("%s に値を指定してください", name)
	}
	var invalidValue *pflag.InvalidValueError
	if errors.As(err, &invalidValue) {
		// 値を pflag が解釈するのは、真偽値のオプションだけ。
		return fmt.Errorf("--%s の値は true か false にしてください: %q", invalidValue.GetFlag().Name, invalidValue.GetValue())
	}
	var invalidSyntax *pflag.InvalidSyntaxError
	if errors.As(err, &invalidSyntax) {
		return fmt.Errorf("%s はオプションとして解釈できません", invalidSyntax.GetSpecifiedFlag())
	}
	if errors.Is(err, pflag.ErrHelp) {
		return err
	}
	return fmt.Errorf("オプションを解釈できません: %w", err)
}
