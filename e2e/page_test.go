package e2e

import (
	"context"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/chromedp/cdproto/accessibility"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/dom"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/input"
	cdppage "github.com/chromedp/cdproto/page"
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
	// cancel は、タブを閉じる。
	cancel context.CancelFunc
	// scope は、要素を探す範囲。0 なら画面全体。
	scope cdp.BackendNodeID
}

// openPage は、ほかのテストと Cookie や sessionStorage を共有しない新しいタブで url を開く。
func openPage(t *testing.T, url string) *page {
	t.Helper()
	tab, cancel := chromedp.NewContext(browserContext, chromedp.WithNewBrowserContext())
	t.Cleanup(cancel)
	p := &page{t: t, ctx: tab, cancel: cancel}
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

// close は、ユーザーがタブを閉じたときと同じように、タブとその接続をなくす。
func (p *page) close() {
	p.t.Helper()
	p.cancel()
}

// holdRequest は url を開き、pattern に合うリクエストが送られる直前で止めて返る。
// 返した関数を呼ぶと、止めたリクエストを送る。
func (p *page) holdRequest(pattern, url string) (resume func()) {
	p.t.Helper()
	var held fetch.EventRequestPaused
	p.do(func(ctx context.Context, t *chromedp.Target) (chromedp.Void, error) {
		params := fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: pattern}}}
		if _, err := chromedp.Call(ctx, fetch.Enable, params); err != nil {
			return chromedp.Void{}, err
		}
		var err error
		held, err = chromedp.WaitEvent(fetch.RequestPaused, nil, func(ctx context.Context, t *chromedp.Target) (chromedp.Void, error) {
			// Navigate は読み込みの完了を待つので、止めている間は使えない。
			_, err := chromedp.Call(ctx, cdppage.Navigate, cdppage.NavigateParams{URL: url})
			return chromedp.Void{}, err
		})(ctx, t)
		return chromedp.Void{}, err
	})
	return func() {
		p.t.Helper()
		p.do(func(ctx context.Context, t *chromedp.Target) (chromedp.Void, error) {
			_, err := chromedp.Call(ctx, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: held.RequestID})
			return chromedp.Void{}, err
		})
	}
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
		if _, err := chromedp.Call(ctx, dom.ScrollIntoViewIfNeeded, dom.ScrollIntoViewIfNeededParams{BackendNodeID: node}); err != nil {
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

// press は、フォーカスのある場所で key を押す。
func (p *page) press(key string, modifiers ...chromedp.Modifier) {
	p.t.Helper()
	p.do(chromedp.KeyEvent(key, chromedp.KeyModifiers(modifiers...)))
}

// typeText は、フォーカスを変えずに、今フォーカスのある入力欄に text を入力する。
// IME の変換中なら、変換中の文字を text で確定する。
func (p *page) typeText(text string) {
	p.t.Helper()
	p.do(func(ctx context.Context, t *chromedp.Target) (chromedp.Void, error) {
		_, err := chromedp.Call(ctx, input.InsertText, input.InsertTextParams{Text: text})
		return chromedp.Void{}, err
	})
}

// compose は、今フォーカスのある入力欄で text を IME の変換中の状態にする。
func (p *page) compose(text string) {
	p.t.Helper()
	end := int64(len(utf16.Encode([]rune(text))))
	p.do(func(ctx context.Context, t *chromedp.Target) (chromedp.Void, error) {
		_, err := chromedp.Call(ctx, input.ImeSetComposition, input.ImeSetCompositionParams{Text: text, SelectionStart: end, SelectionEnd: end})
		return chromedp.Void{}, err
	})
}

// inView は、役割とラベルが一致する要素の全体が、今スクロールせずに見える位置にあるかを返す。
func (p *page) inView(role, name string) bool {
	p.t.Helper()
	node := p.find(role, name)
	height := eval[float64](p, "innerHeight")
	var visible bool
	p.do(func(ctx context.Context, t *chromedp.Target) (chromedp.Void, error) {
		res, err := chromedp.Call(ctx, dom.GetContentQuads, dom.GetContentQuadsParams{BackendNodeID: node})
		if err == nil {
			q := res.Quads[0]
			visible = q[1] >= 0 && q[5] <= height
		}
		return chromedp.Void{}, err
	})
	return visible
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

// disabled は、役割とラベルが一致する要素が操作できない状態かを返す。
func (p *page) disabled(role, name string) bool {
	p.t.Helper()
	node := p.find(role, name)
	var disabled bool
	p.do(func(ctx context.Context, t *chromedp.Target) (chromedp.Void, error) {
		res, err := chromedp.Call(ctx, accessibility.GetPartialAXTree, accessibility.GetPartialAXTreeParams{BackendNodeID: node})
		if err != nil {
			return chromedp.Void{}, err
		}
		for _, n := range res.Nodes {
			for _, property := range n.Properties {
				if n.BackendDOMNodeID == node && property.Name == accessibility.PropertyNameDisabled {
					disabled = string(property.Value.Value) == "true"
				}
			}
		}
		return chromedp.Void{}, nil
	})
	return disabled
}

// failResponse は、pattern に合う次のリクエストをサーバーに届けたうえで、応答を通信エラーに変える。
func (p *page) failResponse(pattern string) {
	p.t.Helper()
	enabled := make(chan struct{})
	go chromedp.Do(p.ctx, func(ctx context.Context, t *chromedp.Target) (chromedp.Void, error) {
		held, err := chromedp.WaitEvent(fetch.RequestPaused, nil, func(ctx context.Context, t *chromedp.Target) (chromedp.Void, error) {
			defer close(enabled)
			_, err := chromedp.Call(ctx, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{
				{URLPattern: pattern, RequestStage: fetch.RequestStageResponse},
			}})
			return chromedp.Void{}, err
		})(ctx, t)
		if err != nil {
			return chromedp.Void{}, err
		}
		_, err = chromedp.Call(ctx, fetch.FailRequest, fetch.FailRequestParams{
			RequestID: held.RequestID, ErrorReason: "ConnectionReset",
		})
		return chromedp.Void{}, err
	})
	<-enabled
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
