package server

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/backpaper0/qry/internal/session"
)

// タブが /api/events で受け取るイベント。名前がイベントの種類、構造体が data の JSON。
type (
	// sessionEvent（session）は、つながるたびに最初に送る。
	// つなぎ直した先が同じセッションかどうかを、画面の持つセッション ID と比べて判断できる。
	sessionEvent struct {
		ID string `json:"id"`
	}
	// endedEvent（ended）は、セッションが終わると送る。これが最後のイベントになる。
	endedEvent struct {
		Status session.Status `json:"status"`
	}
)

// handleEvents は、セッションが終わるまで応答を開いたままにし、終わり方を Server-Sent Events で伝える。
// すでに終わっていれば、すぐに伝える。
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	s.drain.tabConnected(r.URL.Query().Get("tab"))
	w.Header().Set("Content-Type", "text/event-stream")
	if err := writeEvent(w, "session", sessionEvent{ID: s.session.ID()}); err != nil {
		return
	}
	select {
	case <-s.session.Done():
		// 書いたらすぐに戻る。Stop は、この応答を書き終えるまで待つ。
		writeEvent(w, "ended", endedEvent{Status: s.session.Outcome().Status})
	case <-r.Context().Done():
	}
}

func writeEvent(w http.ResponseWriter, name string, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, b); err != nil {
		return err
	}
	return http.NewResponseController(w).Flush()
}
