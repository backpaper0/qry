package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/pflag"

	"github.com/backpaper0/qry/internal/questionnaire"
)

// options は、引数から決まる 1 回の起動の内容。
type options struct {
	// version が true なら、版を出すだけで終わる。
	version       bool
	questionnaire questionnaire.Questionnaire
}

// parseOptions は引数を解釈する。返すエラーはすべて呼び出し元の誤り（終了コード 2）。
func parseOptions(args []string) (options, error) {
	flags := pflag.NewFlagSet("qry", pflag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.Usage = func() {}
	version := flags.Bool("version", false, "")
	if err := flags.Parse(args); err != nil {
		return options{}, describeFlagError(err)
	}
	if *version {
		return options{version: true}, nil
	}
	if flags.NArg() == 0 {
		return options{}, errors.New("質問がありません")
	}
	return options{questionnaire: questionnaire.FromTexts(flags.Args())}, nil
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
	if errors.Is(err, pflag.ErrHelp) {
		return err
	}
	return fmt.Errorf("オプションを解釈できません: %w", err)
}
