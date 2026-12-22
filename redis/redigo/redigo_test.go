package redigo

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"testing"

	"github.com/go-redsync/redsync/v4/redis"
	redigolib "github.com/gomodule/redigo/redis"
	"github.com/stvp/tempredis"
)

var _ redis.Conn = (*conn)(nil)

var _ redis.Pool = (*pool)(nil)

func TestConnScriptLoad(t *testing.T) {
	server, err := tempredis.Start(tempredis.Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Term()

	p := NewPool(&redigolib.Pool{
		Dial: func() (redigolib.Conn, error) {
			return redigolib.Dial("unix", server.Socket())
		},
	})
	conn, err := p.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	src := `return redis.call("GET", KEYS[1])`
	script := redis.NewScript(1, src, "")
	if err := conn.ScriptLoad(script); err != nil {
		t.Fatal(err)
	}

	sum := sha1.Sum([]byte(src))
	want := hex.EncodeToString(sum[:])
	if script.Hash != want {
		t.Fatalf("script hash mismatch; want %s, got %s", want, script.Hash)
	}
}
