package e2e

import (
	"context"
	"strings"
	"testing"

	"github.com/chromedp/cdproto/accessibility"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/dom"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

// page は、ユーザーが開いた 1 つのタブ。
//
// 要素は役割（role）とラベル（アクセシブルネーム）で探し、CSS クラスや id には頼らない。
// 操作と検証は、対象が現れるまで待つ。
type page struct {
	t   *testing.T
	ctx context.Context
	// scope は、要素を探す範囲。0 なら画面全体。
	scope cdp.BackendNodeID
}

// openPage は、ほかのテストと Cookie や sessionStorage を共有しない新しいタブで url を開く。
func openPage(t *testing.T, url string) *page {
	t.Helper()
	tab, cancel := chromedp.NewContext(browserContext, chromedp.WithNewBrowserContext())
	t.Cleanup(cancel)
	p := &page{t: t, ctx: tab}
	// 最初の Do に期限付きの context を渡すと、期限とともにタブが閉じる。
	if err := chromedp.Do(tab); err != nil {
		t.Fatalf("タブを開けません: %v", err)
	}
	t.Cleanup(func() {
		if t.Failed() {
			ctx, cancel := context.WithTimeout(tab, waitLimit)
			defer cancel()
			text, _ := chromedp.Run(ctx, chromedp.Evaluate[string]("document.body.innerText"))
			t.Logf("画面:\n%s", text)
		}
	})
	p.navigate(url)
	return p
}

func (p *page) navigate(url string) {
	p.t.Helper()
	p.do(chromedp.Navigate(url))
}

// fill は、ラベルが label の入力欄に、フォーカスしてから text を入力する。
func (p *page) fill(label, text string) {
	p.t.Helper()
	node := p.find("textbox", label)
	p.do(func(ctx context.Context, t *chromedp.Target) (chromedp.Void, error) {
		if _, err := chromedp.Call(ctx, dom.Focus, dom.FocusParams{BackendNodeID: node}); err != nil {
			return chromedp.Void{}, err
		}
		_, err := chromedp.Call(ctx, input.InsertText, input.InsertTextParams{Text: text})
		return chromedp.Void{}, err
	})
}

// click は、役割が role でラベルが name の要素の中央をマウスで押す。
func (p *page) click(role, name string) {
	p.t.Helper()
	node := p.find(role, name)
	p.do(func(ctx context.Context, t *chromedp.Target) (chromedp.Void, error) {
		// 端に見えているだけの要素は下部に固定したバーに隠れていることがあるので、中央まで動かす。
		resolved, err := chromedp.Call(ctx, dom.ResolveNode, dom.ResolveNodeParams{BackendNodeID: node})
		if err != nil {
			return chromedp.Void{}, err
		}
		if _, err := chromedp.Call(ctx, runtime.CallFunctionOn, runtime.CallFunctionOnParams{
			ObjectID:            resolved.Object.ObjectID,
			FunctionDeclaration: `function () { this.scrollIntoView({ block: "center", behavior: "instant" }); }`,
		}); err != nil {
			return chromedp.Void{}, err
		}
		res, err := chromedp.Call(ctx, dom.GetContentQuads, dom.GetContentQuadsParams{BackendNodeID: node})
		if err != nil {
			return chromedp.Void{}, err
		}
		q := res.Quads[0]
		return chromedp.MouseClickXY((q[0]+q[4])/2, (q[1]+q[5])/2)(ctx, t)
	})
}

// within は、役割とラベルが一致する要素の中だけを探す page を返す。
// 同じラベルの要素が質問ごとにあるとき（「その他」など）に使う。
func (p *page) within(role, name string) *page {
	p.t.Helper()
	scoped := *p
	scoped.scope = p.find(role, name)
	return &scoped
}

// find は、役割とラベルが一致する要素がちょうど 1 つになるまで待つ。
func (p *page) find(role, name string) cdp.BackendNodeID {
	p.t.Helper()
	var found []cdp.BackendNodeID
	eventually(p.t, role+"「"+name+"」が 1 つだけある", func() bool {
		found = p.query(role, name)
		return len(found) == 1
	})
	return found[0]
}

// has は、役割とラベルが一致する要素が今あるかを返す。
func (p *page) has(role, name string) bool {
	p.t.Helper()
	return len(p.query(role, name)) > 0
}

func (p *page) query(role, name string) []cdp.BackendNodeID {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(p.ctx, waitLimit)
	defer cancel()
	params := accessibility.QueryAXTreeParams{BackendNodeID: p.scope, Role: role, AccessibleName: name}
	if p.scope == 0 {
		document, err := chromedp.Call(ctx, runtime.Evaluate, runtime.EvaluateParams{Expression: "document"})
		if err != nil {
			p.t.Fatal(err)
		}
		params.ObjectID = document.Result.ObjectID
	}
	res, err := chromedp.Call(ctx, accessibility.QueryAXTree, params)
	if err != nil {
		p.t.Fatal(err)
	}
	var nodes []cdp.BackendNodeID
	for _, n := range res.Nodes {
		if !n.Ignored {
			nodes = append(nodes, n.BackendDOMNodeID)
		}
	}
	return nodes
}

// text は、画面に見えている文字を返す。
func (p *page) text() string {
	p.t.Helper()
	return eval[string](p, "document.body.innerText")
}

// waitText は、text が画面に見えるまで待つ。
func (p *page) waitText(text string) {
	p.t.Helper()
	eventually(p.t, "画面に「"+text+"」が出る", func() bool {
		return strings.Contains(p.text(), text)
	})
}

// assertInOrder は、wants が text の中にこの順で出ていることを確かめる。
func assertInOrder(t *testing.T, text string, wants ...string) {
	t.Helper()
	rest := text
	for _, want := range wants {
		_, after, ok := strings.Cut(rest, want)
		if !ok {
			t.Fatalf("%q が順番どおりに出ていない:\n%s", want, text)
		}
		rest = after
	}
}

// setWidth は、ウィンドウの内側の幅を変える。
func (p *page) setWidth(width int64) {
	p.t.Helper()
	p.do(chromedp.EmulateViewport(width, 740))
}

// setColorScheme は、OS の配色の設定を "light" か "dark" にする。
func (p *page) setColorScheme(scheme string) {
	p.t.Helper()
	p.do(func(ctx context.Context, t *chromedp.Target) (chromedp.Void, error) {
		_, err := chromedp.Call(ctx, emulation.SetEmulatedMedia, emulation.SetEmulatedMediaParams{
			Features: []*emulation.MediaFeature{{Name: "prefers-color-scheme", Value: scheme}},
		})
		return chromedp.Void{}, err
	})
}

func (p *page) do(a chromedp.Action[chromedp.Void]) {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(p.ctx, waitLimit)
	defer cancel()
	if err := chromedp.Do(ctx, a); err != nil {
		p.t.Fatal(err)
	}
}

// eval は、画面の見え方のうち、文字と役割では確かめられないもの（幅や色など）を調べる。
func eval[T any](p *page, expression string) T {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(p.ctx, waitLimit)
	defer cancel()
	v, err := chromedp.Run(ctx, chromedp.Evaluate[T](expression))
	if err != nil {
		p.t.Fatal(err)
	}
	return v
}
