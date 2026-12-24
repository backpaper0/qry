package e2e

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAllProblemsAreReportedAtOnceWithPositions(t *testing.T) {
	t.Parallel()
	got := assertInputError(t, command{Args: []string{"-f", "-"}, Stdin: `{
		"titel": "DB の選定",
		"questions": [
			{"type": "text", "question": " "},
			{"type": "single", "question": "どの DB を使いますか？", "options": [{"label": ""}, "SQLite", {"label": "MySQL", "recomended": true}]},
			{"type": "choice"}
		]
	}`})

	assertProblems(t, got,
		"titel",
		"questions[0].question",
		"questions[1].options[0].label",
		"questions[1].options[2].recomended",
		"questions[2].type",
		"questions[2].question",
	)
}

func TestInvalidQuestionnaire(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		questionnaire string
		positions     []string
	}{
		"questions がない": {`{}`, []string{"questions"}},
		"questions が空":  {`{"questions": []}`, []string{"questions"}},
		"必須フィールドがない": {
			`{"questions": [{}, {"type": "single", "question": "DB は？"}, {"type": "multiple", "question": "機能は？", "options": [{}]}]}`,
			[]string{"questions[0].type", "questions[0].question", "questions[1].options", "questions[2].options[0].label"},
		},
		"options が空": {
			`{"questions": [{"type": "single", "question": "DB は？", "options": []}]}`,
			[]string{"questions[0].options"},
		},
		"type の大文字と小文字が違う": {
			`{"questions": [{"type": "Text", "question": "名前は？"}]}`,
			[]string{"questions[0].type"},
		},
		"type が誤っていても options の中を調べる": {
			`{"questions": [{"type": "radio", "question": "DB は？", "options": ["", {"label": "a", "recomended": true}]}]}`,
			[]string{"questions[0].type", "questions[0].options[0]", "questions[0].options[1].recomended"},
		},
		"未知のフィールド": {
			`{"questions": [{"type": "text", "Question": "名前は？", "question": "名前は？"}], "timeout": 1}`,
			[]string{"timeout", "questions[0].Question"},
		},
		"空白だけの label": {
			`{"questions": [{"type": "single", "question": "DB は？", "options": [" 　\n", {"label": "\t"}]}]}`,
			[]string{"questions[0].options[0]", "questions[0].options[1].label"},
		},
		"値の型が違う": {
			`{"title": 1, "questions": ["名前は？", {"id": 1, "type": 1, "question": 1}, {"type": "single", "question": "DB は？", "options": [1, {"label": "SQLite", "recommended": "yes"}], "other": "no"}]}`,
			[]string{"title", "questions[0]", "questions[1].id", "questions[1].type", "questions[1].question",
				"questions[2].other", "questions[2].options[0]", "questions[2].options[1].recommended"},
		},
		"明示した id の重複": {
			`{"questions": [{"id": "a", "type": "text", "question": "1"}, {"id": "a", "type": "text", "question": "2"}]}`,
			[]string{"questions[1].id"},
		},
		"補完された id が先の id と衝突する": {
			`{"questions": [{"id": "q2", "type": "text", "question": "1"}, {"type": "text", "question": "2"}]}`,
			[]string{"questions[1].id"},
		},
		"明示した id が先の補完された id と衝突する": {
			`{"questions": [{"type": "text", "question": "1"}, {"id": "q1", "type": "text", "question": "2"}]}`,
			[]string{"questions[1].id"},
		},
		"同じ質問内の label の重複": {
			`{"questions": [{"type": "multiple", "question": "機能は？", "options": ["検索", "印刷", {"label": "検索"}]}]}`,
			[]string{"questions[0].options[2].label"},
		},
		"text への options と other": {
			`{"questions": [{"type": "text", "question": "名前は？", "options": ["a"], "other": false}]}`,
			[]string{"questions[0].options", "questions[0].other"},
		},
		"single での複数の推奨": {
			`{"questions": [{"type": "single", "question": "DB は？", "options": [{"label": "a", "recommended": true}, {"label": "b", "recommended": false}, {"label": "c", "recommended": true}]}]}`,
			[]string{"questions[0].options[2].recommended"},
		},
		"「その他」という選択肢": {
			`{"questions": [{"type": "single", "question": "DB は？", "options": ["その他"]}, {"type": "multiple", "question": "機能は？", "options": [{"label": "その他"}], "other": true}]}`,
			[]string{"questions[0].options[0]", "questions[1].options[0].label"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := assertInputError(t, command{Args: []string{"-f", "-"}, Stdin: tt.questionnaire})
			assertProblems(t, got, tt.positions...)
		})
	}
}

func TestOtherLabelIsAllowedWhenOtherIsDisabled(t *testing.T) {
	t.Parallel()
	page := openPage(t, startJSON(t, `{"questions": [
		{"type": "single", "question": "DB は？", "options": ["その他"], "other": false}
	]}`).url())
	page.find("radio", "その他")
}

