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

// Write は、結果の JSON を w に書く。
func Write(w io.Writer, o session.Outcome) error {
	doc := document{Status: o.Status}
	for _, a := range o.Answers {
		doc.Answers = append(doc.Answers, textAnswer{
			ID:       a.Question.ID,
			Question: a.Question.Text,
			Type:     a.Question.Type,
			Text:     a.Text,
		})
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(doc)
}
