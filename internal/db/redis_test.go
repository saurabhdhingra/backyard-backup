package db

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// TestRedisBackupRestore exercises the logical Dump/Restore round-trip against a
// real Redis. It is skipped unless REDIS_TEST_ADDR points at a reachable server
// (e.g. REDIS_TEST_ADDR=localhost:6390 go test ./internal/db/).
func TestRedisBackupRestore(t *testing.T) {
	addr := os.Getenv("REDIS_TEST_ADDR")
	if addr == "" {
		t.Skip("set REDIS_TEST_ADDR to run the Redis round-trip test")
	}

	host := addr
	port := 6379
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		host = addr[:i]
		if p, err := strconv.Atoi(addr[i+1:]); err == nil {
			port = p
		}
	}

	r := NewRedis(Config{Type: "redis", Host: host, Port: port})
	if err := r.Connect(); err != nil {
		t.Skipf("cannot reach redis at %s: %v", addr, err)
	}
	defer r.Close()

	ctx := context.Background()
	raw := goredis.NewClient(&goredis.Options{Addr: addr})
	defer raw.Close()
	raw.FlushAll(ctx)

	// Seed a few types.
	raw.Set(ctx, "k:str", "hello", 0)
	raw.RPush(ctx, "k:list", "a", "b", "c")
	raw.HSet(ctx, "k:hash", "f1", "v1", "f2", "v2")
	raw.Set(ctx, "k:ttl", "expiring", time.Hour)

	// Dump.
	dir := t.TempDir()
	path, err := r.Dump(dir)
	if err != nil {
		t.Fatalf("Dump: %v", err)
	}

	// Wipe, then restore.
	raw.FlushAll(ctx)
	if n, _ := raw.DBSize(ctx).Result(); n != 0 {
		t.Fatalf("expected empty db after flush, got %d", n)
	}
	if err := r.Restore(path); err != nil {
		t.Fatalf("Restore: %v", err)
	}

	// Verify.
	if v, _ := raw.Get(ctx, "k:str").Result(); v != "hello" {
		t.Fatalf("str restored wrong: %q", v)
	}
	if vs, _ := raw.LRange(ctx, "k:list", 0, -1).Result(); strings.Join(vs, ",") != "a,b,c" {
		t.Fatalf("list restored wrong: %v", vs)
	}
	if v, _ := raw.HGet(ctx, "k:hash", "f2").Result(); v != "v2" {
		t.Fatalf("hash restored wrong: %q", v)
	}
	if ttl, _ := raw.TTL(ctx, "k:ttl").Result(); ttl <= 0 {
		t.Fatalf("ttl not preserved: %v", ttl)
	}
}
