package db

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// Redis backs up a running Redis instance *logically*: it SCANs every key,
// serializes each with DUMP (preserving type + TTL), and writes a portable
// snapshot file. Restore replays those with RESTORE, so it works against a live
// server without stopping it or swapping RDB files.
type Redis struct {
	Config Config
	client *goredis.Client
}

func NewRedis(cfg Config) *Redis {
	return &Redis{Config: cfg}
}

func (r *Redis) Connect() error {
	var opts *goredis.Options
	if r.Config.DSN != "" {
		o, err := goredis.ParseURL(r.Config.DSN)
		if err != nil {
			return fmt.Errorf("parsing redis DSN: %w", err)
		}
		opts = o
	} else {
		opts = &goredis.Options{
			Addr:     fmt.Sprintf("%s:%d", r.Config.Host, r.Config.Port),
			Password: r.Config.Password,
		}
		if r.Config.DBName != "" {
			if n, err := strconv.Atoi(r.Config.DBName); err == nil {
				opts.DB = n
			}
		}
	}

	r.client = goredis.NewClient(opts)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := r.client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("failed to ping redis: %w", err)
	}
	return nil
}

func (r *Redis) Close() error {
	if r.client != nil {
		return r.client.Close()
	}
	return nil
}

// Dump writes a snapshot file: one record per key as
//
//	base64(key) \t ttlMillis \t base64(DUMP payload)
func (r *Redis) Dump(destinationPath string) (string, error) {
	ctx := context.Background()
	fileName := fmt.Sprintf("redis_%s.rdump", time.Now().Format("20060102_150405"))
	fullPath := filepath.Join(destinationPath, fileName)

	f, err := os.Create(fullPath)
	if err != nil {
		return "", fmt.Errorf("creating snapshot file: %w", err)
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	defer w.Flush()

	var cursor uint64
	for {
		keys, next, err := r.client.Scan(ctx, cursor, "*", 500).Result()
		if err != nil {
			return "", fmt.Errorf("scanning keys: %w", err)
		}
		for _, key := range keys {
			serialized, err := r.client.Dump(ctx, key).Result()
			if err == goredis.Nil {
				continue // key expired between scan and dump
			}
			if err != nil {
				return "", fmt.Errorf("dumping key %q: %w", key, err)
			}
			ttl, err := r.client.PTTL(ctx, key).Result()
			if err != nil {
				return "", fmt.Errorf("reading ttl for %q: %w", key, err)
			}
			ttlMs := int64(0)
			if ttl > 0 {
				ttlMs = ttl.Milliseconds()
			}
			fmt.Fprintf(w, "%s\t%d\t%s\n",
				base64.StdEncoding.EncodeToString([]byte(key)),
				ttlMs,
				base64.StdEncoding.EncodeToString([]byte(serialized)),
			)
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}

	return fullPath, nil
}

func (r *Redis) Restore(sourcePath string) error {
	ctx := context.Background()
	f, err := os.Open(sourcePath)
	if err != nil {
		return fmt.Errorf("opening snapshot file: %w", err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 1024*1024), 64*1024*1024) // allow large values
	for scanner.Scan() {
		parts := strings.SplitN(scanner.Text(), "\t", 3)
		if len(parts) != 3 {
			continue
		}
		key, err := base64.StdEncoding.DecodeString(parts[0])
		if err != nil {
			return fmt.Errorf("decoding key: %w", err)
		}
		ttlMs, _ := strconv.ParseInt(parts[1], 10, 64)
		serialized, err := base64.StdEncoding.DecodeString(parts[2])
		if err != nil {
			return fmt.Errorf("decoding value: %w", err)
		}
		// REPLACE overwrites an existing key; 0 TTL means persist.
		if err := r.client.RestoreReplace(ctx, string(key),
			time.Duration(ttlMs)*time.Millisecond, string(serialized)).Err(); err != nil {
			return fmt.Errorf("restoring key %q: %w", key, err)
		}
	}
	return scanner.Err()
}
