// Package session は、1 回の起動が 1 つの終わり方だけで終わることを保証する。
package session

import (
	"fmt"
	"math/rand/v2"
	"sync"
	"syscall"

	"github.com/backpaper0/qry/internal/questionnaire"
)

// Status はセッションの終わり方。値は、結果の JSON とタブに送る終了の通知の status になる。
type Status string

const (
	Submitted Status = "submitted"
	Cancelled Status = "cancelled"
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
	id      string
	once    sync.Once
	done    chan struct{}
	outcome Outcome
}

func New() *Session {
	// 秘密ではないので、crypto/rand は使わない。crypto/rand は、開けるファイルの上限に達していると
	// プロセスごと落ち、サーバーを起動できない理由を伝えられなくなる。
	return &Session{id: fmt.Sprintf("%016x", rand.Uint64()), done: make(chan struct{})}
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