func TestSameLabelIsAllowedInDifferentQuestions(t *testing.T) {
	t.Parallel()
	startJSON(t, `{"questions": [
		{"type": "single", "question": "本番の DB は？", "options": ["SQLite"]},
		{"type": "single", "question": "開発の DB は？", "options": ["SQLite"]}
	]}`).url()
}

func TestBlankQuestionsInSimpleForm(t *testing.T) {
	t.Parallel()
	got := assertInputError(t, command{Args: []string{"", "名前は？", " 　\n"}})
	assertProblems(t, got, "質問 1", "質問 3")
}

func TestUnreadableQuestionnaire(t *testing.T) {
	t.Parallel()
	missing, dir := filepath.Join(t.TempDir(), "missing.json"), t.TempDir()
	stdin := func(s string) command { return command{Args: []string{"-f", "-"}, Stdin: s} }
	const invalid = "質問票を JSON として解釈できません"
	for name, tt := range map[string]struct {
		command command
		want    string
	}{
		"ファイルがない":       {command{Args: []string{"-f", missing}}, "質問票を読めません: " + missing + " がありません"},
		"ディレクトリ":        {command{Args: []string{"-f", dir}}, "質問票を読めません: " + dir + " はディレクトリです"},
		"パスが空":          {command{Args: []string{"-f", ""}}, "-f にファイルのパスを指定してください"},
		"入力が空":          {stdin(" \n"), invalid + ": 内容が空です"},
		"途中で終わる":        {stdin("{\n\"questions\": ["), invalid + "（2 行目）: 途中で終わっています"},
		"区切りがない":        {stdin("{\n  \"title\": \"あ\" x\n}"), invalid + "（2 行目）: 「x」の前に「,」か閉じるかっこが必要です"},
		"コロンがない":        {stdin(`{"title" "あ"}`), invalid + "（1 行目）: フィールド名の後の「\"」の前に「:」が必要です"},
		"フィールド名に引用符がない": {stdin(`{title: "あ"}`), invalid + "（1 行目）: フィールド名を「\"」で始める位置に「t」があります"},
		"余分なカンマ":        {stdin("{\"questions\": [\n1,\n]}"), invalid + "（3 行目）: 値を書く位置に「]」があります"},
		"全角の引用符":        {stdin(`{"title": “あ”}`), invalid + "（1 行目）: 値を書く位置に「“」があります"},
		"文字列の中の改行":      {stdin("{\"title\": \"あ\nい\"}"), invalid + "（1 行目）: 文字列の中に改行をそのまま書けません。\\n と書いてください"},
		"先頭の BOM":       {stdin("\ufeff{}"), invalid + "（1 行目）: 値を書く位置に「U+FEFF」があります"},
		"誤ったエスケープ":      {stdin(`{"title": "\d"}`), invalid + "（1 行目）: 文字列の中の「\\」の使い方が誤っています。「\\」そのものは \\\\ と書いてください"},
		"後に余分がある":       {stdin(`{"questions": []} x`), invalid + "（1 行目）: 質問票の後に余分な「x」があります"},
		"オブジェクトでない":     {stdin(`["名前は？"]`), "オブジェクト"},
		"位置引数と -f の併用":  {command{Args: []string{"-f", "-", "名前は？"}, Stdin: `{"questions": [{"type": "text", "question": "名前は？"}]}`}, "-f"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := assertInputError(t, tt.command)
			if !strings.Contains(got.Stderr, tt.want) {
				t.Errorf("stderr に %q がない:\n%s", tt.want, got.Stderr)
			}
		})
	}
}

// assertInputError は、qry がブラウザを開かずに入力エラーで終わることを確かめる。
func assertInputError(t *testing.T, c command) result {
	t.Helper()
	qry := start(t, c)
	got := qry.wait()
	if got.ExitCode != 2 {
		t.Errorf("終了コード = %d, want 2", got.ExitCode)
	}
	if got.Stdout != "" {
		t.Errorf("stdout = %q, want 空", got.Stdout)
	}
	if lines := strings.Split(strings.TrimSuffix(got.Stderr, "\n"), "\n"); !strings.Contains(lines[len(lines)-1], "qry --help") {
		t.Errorf("stderr の末尾で qry --help を案内していない: %q", got.Stderr)
	}
	if _, err := os.Stat(qry.openedLog); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("ブラウザを開いた (err = %v)", err)
	}
	return got
}

// assertProblems は、報告された問題の位置が、過不足なくこの順であることを確かめる。
func assertProblems(t *testing.T, got result, positions ...string) {
	t.Helper()
	var reported []string
	for line := range strings.Lines(got.Stderr) {
		if problem, ok := strings.CutPrefix(line, "  "); ok {
			position, _, _ := strings.Cut(problem, ": ")
			reported = append(reported, position)
		}
	}
	if strings.Join(reported, "\n") != strings.Join(positions, "\n") {
		t.Errorf("報告された位置 = %q, want %q\nstderr:\n%s", reported, positions, got.Stderr)
	}
}
