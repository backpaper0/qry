// Package server は、質問票の画面を配り、ユーザーの操作をセッションに伝える。
package server

import (
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/backpaper0/qry/internal/questionnaire"
	"github.com/backpaper0/qry/internal/session"
)

// stopLimit は、応答を返し終えるのを待つ上限。読み取らないブラウザがいても終了できるようにする。
const stopLimit = 2 * time.Second

type Server struct {
	questionnaire questionnaire.Questionnaire
	session       *session.Session
	http          *http.Server
	listener      net.Listener
	failed        chan error
	active        activeConns
}

// Start は、127.0.0.1 の port で待ち受けを始める。port が 0 なら空いているポートを使う。
func Start(q questionnaire.Questionnaire, s *session.Session, port int) (*Server, error) {
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, err
	}
	srv := &Server{questionnaire: q, session: s, listener: listener, failed: make(chan error, 1)}
	srv.http = &http.Server{Handler: srv.routes(), ConnState: srv.active.track}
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
	mux.Handle("POST /api/submit", requireJSON(s.handleSubmit))
	mux.Handle("POST /api/cancel", requireJSON(s.handleCancel))
	return withHeaders(mux)
}

// URL は、ユーザーがブラウザで開く質問票の URL。
func (s *Server) URL() string {
	return fmt.Sprintf("http://%s/", s.listener.Addr())
}

// Port は、待ち受けているポートの番号。
func (s *Server) Port() int {
	return s.listener.Addr().(*net.TCPAddr).Port
}

// Failed は、待ち受けを続けられなくなったときに理由を受け取るチャネルを返す。
func (s *Server) Failed() <-chan error { return s.failed }

// Stop は、処理中の応答を返し終えたらすぐに待ち受けをやめる。
//
// http.Server の Shutdown は使わない。ブラウザが先回りして開いた、まだリクエストの来ない接続を
// 5 秒ほど待つため、送信してから終了するまでが遅くなる。
func (s *Server) Stop() {
	s.active.waitIdle(stopLimit)
	s.http.Close()
}

// activeConns は、リクエストを処理している接続を数える。
// 応答を書き終えるまでは処理中とみなされる（http.StateActive）。
type activeConns struct {
	mu    sync.Mutex
	conns map[net.Conn]struct{}
	// idle は、処理中の接続がなくなるのを待つ間だけ作る。
	idle chan struct{}
}

func (a *activeConns) track(c net.Conn, state http.ConnState) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if state == http.StateActive {
		if a.conns == nil {
			a.conns = make(map[net.Conn]struct{})
		}
		a.conns[c] = struct{}{}
		return
	}
	delete(a.conns, c)
	if len(a.conns) == 0 && a.idle != nil {
		close(a.idle)
		a.idle = nil
	}
}

func (a *activeConns) waitIdle(limit time.Duration) {
	a.mu.Lock()
	if len(a.conns) == 0 {
		a.mu.Unlock()
		return
	}
	idle := make(chan struct{})
	a.idle = idle
	a.mu.Unlock()
	select {
	case <-idle:
	case <-time.After(limit):
	}
}
