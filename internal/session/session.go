// Package session は、1 回の起動が 1 つの終わり方だけで終わることを保証する。
package session

import (
	"sync"

	"github.com/backpaper0/qry/internal/questionnaire"
)

// Status はセッションの終わり方。値は結果の JSON の status と同じ。
type Status string

const (
	Submitted Status = "submitted"
	Cancelled Status = "cancelled"
)

// Outcome は、セッションがどう終わったか。
type Outcome struct {
	Status Status
	// Answers は Submitted のときだけ入る。
	Answers []questionnaire.Answer
}

type Session struct {
	once    sync.Once
	done    chan struct{}
	outcome Outcome
}

func New() *Session {
	return &Session{done: make(chan struct{})}
}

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
