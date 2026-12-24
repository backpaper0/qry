package cli

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/pflag"

	"github.com/backpaper0/qry/internal/questionnaire"
)

// options は、引数から決まる 1 回の起動の内容。
type options struct {
	questionnaire questionnaire.Questionnaire
}

// parseOptions は引数を解釈し、質問票を読み込む。返すエラーはすべて呼び出し元の誤り（終了コード 2）。
func parseOptions(args []string, stdin io.Reader) (options, error) {
	flags := pflag.NewFlagSet("qry", pflag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.Usage = func() {}
	file := flags.StringP("file", "f", "", "")
	if err := flags.Parse(args); err != nil {
		return options{}, describeFlagError(err)
	}
	if flags.Changed("file") {
		q, err := readQuestionnaire(*file, stdin)
		return options{questionnaire: q}, err
	}
	if flags.NArg() == 0 {
		return options{}, errors.New("質問がありません")
	}
	return options{questionnaire: questionnaire.FromTexts(flags.Args())}, nil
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
	if errors.Is(err, pflag.ErrHelp) {
		return err
	}
	return fmt.Errorf("オプションを解釈できません: %w", err)
}
