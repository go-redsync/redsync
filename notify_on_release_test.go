package redsync

import (
	"context"
	"testing"
	"time"

	"github.com/go-redsync/redsync/v4/redis"
	goredislib "github.com/redis/go-redis/v9"
)

// subscribeTo listens on the release channel of name on the server behind the first goredis/v9 test pool.
func subscribeTo(t *testing.T, name string) *goredislib.PubSub {
	t.Helper()
	client := goredislib.NewClient(&goredislib.Options{
		Network: "unix",
		Addr:    servers[GoredisV9Block*ServerPoolSize].Socket(),
	})
	t.Cleanup(func() { _ = client.Close() })
	ps := client.Subscribe(context.Background(), redis.ReleaseChannel(name))
	t.Cleanup(func() { _ = ps.Close() })
	if _, err := ps.Receive(context.Background()); err != nil { // the subscription is confirmed
		t.Fatal(err)
	}
	return ps
}

func TestUnlockAnnouncesTheRelease(t *testing.T) {
	name := "test-announce"
	ps := subscribeTo(t, name)
	rs := New(newMockPoolsGoredisV9(1)...)

	with := rs.NewMutex(name, WithNotifyOnRelease())
	if err := with.Lock(); err != nil {
		t.Fatal(err)
	}
	if ok, err := with.Unlock(); !ok || err != nil {
		t.Fatalf("unlock: %v %v", ok, err)
	}
	select {
	case <-ps.Channel():
	case <-time.After(2 * time.Second):
		t.Fatal("the release was not announced")
	}

	without := rs.NewMutex(name)
	if err := without.Lock(); err != nil {
		t.Fatal(err)
	}
	if _, err := without.Unlock(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ps.Channel():
		t.Fatal("a mutex without the option announced its release")
	case <-time.After(300 * time.Millisecond):
	}
}

func TestUnlockOfSomeoneElsesKeyAnnouncesNothing(t *testing.T) {
	name := "test-announce-foreign"
	ps := subscribeTo(t, name)
	rs := New(newMockPoolsGoredisV9(1)...)

	owner := rs.NewMutex(name)
	if err := owner.Lock(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = owner.Unlock() })
	other := rs.NewMutex(name, WithNotifyOnRelease(), WithValue("not-the-owner"))
	if ok, _ := other.Unlock(); ok {
		t.Fatal("unlocked a key that belongs to another value")
	}
	select {
	case <-ps.Channel():
		t.Fatal("announced the release of a key that was not deleted")
	case <-time.After(300 * time.Millisecond):
	}
	if ok, err := owner.Unlock(); !ok || err != nil { // the key survived the foreign unlock
		t.Fatalf("the owner's key did not survive: %v %v", ok, err)
	}
}

func TestCleanUpOfAPartialAcquisitionAnnounces(t *testing.T) {
	// Three pools, quorum 2. Two nodes already hold the key (as someone else's, with no expiry), so an attempt
	// takes only the third, misses the quorum, and gives that node back: a real release, which announces.
	name := "test-announce-partial"
	pools := newMockPoolsGoredisV9(3)
	m := New(pools...).NewMutex(name, WithNotifyOnRelease(), WithTries(1))
	clogPools(pools, 0b110, m) // nodes 1 and 2 hold the key
	t.Cleanup(func() {
		for _, pool := range pools[1:] {
			conn, err := pool.Get(context.Background())
			if err != nil {
				t.Error(err)
				continue
			}
			_, _ = conn.Eval(deleteScript, name, "foobar")
			_ = conn.Close()
		}
	})
	ps := subscribeTo(t, name) // listens on node 0's server, the one the attempt will take and give back
	if err := m.TryLock(); err == nil {
		t.Fatal("the quorum cannot be reached: want an error")
	}
	select {
	case <-ps.Channel():
	case <-time.After(2 * time.Second):
		t.Fatal("giving back a node that was taken did not announce the release")
	}
}
