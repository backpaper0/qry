package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQuestionnaireFromFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "questionnaire.json")
	const questionnaire = `{"questions": [{"id": "name", "type": "text", "question": "名前は？"}, {"type": "text", "question": "所属は？"}]}`
	if err := os.WriteFile(path, []byte(questionnaire), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, option := range []string{"-f", "--file"} {
		t.Run(option, func(t *testing.T) {
			t.Parallel()
			qry := start(t, command{Args: []string{option, path}})

			page := openPage(t, qry.url())
			page.fill("名前は？", "うらがみ")
			page.fill("所属は？", "開発部")
			page.click("button", "送信")

			assertSubmitted(t, qry.wait(), `{
  "status": "submitted",
  "answers": [
    {
      "id": "name",
      "question": "名前は？",
      "type": "text",
      "text": "うらがみ"
    },
    {
      "id": "q2",
      "question": "所属は？",
      "type": "text",
      "text": "開発部"
    }
  ]
}
`)
		})
	}
}

func TestFileCanBeCombinedWithOtherOptions(t *testing.T) {
	t.Parallel()
	port := freePort(t)
	qry := start(t, command{
		Args:  []string{"-f", "-", "--port", port},
		Stdin: `{"questions": [{"type": "text", "question": "名前は？"}]}`,
	})

	if got, want := qry.url(), "http://127.0.0.1:"+port+"/"; got != want {
		t.Errorf("URL = %q, want %q", got, want)
	}
}

func TestMixedQuestionTypes(t *testing.T) {
	t.Parallel()
	qry := startJSON(t, `{"questions": [
		{"id": "db", "type": "single", "question": "どの DB を使いますか？", "options": [{"label": "PostgreSQL"}, "SQLite"]},
		{"id": "features", "type": "multiple", "question": "必要な機能は？", "options": ["検索", {"label": "CSV 出力"}, "印刷"]},
		{"type": "text", "question": "ほかに制約は？"}
	]}`)

	page := openPage(t, qry.url())
	page.click("radio", "PostgreSQL")
	page.click("radio", "SQLite")
	// 選んだ順ではなく、選択肢の定義順に返る。
	page.click("checkbox", "印刷")
	page.click("checkbox", "検索")
	page.fill("ほかに制約は？", "特になし")
	page.click("button", "送信")

	assertSubmitted(t, qry.wait(), `{
  "status": "submitted",
  "answers": [
    {
      "id": "db",
      "question": "どの DB を使いますか？",
      "type": "single",
      "selected": [
        "SQLite"
      ],
      "other": null
    },
    {
      "id": "features",
      "question": "必要な機能は？",
      "type": "multiple",
      "selected": [
        "検索",
        "印刷"
      ],
      "other": null
    },
    {
      "id": "q3",
      "question": "ほかに制約は？",
      "type": "text",
      "text": "特になし"
    }
  ]
}
`)
}

func TestTitleAndDescription(t *testing.T) {
	t.Parallel()
	t.Run("title は見出しとタブ名になり、description は見出しの下に出る", func(t *testing.T) {
		t.Parallel()
		page := openPage(t, startJSON(t, `{
			"title": "DB の選定 <1>",
			"description": "検索機能を追加するにあたり、DB を決めます。",
			"questions": [{"type": "text", "question": "名前は？"}]
		}`).url())

		page.find("heading", "DB の選定 <1>")
		if got, want := eval[string](page, "document.title"), "DB の選定 <1> - qry"; got != want {
			t.Errorf("タブ名 = %q, want %q", got, want)
		}
		assertInOrder(t, page.text(), "DB の選定 <1>", "検索機能を追加するにあたり、DB を決めます。", "名前は？")
	})
	t.Run("title がなければ見出しを出さない", func(t *testing.T) {
		t.Parallel()
		page := openPage(t, startJSON(t, `{
			"description": "背景の説明",
			"questions": [{"type": "text", "question": "名前は？"}]
		}`).url())

		page.waitText("背景の説明")
		if got, want := eval[string](page, "document.title"), "qry の質問票"; got != want {
			t.Errorf("タブ名 = %q, want %q", got, want)
		}
		if got := eval[int](page, "document.querySelectorAll('h1').length"); got != 0 {
			t.Error("見出しが出ている")
		}
	})
}

func TestOptionDetails(t *testing.T) {
	t.Parallel()
	page := openPage(t, startJSON(t, `{"questions": [
		{"type": "single", "question": "どの DB を使いますか？", "options": [
			{"label": "PostgreSQL", "description": "本番と同じ <構成>", "recommended": true},
			"SQLite"
		]},
		{"type": "multiple", "question": "必要な機能は？", "options": [
			{"label": "検索", "recommended": true},
			{"label": "印刷", "recommended": true},
			{"label": "CSV 出力", "description": "Excel で開ける"}
		]}
	]}`).url())

	page.find("radio", "PostgreSQL")
	text := page.text()
	assertInOrder(t, text,
		"質問 1 / 2", "PostgreSQL", "推奨", "本番と同じ <構成>", "SQLite",
		"質問 2 / 2", "複数選択可", "検索", "推奨", "印刷", "推奨", "CSV 出力", "Excel で開ける")
	if got := strings.Count(text, "推奨"); got != 3 {
		t.Errorf("「推奨」の数 = %d, want 3:\n%s", got, text)
	}
	if got := strings.Count(text, "複数選択可"); got != 1 {
		t.Errorf("「複数選択可」の数 = %d, want 1:\n%s", got, text)
	}
	if got := eval[int](page, "document.querySelectorAll(':checked').length"); got != 0 {
		t.Errorf("最初から選択済みの選択肢が %d 個ある", got)
	}
}

