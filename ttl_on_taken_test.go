package redsync

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/go-redsync/redsync/v4/redis"
)

// stubMutex is a mutex on stub pools.
func stubMutex(pools []redis.Pool, opts ...Option) *Mutex {
	base := []Option{WithExpiry(8 * time.Second)}
	return New(pools...).NewMutex("stub", append(base, opts...)...)
}

func stubPools(answers ...[]int64) []redis.Pool {
	pools := make([]redis.Pool, len(answers))
	for i, a := range answers {
		pools[i] = newStubPool(a...)
	}
	return pools
}

func TestErrTakenCarriesTheLeaseOfEveryNode(t *testing.T) {
	// Pool i answers 100*(i+1) ms, so the TTL of a node says which node it is.
	m := stubMutex(stubPools([]int64{100}, []int64{200}, []int64{300}), WithTTLOnTaken(), WithTries(1))
	var taken *ErrTaken
	if err := m.TryLock(); !errors.As(err, &taken) {
		t.Fatalf("want ErrTaken, got %v", err)
	}
	if len(taken.Nodes) != 3 || len(taken.TTLs) != 3 {
		t.Fatalf("want 3 nodes and 3 TTLs, got %v and %v", taken.Nodes, taken.TTLs)
	}
	for k, node := range taken.Nodes {
		if want := time.Duration(100*(node+1)) * time.Millisecond; taken.TTLs[k] != want {
			t.Errorf("TTLs[%d] (node %d) = %v, want %v", k, node, taken.TTLs[k], want)
		}
	}
}

func TestErrTakenTTLsAreNilWhenANodeDoesNotReport(t *testing.T) {
	m := stubMutex(stubPools([]int64{100}, []int64{-2}, []int64{300}), WithTTLOnTaken(), WithTries(1))
	var taken *ErrTaken
	if err := m.TryLock(); !errors.As(err, &taken) {
		t.Fatalf("want ErrTaken, got %v", err)
	}
	if len(taken.Nodes) != 3 || taken.TTLs != nil {
		t.Fatalf("want 3 nodes and nil TTLs, got %v and %v", taken.Nodes, taken.TTLs)
	}
}

func TestErrTakenTTLsAreNilWithoutTheOption(t *testing.T) {
	m := stubMutex(stubPools([]int64{0}, []int64{0}, []int64{0}), WithTries(1))
	var taken *ErrTaken
	if err := m.TryLock(); !errors.As(err, &taken) {
		t.Fatalf("want ErrTaken, got %v", err)
	}
	if len(taken.Nodes) != 3 || taken.TTLs != nil {
		t.Fatalf("want 3 nodes and nil TTLs, got %v and %v", taken.Nodes, taken.TTLs)
	}
}

func TestErrTakenTTLsStayParallelToNodesWithFailFast(t *testing.T) {
	// Fail-fast returns as soon as a quorum (2 of 3) of nodes reported taken: TTLs must cover exactly those nodes.
	m := stubMutex(stubPools([]int64{100}, []int64{200}, []int64{300}), WithTTLOnTaken(), WithTries(1), WithFailFast(true))
	var taken *ErrTaken
	if err := m.TryLock(); !errors.As(err, &taken) {
		t.Fatalf("want ErrTaken, got %v", err)
	}
	if len(taken.Nodes) < 2 || len(taken.TTLs) != len(taken.Nodes) {
		t.Fatalf("want at least a quorum of nodes and one TTL per node, got %v and %v", taken.Nodes, taken.TTLs)
	}
	for k, node := range taken.Nodes {
		if want := time.Duration(100*(node+1)) * time.Millisecond; taken.TTLs[k] != want {
			t.Errorf("TTLs[%d] (node %d) = %v, want %v", k, node, taken.TTLs[k], want)
		}
	}
}

func TestErrNodeTakenCarriesTheLease(t *testing.T) {
	// One node taken (100 ms left), two failing: the quorum (2) is not reached by taken nodes alone, so the
	// error is the joined one and ErrTaken is not returned.
	m := stubMutex(stubPools([]int64{100}, []int64{answerError}, []int64{answerError}), WithTTLOnTaken(), WithTries(1))
	var node *ErrNodeTaken
	if err := m.TryLock(); !errors.As(err, &node) {
		t.Fatalf("want ErrNodeTaken in %v", err)
	}
	if node.TTL == nil || *node.TTL != 100*time.Millisecond {
		t.Fatalf("want TTL 100ms, got %v", node.TTL)
	}
}

func TestTTLOnTaken(t *testing.T) {
	ctx := context.Background()
	for k, v := range makeCases(4) {
		t.Run(k, func(t *testing.T) {
			rs := New(v.pools...)
			holder := rs.NewMutex(k+"-ttl-taken", WithTTLOnTaken())
			if err := holder.Lock(); err != nil {
				t.Fatal(err)
			}
			assertAcquired(ctx, t, v.pools, holder)
			for _, ttl := range getPoolExpiries(v.pools, holder.name) {
				if ttl <= 0 {
					t.Fatalf("the key must carry the expiry, got %d", ttl)
				}
			}

			waiter := rs.NewMutex(k+"-ttl-taken", WithTTLOnTaken(), WithTries(1))
			var taken *ErrTaken
			if err := waiter.TryLock(); !errors.As(err, &taken) {
				t.Fatalf("want ErrTaken, got %v", err)
			}
			if len(taken.Nodes) != 4 || len(taken.TTLs) != 4 {
				t.Fatalf("want 4 nodes and 4 TTLs, got %v and %v", taken.Nodes, taken.TTLs)
			}
			for _, ttl := range taken.TTLs {
				if ttl <= 0 || ttl > 8*time.Second {
					t.Errorf("TTL %v must be within (0, 8s]", ttl)
				}
			}
		})
	}
}

func TestTTLOnTakenWithoutExpiry(t *testing.T) {
	for k, v := range makeCases(4) {
		t.Run(k, func(t *testing.T) {
			m := New(v.pools...).NewMutex(k+"-ttl-noexpiry", WithTTLOnTaken(), WithTries(1))
			clogPools(v.pools, 1<<len(v.pools)-1, m) // every node holds the key, with no expiry
			var taken *ErrTaken
			if err := m.TryLock(); !errors.As(err, &taken) {
				t.Fatalf("want ErrTaken, got %v", err)
			}
			if len(taken.Nodes) != 4 || taken.TTLs != nil {
				t.Fatalf("want 4 nodes and nil TTLs, got %v and %v", taken.Nodes, taken.TTLs)
			}
		})
	}
}
