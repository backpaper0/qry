package questionnaire

import (
	"fmt"
	"strings"
)

// Input は、ユーザーが 1 つの質問に入力した内容。画面から届いたままの形。
type Input struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// Answer は、質問と、それに対して確定した答えの組。
type Answer struct {
	Question Question
	Text     string
}

// Answer は、入力を質問票の順に並べた回答にする。答えのない質問があればエラーを返す。
// 空白と改行だけの文章も答えとはみなさない。
func (q Questionnaire) Answer(inputs []Input) ([]Answer, error) {
	byID := make(map[string]Input, len(inputs))
	for _, in := range inputs {
		byID[in.ID] = in
	}
	answers := make([]Answer, 0, len(q.Questions))
	for _, question := range q.Questions {
		in := byID[question.ID]
		if strings.TrimSpace(in.Text) == "" {
			return nil, fmt.Errorf("質問 %s の回答がありません", question.ID)
		}
		answers = append(answers, Answer{Question: question, Text: normalizeNewlines(in.Text)})
	}
	return answers, nil
}

func normalizeNewlines(s string) string {
	return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s)
}