func TestSingleMultipleChoiceQuestionShowsHintWithoutNumber(t *testing.T) {
	t.Parallel()
	page := openPage(t, startJSON(t, `{"questions": [{"type": "multiple", "question": "必要な機能は？", "options": ["検索"]}]}`).url())

	page.waitText("複数選択可")
	if text := page.text(); strings.Contains(text, "質問 1") {
		t.Errorf("番号が出ている:\n%s", text)
	}
}

func TestOtherIsSelectedByTyping(t *testing.T) {
	t.Parallel()
	qry := startJSON(t, `{"questions": [
		{"id": "db", "type": "single", "question": "どの DB を使いますか？", "options": ["PostgreSQL", "SQLite"]},
		{"id": "features", "type": "multiple", "question": "必要な機能は？", "options": ["検索", "印刷"]}
	]}`)

	page := openPage(t, qry.url())
	assertInOrder(t, page.text(), "PostgreSQL", "SQLite", "その他", "検索", "印刷", "その他")
	db := page.within("radiogroup", "どの DB を使いますか？")
	db.click("radio", "SQLite")
	db.fill("その他の内容", " MySQL <8> ")
	features := page.within("group", "必要な機能は？")
	features.click("checkbox", "印刷")
	features.fill("その他の内容", "CSV 出力")
	page.click("button", "送信")

	assertSubmitted(t, qry.wait(), `{
  "status": "submitted",
  "answers": [
    {
      "id": "db",
      "question": "どの DB を使いますか？",
      "type": "single",
      "selected": [],
      "other": " MySQL <8> "
    },
    {
      "id": "features",
      "question": "必要な機能は？",
      "type": "multiple",
      "selected": [
        "印刷"
      ],
      "other": "CSV 出力"
    }
  ]
}
`)
}

func TestOtherTextIsDroppedWhenNotSelected(t *testing.T) {
	t.Parallel()
	qry := startJSON(t, `{"questions": [{"type": "single", "question": "どの DB を使いますか？", "options": ["PostgreSQL"]}]}`)

	page := openPage(t, qry.url())
	page.fill("その他の内容", "MySQL")
	page.click("radio", "PostgreSQL")
	page.click("button", "送信")

	got := qry.wait()
	assertInOrder(t, got.Stdout, `"selected": [`, `"PostgreSQL"`, `"other": null`)
}

func TestBlankOtherIsUnanswered(t *testing.T) {
	t.Parallel()
	for name, blank := range map[string]string{"空": "", "空白だけ": " 　 "} {
		for _, question := range []struct{ kind, role string }{{"single", "radio"}, {"multiple", "checkbox"}} {
			t.Run(question.kind+"/"+name, func(t *testing.T) {
				t.Parallel()
				qry := startJSON(t, `{"questions": [{"type": "`+question.kind+`", "question": "どの DB を使いますか？", "options": ["PostgreSQL"]}]}`)

				page := openPage(t, qry.url())
				if question.kind == "multiple" {
					// ほかの選択肢を選んでいても、空の「その他」は未回答とみなす。
					page.click("checkbox", "PostgreSQL")
				}
				page.click(question.role, "その他")
				page.fill("その他の内容", blank)
				page.click("button", "送信")
				page.fill("その他の内容", "MySQL")
				page.click("button", "送信")

				got := qry.wait()
				if got.ExitCode != 0 || !strings.Contains(got.Stdout, `MySQL`) {
					t.Errorf("空の「その他」が送信された: %+v", got)
				}
			})
		}
	}
}

func TestOtherCanBeDisabled(t *testing.T) {
	t.Parallel()
	page := openPage(t, startJSON(t, `{"questions": [
		{"type": "single", "question": "どの DB を使いますか？", "options": ["PostgreSQL"], "other": false}
	]}`).url())

	page.find("radio", "PostgreSQL")
	if page.has("radio", "その他") || page.has("textbox", "その他の内容") {
		t.Errorf("「その他」が出ている:\n%s", page.text())
	}
}

func TestNarrowStructuredPageDoesNotScrollHorizontally(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("long", 40)
	page := openPage(t, startJSON(t, `{
		"title": "`+long+`",
		"description": "`+long+`",
		"questions": [
			{"type": "single", "question": "`+long+`", "options": [{"label": "`+long+`", "description": "`+long+`", "recommended": true}]}
		]
	}`).url())

	page.setWidth(360)
	page.find("textbox", "その他の内容")
	if got := eval[int](page, "document.documentElement.scrollWidth"); got > 360 {
		t.Errorf("幅 360px の画面の内容の幅 = %dpx", got)
	}
}

// startJSON は、構造化形式の質問票を stdin から渡して qry を起動する。
func startJSON(t *testing.T, questionnaire string) *process {
	t.Helper()
	return start(t, command{Args: []string{"-f", "-"}, Stdin: questionnaire})
}

func assertSubmitted(t *testing.T, got result, wantStdout string) {
	t.Helper()
	if got.ExitCode != 0 {
		t.Errorf("終了コード = %d, want 0", got.ExitCode)
	}
	if got.Stdout != wantStdout {
		t.Errorf("stdout = %s\nwant %s", got.Stdout, wantStdout)
	}
}
