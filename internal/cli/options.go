package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"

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
}

// parseOptions は引数を解釈する。返すエラーはすべて呼び出し元の誤り（終了コード 2）。
func parseOptions(args []string) (options, error) {
	flags := pflag.NewFlagSet("qry", pflag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.Usage = func() {}
	version := flags.Bool("version", false, "")
	port := flags.String("port", "", "")
	noOpen := flags.Bool("no-open", false, "")
	if err := flags.Parse(args); err != nil {
		return options{}, describeFlagError(err)
	}
	if *version {
		return options{version: true}, nil
	}
	if flags.NArg() == 0 {
		return options{}, errors.New("質問がありません")
	}
	opts := options{questionnaire: questionnaire.FromTexts(flags.Args()), noOpen: *noOpen}
	var err error
	if flags.Changed("port") {
		opts.port, err = parsePort("--port", *port)
	} else if env := os.Getenv("QRY_PORT"); env != "" {
		opts.port, err = parsePort("環境変数 QRY_PORT", env)
	}
	if err != nil {
		return options{}, err
	}
	return opts, nil
}

// parsePort は、source で指定されたポートの番号を解釈する。
func parsePort(source, value string) (int, error) {
	port, err := strconv.ParseUint(value, 10, 16)
	if err != nil || port == 0 {
		return 0, fmt.Errorf("%s には 1 から 65535 までの番号を指定してください: %q", source, value)
	}
	return int(port), nil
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
