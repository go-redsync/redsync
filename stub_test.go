package redsync

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/go-redsync/redsync/v4/redis"
)

// answerError makes a stubPool's acquire fail with a Redis error instead of answering.
const answerError int64 = -99

// stubPool is a redis.Pool whose acquire answers are scripted, to test the plumbing of ErrTaken and ErrNodeTaken
// without a server. An answer is what acquireWithTTLScript returns: -1 acquired, -2 taken with no lease to
// report, >= 0 taken with that many ms left, answerError a Redis error. (Without ttlOnTaken the acquire is
// SetNX: -1 is acquired, anything else taken.) The last answer repeats. Releases always succeed.
type stubPool struct {
	mu      sync.Mutex
	answers []int64
}

func newStubPool(answers ...int64) *stubPool {
	return &stubPool{answers: answers}
}

func (p *stubPool) next() int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	a := p.answers[0]
	if len(p.answers) > 1 {
		p.answers = p.answers[1:]
	}
	return a
}

func (p *stubPool) Get(context.Context) (redis.Conn, error) { return &stubConn{p}, nil }

type stubConn struct{ p *stubPool }

func (c *stubConn) Get(string) (string, error)       { return "", nil }
func (c *stubConn) Set(string, string) (bool, error) { return true, nil }
func (c *stubConn) SetNX(string, string, time.Duration) (bool, error) {
	a := c.p.next()
	if a == answerError {
		return false, errors.New("stub: redis down")
	}
	return a == -1, nil
}
func (c *stubConn) Eval(s *redis.Script, _ ...any) (any, error) {
	if s != acquireWithTTLScript {
		return int64(1), nil // a release
	}
	a := c.p.next()
	if a == answerError {
		return nil, errors.New("stub: redis down")
	}
	return a, nil
}
func (c *stubConn) ScriptLoad(*redis.Script) error     { return nil }
func (c *stubConn) PTTL(string) (time.Duration, error) { return 0, nil }
func (c *stubConn) Close() error                       { return nil }
