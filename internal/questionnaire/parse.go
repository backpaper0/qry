package questionnaire

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// Parse は、構造化形式の JSON から質問票を作る。質問票に問題があれば、すべてをまとめたエラーを返す。
func Parse(data []byte) (Questionnaire, error) {
	// 型の違う値や未知のフィールドもまとめて報告できるよう、構造体に直接は変換しない。
	var doc any
	if err := json.Unmarshal(data, &doc); err != nil {
		return Questionnaire{}, describeSyntaxError(data, err)
	}
	var ps problems
	root, ok := newObject(&ps, "", doc, "title", "description", "questions")
	if !ok {
		return Questionnaire{}, errors.New("質問票は JSON のオブジェクトで指定してください")
	}
	q := parseQuestionnaire(root)
	if err := ps.err(); err != nil {
		return Questionnaire{}, err
	}
	return q, nil
}

// describeSyntaxError は、JSON の文法の誤りに行の番号を添える。
func describeSyntaxError(data []byte, err error) error {
	var syntax *json.SyntaxError
	if !errors.As(err, &syntax) {
		return fmt.Errorf("質問票を JSON として解釈できません: %w", err)
	}
	// Offset は、誤りのある文字までを読んだバイト数。
	before := data[:min(max(syntax.Offset-1, 0), int64(len(data)))]
	line := bytes.Count(before, []byte("\n")) + 1
	return fmt.Errorf("質問票を JSON として解釈できません（%d 行目）: %w", line, err)
}

func parseQuestionnaire(o object) Questionnaire {
	var q Questionnaire
	q.Title, _ = o.string("title")
	q.Description, _ = o.string("description")
	ids := map[string]string{} // id から、それを最初に使った質問の位置を引く。
	for i, v := range o.requiredList("questions") {
		position := fmt.Sprintf("%s[%d]", o.at("questions"), i)
		in, ok := newObject(o.problems, position, v, "id", "type", "question", "options", "other")
		if !ok {
			o.problems.add(position, "オブジェクトで指定してください")
			continue
		}
		q.Questions = append(q.Questions, parseQuestion(in, defaultID(i), ids))
	}
	return q
}

func parseQuestion(o object, defaultID string, ids map[string]string) Question {
	q := Question{ID: parseID(o, defaultID, ids)}
	q.Type = parseType(o)
	q.Text = o.requiredText("question")
	if q.Type == Text {
		for _, name := range []string{"options", "other"} {
			if o.has(name) {
				o.problems.add(o.at(name), "type が text の質問には指定できません")
			}
		}
		return q
	}
	other, ok := o.bool("other")
	q.Other = other || !ok && !o.has("other")
	// type が誤っていても、書かれた選択肢の問題は一緒に報告する。
	if q.Type != "" || o.has("options") {
		q.Options = parseOptions(o, q.Type, q.Other)
	}
	return q
}

// parseID は、質問の id を返す。省略されていれば defaultID で補う。
func parseID(o object, defaultID string, ids map[string]string) string {
	id, ok := o.string("id")
	if !ok {
		if o.has("id") {
			return "" // 型の誤りは報告済み。補完した id で重複を調べない。
		}
		id = defaultID
	}
	if first, used := ids[id]; used {
		if ok {
			o.problems.add(o.at("id"), "%q は %s の id と重複しています", id, first)
		} else {
			o.problems.add(o.at("id"), "省略したため補った %q が、%s の id と重複しています", id, first)
		}
		return id
	}
	ids[id] = o.position
	return id
}

// parseType は、質問の種類を返す。正しく指定されていなければ空を返す。
func parseType(o object) Type {
	if !o.has("type") {
		o.problems.add(o.at("type"), "必須です。text, single, multiple のいずれかを指定してください")
		return ""
	}
	s, _ := o.fields["type"].(string)
	switch t := Type(s); t {
	case Text, Single, Multiple:
		return t
	}
	o.problems.add(o.at("type"), "text, single, multiple のいずれかを指定してください")
	return ""
}

func parseOptions(o object, questionType Type, other bool) []Option {
	var options []Option
	labels := map[string]string{} // label から、それを最初に使った選択肢の位置を引く。
	recommended := ""             // 最初の推奨の位置
	for i, v := range o.requiredList("options") {
		position := fmt.Sprintf("%s[%d]", o.at("options"), i)
		option, labelPosition := parseOption(o.problems, position, v)
		options = append(options, option)

		if first, used := labels[option.Label]; used {
			o.problems.add(labelPosition, "%q は %s と重複しています", option.Label, first)
		} else if !isBlank(option.Label) {
			labels[option.Label] = position
		}
		if other && option.Label == otherLabel {
			o.problems.add(labelPosition, "自動で付く「%s」と重なります。この選択肢を消すか、質問に \"other\": false を指定してください", otherLabel)
		}
		if option.Recommended && questionType == Single {
			if recommended != "" {
				o.problems.add(position+".recommended", "type が single の質問の推奨は 1 つまでです。%s も推奨です", recommended)
			} else {
				recommended = position
			}
		}
	}
	return options
}

// otherLabel は、画面で「その他」に付く名前。
const otherLabel = "その他"

// parseOption は、選択肢と、その label の位置を返す。label だけの文字列で書いた選択肢も受け付ける。
func parseOption(ps *problems, position string, v any) (option Option, labelPosition string) {
	if label, ok := v.(string); ok {
		if isBlank(label) {
			ps.add(position, "空にできません")
		}
		return Option{Label: label}, position
	}
	o, ok := newObject(ps, position, v, "label", "description", "recommended")
	if !ok {
		ps.add(position, "文字列かオブジェクトで指定してください")
		return Option{}, position
	}
	option.Label = o.requiredText("label")
	option.Description, _ = o.string("description")
	option.Recommended, _ = o.bool("recommended")
	return option, o.at("label")
}
