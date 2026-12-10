# Redsync

[![Go Reference](https://pkg.go.dev/badge/github.com/go-redsync/redsync/v4.svg)](https://pkg.go.dev/github.com/go-redsync/redsync/v4) [![CI](https://github.com/go-redsync/redsync/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/go-redsync/redsync/actions/workflows/ci.yml)

Redsync provides a Redis-based distributed mutual exclusion lock implementation for Go as described in [this post](http://redis.io/topics/distlock). A reference library (by [antirez](https://github.com/antirez)) for Ruby is available at [github.com/antirez/redlock-rb](https://github.com/antirez/redlock-rb).

## Installation

Install Redsync using the go get command:

    $ go get github.com/go-redsync/redsync/v4

Two driver implementations will be installed; however, only the one used will be included in your project.

 * [Redigo](https://github.com/gomodule/redigo)
 * [Go-redis](https://github.com/go-redis/redis)

See the [examples](examples) folder for usage of each driver.

## Documentation

- [Reference](https://pkg.go.dev/github.com/go-redsync/redsync/v4)

## Usage

Error handling is simplified to `panic` for shorter example.

```go
package main

import (
	goredislib "github.com/redis/go-redis/v9"
	"github.com/go-redsync/redsync/v4"
	"github.com/go-redsync/redsync/v4/redis/goredis/v9"
)

func main() {
	// Create a pool with go-redis (or redigo) which is the pool redsync will
	// use while communicating with Redis. This can also be any pool that
	// implements the `redis.Pool` interface.
	client := goredislib.NewClient(&goredislib.Options{
		Addr: "localhost:6379",
	})
	pool := goredis.NewPool(client) // or, pool := redigo.NewPool(...)

	// Create an instance of redsync to be used to obtain a mutual exclusion
	// lock.
	rs := redsync.New(pool)

	// Obtain a new mutex by using the same name for all instances wanting the
	// same lock.
	mutexname := "my-global-mutex"
	mutex := rs.NewMutex(mutexname)

	// Obtain a lock for our given mutex. After this is successful, no one else
	// can obtain the same lock (the same mutex name) until we unlock it.
	if err := mutex.Lock(); err != nil {
		panic(err)
	}

	// Do your work that requires the lock.

	// Release the lock so other processes or threads can obtain a lock.
	if ok, err := mutex.Unlock(); !ok || err != nil {
		panic("unlock failed")
	}
}
```

## Reporting the lease and announcing a release

Two options help a caller that writes its own retry loop. The retry loop of redsync itself (`Lock`, `LockContext`) is unchanged: it uses neither of them.

`WithTTLOnTaken()` makes a failed acquire report how much lease the lock has left. The acquire is then one Lua script instead of `SET NX`. `ErrTaken.TTLs` holds the remaining lease of each taken node, in the order of `ErrTaken.Nodes` (`ErrNodeTaken.TTL` is the lease of one node). It is nil when the option is off, and also when any one taken node did not report a lease (for example, a key without an expiry), even if the others did.

```go
mutex := rs.NewMutex("name", redsync.WithTTLOnTaken(), redsync.WithTries(1))
if err := mutex.TryLock(); err != nil {
	var taken *redsync.ErrTaken
	if errors.As(err, &taken) && len(taken.TTLs) > 0 {
		// The lock is held; the earliest lease ends in slices.Min(taken.TTLs).
		wait := slices.Min(taken.TTLs)
		_ = wait
	}
}
```

`WithNotifyOnRelease()` makes `Unlock` publish an empty message on the channel `redis.ReleaseChannel(name)`, in the same Lua script that deletes the key. It publishes only when the script actually deletes the key: an unlock of a key that belongs to another value, or has already expired, announces nothing. The script announces whenever it actually deletes the key, which includes the clean-up of a failed `Lock` attempt that had taken a minority of nodes (several pools): the waiters are woken to try again at once, so a waiter that listens should add jitter or a small random delay before retrying. The holder must use the option for waiters to hear it. If your Redis uses ACLs, it needs PUBLISH permission on `redsync:released:*`; a denied PUBLISH makes the unlock script fail.

A waiter should subscribe to the channel BEFORE it checks the lock again, so that a release between the check and the subscription is not missed. It should also keep a timer (for example, the lease reported by `WithTTLOnTaken`), because announcements are lost when a connection drops, and a holder that crashes announces nothing.

## Contributing

Contributions are welcome.

## License

Redsync is available under the [BSD (3-Clause) License](https://opensource.org/licenses/BSD-3-Clause).

## Disclaimer

This code implements an algorithm which is currently a proposal, it was not formally analyzed. Make sure to understand how it works before using it in production environments.

## Real World Uses

Below is a list of public, open source projects that use Redsync:

- [Sourcegraph](https://github.com/sourcegraph/sourcegraph): Universal code search and intelligence platform. Uses Redsync in an internal cache implementation.
- [Open Match](https://github.com/googleforgames/open-match) by Google: Flexible, extensible, and scalable video game matchmaking. Uses Redsync with its state store implementation.
- [Gocron](https://github.com/go-co-op/gocron) by go-co-op: gocron is a job distributed scheduling package which lets you run Go functions at pre-determined intervals using a simple, human-friendly syntax. Uses Redsync with its distributed job scheduler implementation.

If you are using Redsync in a project please send a pull request to add it to the list.
