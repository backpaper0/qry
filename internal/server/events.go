package server

import (
	"context"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/backpaper0/qry/internal/session"
)

// remainingInterval は、残り時間を送り直す間隔。その間はブラウザが自分の時計で数える。
const remainingInterval = 10 * time.Second

// pingInterval は、つながっていることを伝える間隔。スリープや ssh の切断の後は、ブラウザでは
// エラーが起きないまま何も届かなくなる。画面は、しばらく届かなければ切れたとみなす（events.js の SILENCE_LIMIT）。
const pingInterval = 3 * time.Second

// event は、タブが /api/events で受け取るメッセージ。WebSocket の 1 つのメッセージに、JSON で 1 つ入れる。
type event struct {
	Name string `json:"event"`
	Data any    `json:"data"`
}

// イベントごとの data。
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
		// Tab は、終わらせたタブの ID。タブの操作で終わったのでなければ空。
		Tab string `json:"tab"`
	}
	// pingEvent（ping）は、pingInterval ごとに送る。
	pingEvent struct{}
)

// handleEvents は、セッションが終わるまでタブとつないだままにし、終わり方を伝える。
// すでに終わっていれば、すぐに伝える。
//
// WebSocket を使うのは、ブラウザが同じホストへの HTTP/1.1 の接続を 6 本までしか開かないため。応答を
// 開いたままにする方法では、タブを 6 つ開くと枠を使い切り、送信も画面の読み込みもできなくなる。
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	defer s.drain.tabConnected(r.URL.Query().Get("tab"))()
	// WebSocket には CORS の制限がない。ほかの Web サイトから読まれないよう、Accept が Origin を調べ、
	// Host と違えば 403 を返す。
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	// 閉じる合図の返事は待たない。タブの接続が途絶えていても、すぐに終われるようにする。
	defer conn.CloseNow()
	// タブからは何も受け取らない。ctx は、接続が切れると終わる。
	ctx := conn.CloseRead(context.Background())
	send := func(name string, data any) error {
		return wsjson.Write(ctx, conn, event{name, data})
	}

	if err := send("session", sessionEvent{ID: s.session.ID()}); err != nil {
		return
	}
	sendRemaining := func() error {
		remaining, limited := s.session.Remaining()
		if !limited {
			return nil
		}
		return send("remaining", remainingEvent{Milliseconds: remaining.Milliseconds()})
	}
	if err := sendRemaining(); err != nil {
		return
	}
	remaining := time.NewTicker(remainingInterval)
	defer remaining.Stop()
	ping := time.NewTicker(pingInterval)
	defer ping.Stop()
	for {
		var err error
		select {
		case <-s.session.Done():
			// 送ったらすぐに戻る。Stop は、ここから戻るまで待つ。
			o := s.session.Outcome()
			send("ended", endedEvent{Status: o.Status, Tab: o.Tab})
			return
		case <-ctx.Done():
			return
		case <-remaining.C:
			err = sendRemaining()
		case <-ping.C:
			err = send("ping", pingEvent{})
		}
		if err != nil {
			return
		}
	}
}
