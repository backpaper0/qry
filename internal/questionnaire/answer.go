package questionnaire

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Input は、ユーザーが 1 つの質問に入力した内容。画面から届いたままの形。
type Input struct {
	ID string `json:"id"`
	// Text は自由記述の文章。
	Text string `json:"text"`
	// Selected は選んだ選択肢の位置（0 始まり）。順序は問わない。
	Selected []int `json:"selected"`
	// Other は「その他」の内容。「その他」を選んでいなければ nil。
	Other *string `json:"other"`
}

// Answer は、質問と、それに対して確定した答えの組。
type Answer struct {
	Question Question
	// Text は自由記述の答え。
	Text string
	// Selected は、選ばれた選択肢の label を選択肢の定義順に並べたもの。
	Selected []string
	// Other は「その他」の内容。選ばれていなければ nil。
	Other *string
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
		answer, err := question.answer(byID[question.ID])
		if err != nil {
			return nil, fmt.Errorf("質問 %s の%w", question.ID, err)
		}
		answers = append(answers, answer)
	}
	return answers, nil
}

func (q Question) answer(in Input) (Answer, error) {
	if q.Type == Text {
		if isBlank(in.Text) {
			return Answer{}, errNoAnswer
		}
		return Answer{Question: q, Text: normalizeNewlines(in.Text)}, nil
	}
	return q.answerChoice(in)
}

func (q Question) answerChoice(in Input) (Answer, error) {
	answer := Answer{Question: q, Selected: []string{}}
	for i, option := range q.Options {
		if slices.Contains(in.Selected, i) {
			answer.Selected = append(answer.Selected, option.Label)
		}
	}
	count := len(answer.Selected)
	if q.Other && in.Other != nil {
		// ほかの選択肢を選んでいても、「その他」の内容が空なら答えの途中とみなす。
		if isBlank(*in.Other) {
			return Answer{}, errNoAnswer
		}
		other := normalizeNewlines(*in.Other)
		answer.Other = &other
		count++
	}
	switch {
	case count == 0:
		return Answer{}, errNoAnswer
	case count > 1 && q.Type == Single:
		return Answer{}, errors.New("回答が 2 つ以上あります")
	}
	return answer, nil
}

var errNoAnswer = errors.New("回答がありません")

func isBlank(s string) bool { return strings.TrimSpace(s) == "" }

func normalizeNewlines(s string) string {
	return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s)
}
