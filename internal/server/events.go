package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/backpaper0/qry/internal/session"
)

// remainingInterval は、残り時間を送り直す間隔。その間はブラウザが自分の時計で数える。
const remainingInterval = 10 * time.Second

// タブが /api/events で受け取るイベント。名前がイベントの種類、構造体が data の JSON。
type (
	// sessionEvent（session）は、つながるたびに最初に送る。
	// つなぎ直した先が同じセッションかどうかを、画面の持つセッション ID と比べて判断できる。
	sessionEvent struct {
		ID string `json:"id"`
	}
	// remainingEvent（remaining）は、制限時間があるときだけ、session の直後と、その後も定期的に送る。
	// ブラウザの時計は qry とずれうるので、終わる時刻ではなく残り時間を伝える。
	remainingEvent struct {
		Milliseconds int64 `json:"milliseconds"`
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
	ticker := time.NewTicker(remainingInterval)
	defer ticker.Stop()
	for {
		if remaining, limited := s.session.Remaining(); limited {
			if err := writeEvent(w, "remaining", remainingEvent{Milliseconds: remaining.Milliseconds()}); err != nil {
				return
			}
		}
		select {
		case <-s.session.Done():
			// 書いたらすぐに戻る。Stop は、この応答を書き終えるまで待つ。
			writeEvent(w, "ended", endedEvent{Status: s.session.Outcome().Status})
			return
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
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
