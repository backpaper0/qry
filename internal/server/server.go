// Package server は、質問票の画面を配り、ユーザーの操作をセッションに伝える。
package server

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/backpaper0/qry/internal/questionnaire"
	"github.com/backpaper0/qry/internal/session"
)

// stopLimit は、応答を返し終えるのを待つ上限。読み取らないブラウザがいても終了できるようにする。
// 猶予時間ではなく、返すべき応答がなければ待たない。
const stopLimit = 2 * time.Second

type Server struct {
	questionnaire questionnaire.Questionnaire
	session       *session.Session
	http          *http.Server
	listener      net.Listener
	failed        chan error
	drain         *drain
}

// Start は、host の port で待ち受けを始める。port が 0 なら空いているポートを使う。
// host が 0.0.0.0 なら IPv4 だけ、:: なら IPv4 と IPv6 の両方のすべてのアドレスで待ち受ける。
func Start(q questionnaire.Questionnaire, s *session.Session, host netip.Addr, port int) (*Server, error) {
	network := "tcp"
	if host.Is4() {
		// tcp のままだと、0.0.0.0 でも IPv6 のアドレスで待ち受ける。
		network = "tcp4"
	}
	listener, err := net.Listen(network, net.JoinHostPort(host.String(), strconv.Itoa(port)))
	if err != nil {
		return nil, err
	}
	srv := &Server{questionnaire: q, session: s, listener: listener, failed: make(chan error, 1), drain: newDrain()}
	srv.http = &http.Server{Handler: srv.routes(), ConnState: srv.drain.track}
	go func() {
		if err := srv.http.Serve(listener); err != http.ErrServerClosed {
			srv.failed <- err
		}
	}()
	return srv, nil
}

// routes が、画面と API の一覧。
func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handlePage)
	mux.Handle("GET /assets/", assets)
	mux.HandleFunc("GET /api/events", s.handleEvents)
	mux.Handle("POST /api/submit", requireJSON(s.requireSession(s.handleSubmit)))
	mux.Handle("POST /api/cancel", requireJSON(s.requireSession(s.handleCancel)))
	return withoutKeepAlive(withHeaders(mux))
}

// withoutKeepAlive は、接続を使い回させない。スリープや ssh の切断の後は、ブラウザに残った接続が
// どれも途絶えていて、つなぎ直すたびに 1 本ずつ試すことになり、復帰が遅れる。また、使い回した接続が
// 応答の前に切れると、ブラウザが送信を自動でやり直すことがある。
//
// http.Server の SetKeepAlivesEnabled は使わない。WebSocket に切り替える応答の Connection まで
// close に書き換えてしまい、つながらなくなる。
func withoutKeepAlive(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") == "" {
			w.Header().Set("Connection", "close")
		}
		next.ServeHTTP(w, r)
	})
}

// URL は、ユーザーがブラウザで開く質問票の URL。すべてのアドレスで待ち受けているときは、
// 開く先として使えないことのある 0.0.0.0 や :: の代わりに 127.0.0.1 を使う。
func (s *Server) URL() string {
	addr := s.listener.Addr().(*net.TCPAddr)
	if addr.IP.IsUnspecified() {
		return fmt.Sprintf("http://127.0.0.1:%d/", addr.Port)
	}
	return fmt.Sprintf("http://%s/", addr)
}

// Port は、待ち受けているポートの番号。
func (s *Server) Port() int {
	return s.listener.Addr().(*net.TCPAddr).Port
}

// Failed は、待ち受けを続けられなくなったときに理由を受け取るチャネルを返す。
func (s *Server) Failed() <-chan error { return s.failed }

// Stop は、処理中の応答を返し終えたらすぐに待ち受けをやめる。
// セッションを終えてから呼ぶ。開いているタブと読み込み中のタブが終わり方を受け取るまで待つ。
//
// http.Server の Shutdown は使わない。ブラウザが先回りして開いた、まだリクエストの来ない接続を
// 5 秒ほど待つため、送信してから終了するまでが遅くなる。
func (s *Server) Stop() {
	s.drain.wait(stopLimit)
	s.http.Close()
}
