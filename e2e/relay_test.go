package e2e

import (
	"bytes"
	"net"
	"net/url"
	"sync"
	"testing"
)

// relay は、ブラウザと qry の間に置く中継。ssh -L のポート転送の役をし、接続切れを外側から起こす。
type relay struct {
	listener net.Listener

	mu     sync.Mutex
	target string
	// mode は、これから受ける接続の扱い。
	mode  relayMode
	conns map[*relayConn]struct{}
}

type relayMode int

const (
	forwarding relayMode = iota
	// refusing では、接続がすぐに切れる。転送先のない ssh -L と同じ。
	refusing
	// stalled では、つながったまま何も届かない。エラーも起きない。スリープや経路の断の後と同じ。
	stalled
	// muted では、ブラウザから qry へは届くが、応答は届かない。
	muted
)

// relayConn は、ブラウザからの 1 本の接続。項目は relay.mu で守る。
type relayConn struct {
	browser, qry net.Conn
	// stalled なら、どちらの向きにも流さない。
	stalled bool
	// mute なら、qry からブラウザへは流さない。
	mute bool
	// events は、終了の通知を受け取るための、開いたままの接続か。
	events bool
}

// startRelay は、qryURL への中継を始める。
func startRelay(t *testing.T, qryURL string) *relay {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r := &relay{listener: listener, conns: make(map[*relayConn]struct{})}
	r.retarget(t, qryURL)
	go func() {
		for {
			browser, err := listener.Accept()
			if err != nil {
				return
			}
			go r.serve(browser)
		}
	}()
	t.Cleanup(func() {
		listener.Close()
		r.cut()
	})
	return r
}

// url は、ブラウザで開く中継の URL。
func (r *relay) url() string { return "http://" + r.listener.Addr().String() + "/" }

// retarget は、これから受ける接続の転送先を変える。
func (r *relay) retarget(t *testing.T, qryURL string) {
	t.Helper()
	u, err := url.Parse(qryURL)
	if err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.target = u.Host
}

// cut は、今ある接続を切り、resume までつながらなくする。
func (r *relay) cut() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.mode = refusing
	for c := range r.conns {
		c.close()
	}
}

// stall は、今ある接続もこれからの接続も、切れたと分からないまま何も届かなくする。
// 今ある接続は、resume の後も戻らない。
func (r *relay) stall() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.mode = stalled
	for c := range r.conns {
		c.stalled = true
	}
}

// stallEvents は、終了の通知を受け取る接続だけを、切れたと分からないまま何も届かなくする。
// 新しいリクエストは転送先に届く。
func (r *relay) stallEvents() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for c := range r.conns {
		if c.events {
			c.stalled = true
		} else {
			c.close()
		}
	}
}

// loseResponses は、ブラウザから qry へは届くが、qry からの応答は届かないようにする。
func (r *relay) loseResponses() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for c := range r.conns {
		c.mute = true
	}
	r.mode = muted
}

// resume は、これからの接続を転送する。
func (r *relay) resume() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.mode = forwarding
}

func (r *relay) serve(browser net.Conn) {
	c := &relayConn{browser: browser}
	r.mu.Lock()
	switch r.mode {
	case refusing:
		r.mu.Unlock()
		browser.Close()
		return
	case stalled:
		c.stalled = true
	case forwarding, muted:
		qry, err := net.Dial("tcp4", r.target)
		if err != nil {
			r.mu.Unlock()
			browser.Close()
			return
		}
		c.qry = qry
		c.mute = r.mode == muted
	}
	r.conns[c] = struct{}{}
	r.mu.Unlock()

	if c.qry != nil {
		go r.copy(c, c.qry, c.browser, false)
	}
	r.copy(c, c.browser, c.qry, true)
}

// copy は、from が閉じるまで to へ流す。閉じたら、止めた接続を除いて反対側も閉じる。
func (r *relay) copy(c *relayConn, from, to net.Conn, fromBrowser bool) {
	buf := make([]byte, 32*1024)
	for {
		n, err := from.Read(buf)
		r.mu.Lock()
		if fromBrowser && n > 0 {
			c.events = bytes.HasPrefix(buf[:n], []byte("GET /api/events"))
		}
		drop := c.stalled || (c.mute && !fromBrowser)
		if err != nil {
			if fromBrowser || !drop {
				c.close()
				delete(r.conns, c)
			}
			r.mu.Unlock()
			return
		}
		r.mu.Unlock()
		if !drop {
			to.Write(buf[:n])
		}
	}
}

func (c *relayConn) close() {
	c.browser.Close()
	if c.qry != nil {
		c.qry.Close()
	}
}
