package questionnaire

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// problems は、質問票で見つかった問題のすべて。呼び出し元が一度で直せるよう、最初の 1 つで止めずに集める。
type problems []problem

type problem struct {
	// position は問題の位置。例: questions[1].options[0].label
	position string
	message  string
}

func (ps *problems) add(position, format string, args ...any) {
	*ps = append(*ps, problem{position, fmt.Sprintf(format, args...)})
}

// err は、問題がなければ nil を返す。
func (ps problems) err() error {
	if len(ps) == 0 {
		return nil
	}
	return ps
}

func (ps problems) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "質問票に %d 件の問題があります。", len(ps))
	for _, p := range ps {
		fmt.Fprintf(&b, "\n  %s: %s", p.position, p.message)
	}
	return b.String()
}

// object は、JSON のオブジェクトから値を取り出し、型が違えば問題として記録する。
// null は、フィールドを省略したものとみなす。
type object struct {
	position string
	fields   map[string]any
	problems *problems
}

// newObject は、known にないフィールドを問題として記録する。value がオブジェクトでなければ false を返す。
func newObject(ps *problems, position string, value any, known ...string) (object, bool) {
	fields, ok := value.(map[string]any)
	if !ok {
		return object{}, false
	}
	o := object{position, fields, ps}
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		if !slices.Contains(known, name) {
			ps.add(o.at(name), "未知のフィールドです。使えるのは %s です", strings.Join(known, ", "))
		}
	}
	return o, true
}

// at は、フィールドの位置を返す。
func (o object) at(name string) string {
	if o.position == "" {
		return name
	}
	return o.position + "." + name
}

func (o object) has(name string) bool { return o.fields[name] != nil }

// value は、フィールドの値を返す。省略されているか、T でなければ false を返す。
func value[T any](o object, name, kind string) (T, bool) {
	v, ok := o.fields[name].(T)
	if !ok && o.has(name) {
		o.problems.add(o.at(name), "%sで指定してください", kind)
	}
	return v, ok
}

func (o object) string(name string) (string, bool) { return value[string](o, name, "文字列") }

func (o object) bool(name string) (bool, bool) { return value[bool](o, name, "true か false ") }

// requiredText は、空白だけではない文字列を返す。
func (o object) requiredText(name string) string {
	if !o.has(name) {
		o.problems.add(o.at(name), "必須です")
		return ""
	}
	s, ok := o.string(name)
	if ok && isBlank(s) {
		o.problems.add(o.at(name), "空にできません")
	}
	return s
}

// requiredList は、1 件以上の要素を持つ配列を返す。
func (o object) requiredList(name string) []any {
	if !o.has(name) {
		o.problems.add(o.at(name), "必須です")
		return nil
	}
	list, ok := value[[]any](o, name, "配列")
	if ok && len(list) == 0 {
		o.problems.add(o.at(name), "1 件以上必要です")
	}
	return list
}
