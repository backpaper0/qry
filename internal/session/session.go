// Package session は、1 回の起動が 1 つの終わり方だけで終わることを保証する。
package session

import (
	"fmt"
	"math/rand/v2"
	"sync"
	"syscall"
	"time"

	"github.com/backpaper0/qry/internal/questionnaire"
)

// Status はセッションの終わり方。値は、結果の JSON とタブに送る終了の通知の status になる。
type Status string

const (
	Submitted Status = "submitted"
	Cancelled Status = "cancelled"
	TimedOut  Status = "timed_out"
	// Interrupted では結果の JSON を出さない。
	Interrupted Status = "interrupted"
)

// Outcome は、セッションがどう終わったか。
type Outcome struct {
	Status Status
	// Answers は Submitted のときだけ入る。
	Answers []questionnaire.Answer
	// Tab は、終わらせたタブの ID。ユーザーの操作で終わったとき（Submitted と Cancelled）だけ入る。
	Tab string
	// Signal は Interrupted のときだけ入る。
	Signal syscall.Signal
}

type Session struct {
	id string
	// deadline は制限時間の切れる時刻。ゼロ値なら無制限。
	deadline time.Time
	once     sync.Once
	done     chan struct{}
	outcome  Outcome
}

// New はセッションを始め、deadline になったら TimedOut で終える。deadline がゼロ値なら無制限。
// すでに deadline を過ぎていれば、終わったセッションを返す。
func New(deadline time.Time) *Session {
	// 秘密ではないので、crypto/rand は使わない。crypto/rand は、開けるファイルの上限に達していると
	// プロセスごと落ち、サーバーを起動できない理由を伝えられなくなる。
	s := &Session{id: fmt.Sprintf("%016x", rand.Uint64()), deadline: deadline, done: make(chan struct{})}
	if remaining, limited := s.Remaining(); limited {
		timeOut := func() { s.Finish(Outcome{Status: TimedOut}) }
		if remaining > 0 {
			time.AfterFunc(remaining, timeOut)
		} else {
			timeOut()
		}
	}
	return s
}

// Remaining は残り時間を返す。制限時間がなければ limited は false。過ぎていれば 0 を返す。
func (s *Session) Remaining() (remaining time.Duration, limited bool) {
	if s.deadline.IsZero() {
		return 0, false
	}
	return max(time.Until(s.deadline), 0), true
}

// ID は、起動ごとに変わるランダムな値。セッションを見分けるためのもので、アクセスを保護する秘密ではない。
func (s *Session) ID() string { return s.id }

// Finish はセッションを終える。有効なのは最初の呼び出しだけで、以降は何もせず false を返す。
func (s *Session) Finish(o Outcome) bool {
	first := false
	s.once.Do(func() {
		s.outcome = o
		close(s.done)
		first = true
	})
	return first
}

// Done は、セッションが終わると閉じるチャネルを返す。
func (s *Session) Done() <-chan struct{} { return s.done }

// Outcome は、セッションが終わるまで待って終わり方を返す。
func (s *Session) Outcome() Outcome {
	<-s.done
	return s.outcome
}
