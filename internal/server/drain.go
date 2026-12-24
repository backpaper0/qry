package server

import (
	"net"
	"net/http"
	"sync"
	"time"
)

// drain は、待ち受けをやめる前に返し終えるべき応答が残っているかを調べる。
//
// 残っているとみなすのは次の 3 つ。どちらもなければ、少しも待たずに終われる。
//   - リクエストを処理している接続（http.StateActive）。応答を書き終えるまでは処理中とみなす
//   - 終わり方を受け取るために /api/events につないだままのタブ
//   - 画面を受け取ったが、まだ /api/events につないでいないタブ
type drain struct {
	mu     sync.Mutex
	active map[net.Conn]struct{}
	// connected は、/api/events につないでいるタブの数。WebSocket に切り替えた接続は http.Server の
	// 管理から外れ、active には数えられない。
	connected int
	// loading は、読み込み中のタブの ID と、つながるのを待つ期限。
	// 閉じられたり、スクリプトが動かなかったりしたタブを待ち続けないように期限を付ける。
	loading map[string]time.Time
	// changed は、待っている間だけ作る。残りが減ると閉じる。
	changed chan struct{}
}

func newDrain() *drain {
	return &drain{active: make(map[net.Conn]struct{}), loading: make(map[string]time.Time)}
}

// track は http.Server の ConnState に渡す。
func (d *drain) track(c net.Conn, state http.ConnState) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if state == http.StateActive {
		d.active[c] = struct{}{}
		return
	}
	delete(d.active, c)
	d.notify()
}

// tabLoading は、タブに画面を渡すことを記録する。画面の応答を書き始める前に呼ぶ。
func (d *drain) tabLoading(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.dropExpired()
	d.loading[id] = time.Now().Add(stopLimit)
}

// tabConnected は、タブが /api/events につないだことを記録する。返す関数は、つなぐのをやめたら呼ぶ。
// WebSocket に切り替える前に呼ぶので、active にも connected にも数えられない瞬間はない。
func (d *drain) tabConnected(id string) (disconnected func()) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.loading, id)
	d.connected++
	return func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		d.connected--
		d.notify()
	}
}

// wait は、残っているものがなくなるか、limit が過ぎるまで待つ。
func (d *drain) wait(limit time.Duration) {
	deadline := time.Now().Add(limit)
	for {
		until, changed := d.remaining(deadline)
		if !time.Now().Before(until) {
			return
		}
		select {
		case <-changed:
		case <-time.After(time.Until(until)):
		}
	}
}

// remaining は、いつまで待つべきかと、その前に状況が変わると閉じるチャネルを返す。
// 残っているものがなければゼロ値の時刻を返す。
func (d *drain) remaining(deadline time.Time) (time.Time, <-chan struct{}) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.changed = make(chan struct{})
	if len(d.active) > 0 || d.connected > 0 {
		return deadline, d.changed
	}
	d.dropExpired()
	var until time.Time
	for _, expiry := range d.loading {
		if expiry.After(until) {
			until = expiry
		}
	}
	if until.After(deadline) {
		until = deadline
	}
	return until, d.changed
}

func (d *drain) dropExpired() {
	now := time.Now()
	for id, expiry := range d.loading {
		if !expiry.After(now) {
			delete(d.loading, id)
		}
	}
}

func (d *drain) notify() {
	if d.changed != nil {
		close(d.changed)
		d.changed = nil
	}
}
