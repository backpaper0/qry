package questionnaire

import (
	"encoding/json"
	"fmt"
)

// 構造化形式の JSON の形。書き方の違い（省略、文字列だけの選択肢）は normalize でなくす。
type (
	questionnaireJSON struct {
		Title       string         `json:"title"`
		Description string         `json:"description"`
		Questions   []questionJSON `json:"questions"`
	}
	questionJSON struct {
		ID       *string      `json:"id"`
		Type     Type         `json:"type"`
		Question string       `json:"question"`
		Options  []optionJSON `json:"options"`
		Other    *bool        `json:"other"`
	}
	optionJSON struct {
		Label       string `json:"label"`
		Description string `json:"description"`
		Recommended bool   `json:"recommended"`
	}
)

// Parse は、構造化形式の JSON から質問票を作る。
func Parse(data []byte) (Questionnaire, error) {
	var doc questionnaireJSON
	if err := json.Unmarshal(data, &doc); err != nil {
		return Questionnaire{}, fmt.Errorf("質問票を JSON として解釈できません: %w", err)
	}
	return doc.normalize(), nil
}

func (doc questionnaireJSON) normalize() Questionnaire {
	q := Questionnaire{Title: doc.Title, Description: doc.Description}
	for i, in := range doc.Questions {
		question := Question{ID: defaultID(i), Type: in.Type, Text: in.Question}
		if in.ID != nil {
			question.ID = *in.ID
		}
		if in.Type != Text {
			question.Other = in.Other == nil || *in.Other
		}
		for _, option := range in.Options {
			question.Options = append(question.Options, Option(option))
		}
		q.Questions = append(q.Questions, question)
	}
	return q
}

// UnmarshalJSON は、label だけの文字列で書いた選択肢も受け付ける。
func (o *optionJSON) UnmarshalJSON(data []byte) error {
	if data[0] == '"' {
		return json.Unmarshal(data, &o.Label)
	}
	type object optionJSON // UnmarshalJSON を引き継がない型にして、再帰を避ける。
	return json.Unmarshal(data, (*object)(o))
}
