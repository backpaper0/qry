// Package questionnaire は、呼び出し元が渡す質問票と、それに対する回答を表す。
package questionnaire

import (
	"fmt"
	"strconv"
)

// Type は質問の種類。値は質問票と結果の JSON の type と同じ。
type Type string

const (
	Text     Type = "text"
	Single   Type = "single"
	Multiple Type = "multiple"
)

// Questionnaire は、id の補完などを済ませた質問票。
type Questionnaire struct {
	// Title と Description は、省略されていれば空。
	Title       string
	Description string
	Questions   []Question
}

type Question struct {
	ID   string
	Type Type
	// Text は質問文。呼び出し元が書いたまま持つ。
	Text string
	// Options は選択肢。自由記述では空。
	Options []Option
	// Other は、選択肢の最後に「その他」を出すか。自由記述では使わない。
	Other bool
}

// Option は、呼び出し元が用意した選択肢。
type Option struct {
	Label string
	// Description は補足説明。省略されていれば空。
	Description string
	// Recommended は、呼び出し元が勧めるという印。選択済みにはしない。
	Recommended bool
}

// FromTexts は、質問文だけを並べた簡易形式から、自由記述の質問票を作る。
// 質問文に問題があれば、すべてをまとめたエラーを返す。
func FromTexts(texts []string) (Questionnaire, error) {
	var q Questionnaire
	var ps problems
	for i, text := range texts {
		if isBlank(text) {
			ps.add(fmt.Sprintf("質問 %d", i+1), "空にできません")
		}
		q.Questions = append(q.Questions, Question{ID: defaultID(i), Type: Text, Text: text})
	}
	if err := ps.err(); err != nil {
		return Questionnaire{}, err
	}
	return q, nil
}

// defaultID は、id を省略した質問の id を質問票内の位置（0 始まり）から決める。
func defaultID(index int) string {
	return "q" + strconv.Itoa(index+1)
}
