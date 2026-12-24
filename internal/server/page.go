package server

import (
	"bytes"
	"crypto/rand"
	"embed"
	"html/template"
	"io/fs"
	"net/http"

	"github.com/backpaper0/qry/internal/markdown"
	"github.com/backpaper0/qry/internal/questionnaire"
)

//go:embed web
var embedded embed.FS

var (
	web    = must(fs.Sub(embedded, "web"))
	assets = http.FileServerFS(web)
	pages  = template.Must(template.New("").Funcs(template.FuncMap{"markdown": markdown.ToHTML}).ParseFS(web, "*.html"))
)

// pageView は index.html に渡す値。
type pageView struct {
	// SessionID は、画面がどのセッションのものかを表す。
	SessionID string
	// TabID は画面を渡すたびに変わる。/api/events につないだタブを見分ける。
	TabID string
	// TimeLimited は、制限時間があるか。残り時間そのものは /api/events で送る。
	TimeLimited bool
	// Title と Description は、呼び出し元が省略していれば空。
	Title       string
	Description string
	Questions   []questionView
}

type questionView struct {
	questionnaire.Question
	// Number は 1 始まりの番号。Total は質問票の質問の数。
	Number, Total int
}

func (s *Server) handlePage(w http.ResponseWriter, r *http.Request) {
	view := newPageView(s.questionnaire)
	view.SessionID = s.session.ID()
	view.TabID = rand.Text()
	_, view.TimeLimited = s.session.Remaining()
	var buf bytes.Buffer
	if err := pages.ExecuteTemplate(&buf, "index.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method != http.MethodHead {
		s.drain.tabLoading(view.TabID)
	}
	w.Write(buf.Bytes())
}

func newPageView(q questionnaire.Questionnaire) pageView {
	view := pageView{Title: q.Title, Description: q.Description}
	for i, question := range q.Questions {
		view.Questions = append(view.Questions, questionView{
			Question: question,
			Number:   i + 1,
			Total:    len(q.Questions),
		})
	}
	return view
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
