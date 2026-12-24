package questionnaire

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// describeSyntaxError は、JSON の文法の誤りを、行の番号を添えた日本語にする。
func describeSyntaxError(data []byte, err error) error {
	const prefix = "質問票を JSON として解釈できません"
	if len(bytes.TrimSpace(data)) == 0 {
		return errors.New(prefix + ": 内容が空です")
	}
	var syntax *json.SyntaxError
	if !errors.As(err, &syntax) {
		return fmt.Errorf("%s: %w", prefix, err)
	}
	// Offset は、誤りのある文字までを読んだバイト数。複数バイトの文字では、途中を指すことがある。
	at := int(min(max(syntax.Offset-1, 0), int64(len(data)-1)))
	for at > 0 && !utf8.RuneStart(data[at]) {
		at--
	}
	line := bytes.Count(data[:at], []byte("\n")) + 1
	char, _ := utf8.DecodeRune(data[at:])
	if reason := syntaxReason(syntax.Error(), char); reason != "" {
		return fmt.Errorf("%s（%d 行目）: %s", prefix, line, reason)
	}
	return fmt.Errorf("%s（%d 行目）: %w", prefix, line, err)
}

// syntaxReason は、encoding/json の英語のメッセージのうち、よくあるものを日本語にする。
// char は誤りのある文字。知らないメッセージには空を返す。
func syntaxReason(message string, char rune) string {
	name := string(char)
	if !unicode.IsPrint(char) {
		// 先頭の BOM（U+FEFF）など、見えない文字。
		name = fmt.Sprintf("%U", char)
	}
	switch has := func(s string) bool { return strings.Contains(message, s) }; {
	case has("unexpected end"):
		return "途中で終わっています"
	case has("after top-level value"):
		return fmt.Sprintf("質問票の後に余分な「%s」があります", name)
	case has("after object key:value pair"), has("after array element"):
		return fmt.Sprintf("「%s」の前に「,」か閉じるかっこが必要です", name)
	case has("after object key"):
		return fmt.Sprintf("フィールド名の後の「%s」の前に「:」が必要です", name)
	case has("looking for beginning of object key"):
		return fmt.Sprintf("フィールド名を「\"」で始める位置に「%s」があります", name)
	case has("looking for beginning of value"):
		return fmt.Sprintf("値を書く位置に「%s」があります", name)
	case has("in string") && char == '\n':
		return `文字列の中に改行をそのまま書けません。\n と書いてください`
	case has("in string") && has("escape"):
		return `文字列の中の「\」の使い方が誤っています。「\」そのものは \\ と書いてください`
	}
	return ""
}
