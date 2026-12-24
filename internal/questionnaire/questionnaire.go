// Package questionnaire は、呼び出し元が渡す質問票と、それに対する回答を表す。
package questionnaire

import "strconv"

// Type は質問の種類。値は質問票と結果の JSON の type と同じ。
type Type string

const Text Type = "text"

// Questionnaire は、id の補完などを済ませた質問票。
type Questionnaire struct {
	Questions []Question
}

type Question struct {
	ID   string
	Type Type
	// Text は質問文。呼び出し元が書いたまま持つ。
	Text string
}

// FromTexts は、質問文だけを並べた簡易形式から、自由記述の質問票を作る。
func FromTexts(texts []string) Questionnaire {
	var q Questionnaire
	for i, text := range texts {
		q.Questions = append(q.Questions, Question{ID: defaultID(i), Type: Text, Text: text})
	}
	return q
}

// defaultID は、id を省略した質問の id を質問票内の位置（0 始まり）から決める。
func defaultID(index int) string {
	return "q" + strconv.Itoa(index+1)
}
