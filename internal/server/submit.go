package server

import (
	"encoding/json"
	"net/http"

	"github.com/backpaper0/qry/internal/questionnaire"
	"github.com/backpaper0/qry/internal/session"
)

type submitRequest struct {
	Answers []questionnaire.Input `json:"answers"`
}

func (s *Server) handleSubmit(w http.ResponseWriter, r *http.Request) {
	var req submitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "送信内容を読み取れません", http.StatusBadRequest)
		return
	}
	answers, err := s.questionnaire.Answer(req.Answers)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !s.session.Finish(session.Outcome{Status: session.Submitted, Answers: answers}) {
		http.Error(w, "このセッションは終了しています", http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
