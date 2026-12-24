package e2e

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestBarShowsUnansweredQuestions(t *testing.T) {
	t.Parallel()
	page := openPage(t, startJSON(t, `{"questions": [
		{"type": "text", "question": "名前は？"},
		{"type": "single", "question": "どの DB を使いますか？", "options": ["PostgreSQL"]},
		{"type": "multiple", "question": "必要な機能は？", "options": ["検索"]}
	]}`).url())
	assertUnanswered := func(want ...bool) {
		t.Helper()
		for i, name := range []string{"未回答の質問 1 へ移動", "未回答の質問 2 へ移動", "未回答の質問 3 へ移動"} {
			if got := page.has("button", name); got != want[i] {
				t.Errorf("「%s」がある = %v, want %v", name, got, want[i])
			}
		}
	}

	assertUnanswered(true, true, true)
	page.fill("名前は？", " \n　")
	assertUnanswered(true, true, true)
	page.fill("名前は？", "うらがみ")
	assertUnanswered(false, true, true)
	page.click("radio", "PostgreSQL")
	assertUnanswered(false, false, true)
	page.click("checkbox", "検索")
	assertUnanswered(false, false, false)
	page.waitText("すべて回答しました")

	page.click("checkbox", "検索")
	assertUnanswered(false, false, true)
	page.within("group", "必要な機能は？").click("checkbox", "その他")
	assertUnanswered(false, false, true)
	page.within("group", "必要な機能は？").fill("その他の内容", "印刷")
	assertUnanswered(false, false, false)
}

func TestBarMovesToUnansweredQuestion(t *testing.T) {
	t.Parallel()
	qry := startQuestions(t, "質問A", "質問B", "質問C", "質問D", "質問E", "質問F", "質問G", "質問H")
	page := openPage(t, qry.url())
	page.setWidth(720)
	if page.inView("textbox", "質問H") {
		t.Fatal("最後の質問が最初から見えていて、移動を確かめられない")
	}

	page.click("button", "未回答の質問 8 へ移動")
	if !page.inView("textbox", "質問H") {
		t.Error("質問 8 へ移動していない")
	}
	// バーは固定されていて、どこにいても押せる。
	if !page.inView("button", "送信") {
		t.Error("送信ボタンが見えない")
	}
	page.typeText("最後の回答")
	if page.has("button", "未回答の質問 8 へ移動") {
		t.Error("移動した質問にそのまま入力できない")
	}
	page.click("button", "未回答の質問 1 へ移動")
	if !page.inView("textbox", "質問A") {
		t.Error("質問 1 へ移動していない")
	}
}

func TestSingleQuestionBarHasNoNumber(t *testing.T) {
	t.Parallel()
	page := openPage(t, startQuestions(t, "名前は？").url())

	page.waitText("未回答")
	if page.has("button", "未回答の質問 1 へ移動") {
		t.Error("番号のない質問票に番号が出ている")
	}
	page.fill("名前は？", "うらがみ")
	page.waitText("すべて回答しました")
}

func TestSubmitHighlightsUnansweredQuestions(t *testing.T) {
	t.Parallel()
	qry := startJSON(t, `{"questions": [
		{"type": "text", "question": "名前は？"},
		{"type": "single", "question": "どの DB を使いますか？", "options": ["PostgreSQL"]},
		{"type": "multiple", "question": "必要な機能は？", "options": ["検索"]},
		{"type": "text", "question": "ほかに制約は？"},
		{"type": "text", "question": "期限は？"}
	]}`)
	page := openPage(t, qry.url())
	page.setWidth(720)
	const (
		enter  = "回答を入力してください"
		choose = "選択してください"
		other  = "「その他」の内容を入力してください"
	)
	// 質問ごとに、枠と背景色で強調されているかを調べる。
	assertHighlighted := func(want ...bool) {
		t.Helper()
		got := eval[[]bool](page, `[...document.querySelectorAll("section")].map((section) => {
			const style = getComputedStyle(section);
			return parseFloat(style.borderLeftWidth) > 0 && style.backgroundColor !== "rgba(0, 0, 0, 0)";
		})`)
		if !slices.Equal(got, want) {
			t.Errorf("強調 = %v, want %v", got, want)
		}
	}
	assertReasons := func(want ...string) {
		t.Helper()
		got := regexp.MustCompile(`.*してください`).FindAllString(page.text(), -1)
		if !slices.Equal(got, want) {
			t.Errorf("理由 = %q, want %q", got, want)
		}
	}

	page.fill("名前は？", "うらがみ")
	page.fill("期限は？", " \n")
	page.within("group", "必要な機能は？").click("checkbox", "その他")
	assertHighlighted(false, false, false, false, false)
	assertReasons()

	page.click("button", "送信")
	assertHighlighted(false, true, true, true, true)
	assertReasons(choose, other, enter, enter)
	if !page.inView("radio", "PostgreSQL") {
		t.Error("最初の未回答へ移動していない")
	}

	page.click("radio", "PostgreSQL")
	assertHighlighted(false, false, true, true, true)
	assertReasons(other, enter, enter)
	features := page.within("group", "必要な機能は？")
	features.click("checkbox", "その他")
	assertReasons(choose, enter, enter)
	features.click("checkbox", "検索")
	assertHighlighted(false, false, false, true, true)
	page.fill("ほかに制約は？", "なし")
	assertHighlighted(false, false, false, false, true)

	// 送信ボタンは押せるままで、次に残っている未回答へ移る。
	page.click("button", "送信")
	page.typeText("年内")
	assertHighlighted(false, false, false, false, false)
	assertReasons()
	page.click("button", "送信")
	if got := qry.wait(); got.ExitCode != 0 || !strings.Contains(got.Stdout, "年内") {
		t.Errorf("最初の未回答に入力できなかった: %+v", got)
	}
}

func TestNoFieldIsFocusedAtFirst(t *testing.T) {
	t.Parallel()
	page := openPage(t, startQuestions(t, "名前は？").url())

	page.waitText("未回答")
	if !eval[bool](page, "document.activeElement === document.body") {
		t.Error("開いただけでフォーカスが移っている")
	}
}
