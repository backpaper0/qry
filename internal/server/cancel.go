package server

import (
	"net/http"

	"github.com/backpaper0/qry/internal/session"
)

// handleCancel は本文を読まない。入力途中の内容は受け取らない。
func (s *Server) handleCancel(w http.ResponseWriter, r *http.Request) {
	s.finish(w, r, session.Outcome{Status: session.Cancelled})
}
