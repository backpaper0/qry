package e2e

import (
	"encoding/json"
	"testing"
)

// toJSON は、Go の値から質問票の JSON を作る。改行や引用符を含む文章を渡すときに使う。
func toJSON(t *testing.T, questionnaire any) string {
	t.Helper()
	b, err := json.Marshal(questionnaire)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// textQuestion は、自由記述の質問 1 件を返す。
func textQuestion(question string) map[string]any {
	return map[string]any{"type": "text", "question": question}
}
