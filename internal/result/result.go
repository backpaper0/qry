// Package result は、セッションの結果を呼び出し元が読む JSON にする。
package result

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"

	"github.com/backpaper0/qry/internal/questionnaire"
	"github.com/backpaper0/qry/internal/session"
)

type document struct {
	Status  session.Status `json:"status"`
	Answers []any          `json:"answers,omitempty"`
}

type textAnswer struct {
	ID       string             `json:"id"`
	Question string             `json:"question"`
	Type     questionnaire.Type `json:"type"`
	Text     string             `json:"text"`
}

// choiceAnswer は、単一選択と複数選択の回答。
type choiceAnswer struct {
	ID       string             `json:"id"`
	Question string             `json:"question"`
	Type     questionnaire.Type `json:"type"`
	Selected []string           `json:"selected"`
	Other    *string            `json:"other"`
}

// Write は、結果の JSON を w に書く。
func Write(w io.Writer, o session.Outcome) error {
	doc := document{Status: o.Status}
	for _, a := range o.Answers {
		doc.Answers = append(doc.Answers, answerJSON(a))
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return err
	}
	_, err := unescapeSeparators.WriteString(w, buf.String())
	return err
}

// unescapeSeparators は、encoding/json が必ずエスケープする U+2028 と U+2029 を元の文字に戻す。
// 先頭の組で「\\」を読み飛ばすので、ユーザーが「\u2028」と書いた文章（JSON では「\\u2028」）は変わらない。
var unescapeSeparators = strings.NewReplacer(`\\`, `\\`, `\u2028`, "\u2028", `\u2029`, "\u2029")

func answerJSON(a questionnaire.Answer) any {
	q := a.Question
	if q.Type == questionnaire.Text {
		return textAnswer{ID: q.ID, Question: q.Text, Type: q.Type, Text: a.Text}
	}
	return choiceAnswer{ID: q.ID, Question: q.Text, Type: q.Type, Selected: a.Selected, Other: a.Other}
}
