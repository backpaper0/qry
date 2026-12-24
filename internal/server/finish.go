package server

import (
	"net/http"

	"github.com/backpaper0/qry/internal/session"
)

// finish は、ユーザーの操作でセッションを終え、受け付けたかどうかを応答する。
// 先に別の終わり方を受け付けていれば 409 を返す。
func (s *Server) finish(w http.ResponseWriter, o session.Outcome) {
	if !s.session.Finish(o) {
		http.Error(w, "このセッションは終了しています", http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
