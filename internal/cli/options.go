package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/spf13/pflag"

	"github.com/backpaper0/qry/internal/questionnaire"
)

// options は、引数から決まる 1 回の起動の内容。
type options struct {
	// version が true なら、版を出すだけで終わる。
	version       bool
	questionnaire questionnaire.Questionnaire
	// port は固定するポート。0 なら空いているポートを使う。
	port int
	// noOpen なら、ブラウザを自動で開かない。
	noOpen bool
	// timeout は制限時間。0 なら無制限。
	timeout time.Duration
}

// parseOptions は引数を解釈し、質問票を読み込む。返すエラーはすべて呼び出し元の誤り（終了コード 2）。
func parseOptions(args []string, stdin io.Reader) (options, error) {
	flags := pflag.NewFlagSet("qry", pflag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.Usage = func() {}
	file := flags.StringP("file", "f", "", "")
	version := flags.Bool("version", false, "")
	port := flags.String("port", "", "")
	noOpen := flags.Bool("no-open", false, "")
	timeout := flags.String("timeout", "", "")
	if err := flags.Parse(args); err != nil {
		return options{}, describeFlagError(err)
	}
	if *version {
		return options{version: true}, nil
	}
	opts := options{noOpen: *noOpen}
	var err error
	if flags.Changed("file") && flags.NArg() > 0 {
		err = errors.New("質問を並べる形式と -f は併用できません。どちらか一方にしてください")
	} else if flags.Changed("file") {
		opts.questionnaire, err = readQuestionnaire(*file, stdin)
	} else if flags.NArg() == 0 {
		err = errors.New("質問がありません")
	} else {
		opts.questionnaire, err = questionnaire.FromTexts(flags.Args())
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

// parsePort は、source で指定されたポートの番号を解釈する。
func parsePort(source, value string) (int, error) {
	port, err := strconv.ParseUint(value, 10, 16)
	if err != nil || port == 0 {
		return 0, fmt.Errorf("%s には 1 から 65535 までの番号を指定してください: %q", source, value)
	}
	return int(port), nil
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
		return questionnaire.Questionnaire{}, fmt.Errorf("質問票を読めません: %w", err)
	}
	return questionnaire.Parse(data)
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
	if errors.Is(err, pflag.ErrHelp) {
		return err
	}
	return fmt.Errorf("オプションを解釈できません: %w", err)
}
