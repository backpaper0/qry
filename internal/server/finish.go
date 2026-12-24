package server

import (
	"net/http"

	"github.com/backpaper0/qry/internal/session"
)

// finish は、ユーザーの操作でセッションを終え、受け付けたかどうかを応答する。
// 先に別の終わり方を受け付けていれば 409 を返す。
//
// どのタブの操作かを記録する。応答が届かなかったタブも、終了の通知を見て自分の操作だと分かる。
func (s *Server) finish(w http.ResponseWriter, r *http.Request, o session.Outcome) {
	o.Tab = r.URL.Query().Get("tab")
	if !s.session.Finish(o) {
		http.Error(w, "このセッションは終了しています", http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
