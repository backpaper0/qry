package markdown

import (
	"bytes"

	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"
)

// nodeRenderer は、goldmark の既定の描画のうち、qry に合わないものを置き換える。
//
// goldmark の既定は、危険と分かっている URL だけを空にし、生の HTML を消す。
// qry は、許可した URL だけを有効にし、生の HTML を文字として見せる。
type nodeRenderer struct{}

func (r nodeRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindLink, renderLink)
	reg.Register(ast.KindAutoLink, renderAutoLink)
	reg.Register(ast.KindImage, renderImage)
	reg.Register(ast.KindHTMLBlock, renderHTMLBlock)
	reg.Register(ast.KindRawHTML, renderRawHTML)
	reg.Register(extast.KindTaskCheckBox, renderTaskCheckBox)
	reg.Register(extast.KindTable, renderTable)
}

var (
	linkPrefixes  = []string{"http://", "https://", "mailto:"}
	imagePrefixes = []string{"http://", "https://"}
)

// hasPrefix は、url が prefixes のどれかで始まるかを、大文字と小文字を区別せずに調べる。
// url には、文字参照を解決した後の、出力するのと同じ値を渡す。
func hasPrefix(url []byte, prefixes []string) bool {
	for _, prefix := range prefixes {
		if len(url) >= len(prefix) && bytes.EqualFold(url[:len(prefix)], []byte(prefix)) {
			return true
		}
	}
	return false
}

func renderLink(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*ast.Link)
	url := util.URLEscape(n.Destination, true)
	if !hasPrefix(url, linkPrefixes) {
		return ast.WalkContinue, nil
	}
	if entering {
		openLink(w, url, n.Title)
	} else {
		w.WriteString("</a>")
	}
	return ast.WalkContinue, nil
}

func renderAutoLink(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.AutoLink)
	url := util.URLEscape(n.URL(source), false)
	if n.AutoLinkType == ast.AutoLinkEmail && !hasPrefix(url, []string{"mailto:"}) {
		url = append([]byte("mailto:"), url...)
	}
	label := util.EscapeHTML(n.Label(source))
	if !hasPrefix(url, linkPrefixes) {
		w.Write(label)
		return ast.WalkContinue, nil
	}
	openLink(w, url, nil)
	w.Write(label)
	w.WriteString("</a>")
	return ast.WalkContinue, nil
}

func openLink(w util.BufWriter, url, title []byte) {
	w.WriteString(`<a target="_blank" rel="noopener noreferrer" href="`)
	w.Write(util.EscapeHTML(url))
	w.WriteByte('"')
	writeTitle(w, title)
	w.WriteByte('>')
}

func renderImage(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.Image)
	url := util.URLEscape(n.Destination, true)
	if !hasPrefix(url, imagePrefixes) {
		writeAlt(w, source, n)
		return ast.WalkSkipChildren, nil
	}
	w.WriteString(`<img referrerpolicy="no-referrer" src="`)
	w.Write(util.EscapeHTML(url))
	w.WriteString(`" alt="`)
	writeAlt(w, source, n)
	w.WriteByte('"')
	writeTitle(w, n.Title)
	w.WriteByte('>')
	return ast.WalkSkipChildren, nil
}

func writeTitle(w util.BufWriter, title []byte) {
	if len(title) > 0 {
		w.WriteString(` title="`)
		html.DefaultWriter.Write(w, title)
		w.WriteByte('"')
	}
}

// writeAlt は、画像の代替テキストを、タグを含まない文字だけで書く。
func writeAlt(w util.BufWriter, source []byte, parent ast.Node) {
	for c := parent.FirstChild(); c != nil; c = c.NextSibling() {
		switch n := c.(type) {
		case *ast.Text:
			if n.IsRaw() || parent.Kind() == ast.KindCodeSpan {
				html.DefaultWriter.RawWrite(w, n.Value(source))
			} else {
				html.DefaultWriter.Write(w, n.Value(source))
			}
			if n.SoftLineBreak() || n.HardLineBreak() {
				w.WriteByte(' ')
			}
		case *ast.AutoLink:
			w.Write(util.EscapeHTML(n.Label(source)))
		case *ast.RawHTML:
			w.Write(util.EscapeHTML(n.Segments.Value(source)))
		default:
			writeAlt(w, source, c)
		}
	}
}

func renderHTMLBlock(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.HTMLBlock)
	text := bytes.Clone(n.Lines().Value(source))
	if n.HasClosure() {
		text = append(text, n.ClosureLine.Value(source)...)
	}
	w.WriteString(`<p class="raw-html">`)
	w.Write(util.EscapeHTML(bytes.TrimRight(text, "\r\n")))
	w.WriteString("</p>\n")
	return ast.WalkContinue, nil
}

func renderRawHTML(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		w.Write(util.EscapeHTML(node.(*ast.RawHTML).Segments.Value(source)))
	}
	return ast.WalkSkipChildren, nil
}

// renderTaskCheckBox は、input を使わずに印を出す。質問文の中に input があると、
// 画面のスクリプトが回答の入力欄と取り違える。
func renderTaskCheckBox(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		if node.(*extast.TaskCheckBox).IsChecked {
			w.WriteString(`<span role="img" aria-label="完了">☑</span> `)
		} else {
			w.WriteString(`<span role="img" aria-label="未完了">☐</span> `)
		}
	}
	return ast.WalkContinue, nil
}

// renderTable は、広い表がその中だけで横スクロールするように枠で包む。
func renderTable(w util.BufWriter, _ []byte, _ ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		w.WriteString("<div class=\"table-scroll\"><table>\n")
	} else {
		w.WriteString("</table></div>\n")
	}
	return ast.WalkContinue, nil
}
