package server

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"net/http"

	"github.com/backpaper0/qry/internal/questionnaire"
)

//go:embed web
var embedded embed.FS

var (
	web    = must(fs.Sub(embedded, "web"))
	assets = http.FileServerFS(web)
	pages  = template.Must(template.ParseFS(web, "*.html"))
)

// pageView は index.html に渡す値。
type pageView struct {
	Title     string
	Questions []questionView
}

type questionView struct {
	questionnaire.Question
	// Number は 1 始まりの番号。Total は質問票の質問の数。
	Number, Total int
}

func (s *Server) handlePage(w http.ResponseWriter, r *http.Request) {
	var buf bytes.Buffer
	if err := pages.ExecuteTemplate(&buf, "index.html", newPageView(s.questionnaire)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(buf.Bytes())
}

func newPageView(q questionnaire.Questionnaire) pageView {
	view := pageView{Title: "qry の質問票"}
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
