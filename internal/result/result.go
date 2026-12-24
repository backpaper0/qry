// Package result は、セッションの結果を呼び出し元が読む JSON にする。
package result

import (
	"encoding/json"
	"io"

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
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(doc)
}

func answerJSON(a questionnaire.Answer) any {
	q := a.Question
	if q.Type == questionnaire.Text {
		return textAnswer{ID: q.ID, Question: q.Text, Type: q.Type, Text: a.Text}
	}
	return choiceAnswer{ID: q.ID, Question: q.Text, Type: q.Type, Selected: a.Selected, Other: a.Other}
}
