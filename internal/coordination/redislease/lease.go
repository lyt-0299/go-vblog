package redislease

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

var (
	ErrNotAcquired = errors.New("lease already owned")
	ErrLeaseLost   = errors.New("lease ownership lost")
)

const renewScript = `
if redis.call("GET", KEYS[1]) == ARGV[1] then
  return redis.call("PEXPIRE", KEYS[1], ARGV[2])
end
return 0
`

const releaseScript = `
if redis.call("GET", KEYS[1]) == ARGV[1] then
  return redis.call("DEL", KEYS[1])
end
return 0
`

// Store 是 go-redis Client 的最小方法集；真实 Client 和测试替身都能实现。
type Store interface {
	SetNX(context.Context, string, any, time.Duration) *redis.BoolCmd
	Incr(context.Context, string) *redis.IntCmd
	Eval(context.Context, string, []string, ...any) *redis.Cmd
}

type Lease struct {
	store Store
	key   string
	owner string
	ttl   time.Duration
	token int64
}

func Acquire(ctx context.Context, store Store, key string, ttl time.Duration) (*Lease, error) {
	if store == nil || key == "" || ttl <= 0 {
		return nil, fmt.Errorf("redis store, lease key and positive ttl are required")
	}
	owner := uuid.NewString()
	acquired, err := store.SetNX(ctx, key, owner, ttl).Result()
	if err != nil {
		return nil, fmt.Errorf("acquire redis lease: %w", err)
	}
	if !acquired {
		return nil, ErrNotAcquired
	}

	// token 单调递增；下游写入仍须比较它，不能只相信 Redis key 当前存在。
	token, err := store.Incr(ctx, key+":fencing").Result()
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		_, _ = store.Eval(cleanupCtx, releaseScript, []string{key}, owner).Result()
		cancel()
		return nil, fmt.Errorf("allocate fencing token: %w", err)
	}
	return &Lease{store: store, key: key, owner: owner, ttl: ttl, token: token}, nil
}

func (l *Lease) FencingToken() int64 { return l.token }

func (l *Lease) Renew(ctx context.Context) error {
	result, err := l.store.Eval(ctx, renewScript, []string{l.key}, l.owner, l.ttl.Milliseconds()).Int64()
	if err != nil {
		return fmt.Errorf("renew redis lease: %w", err)
	}
	if result != 1 {
		return ErrLeaseLost
	}
	return nil
}

func (l *Lease) Release(ctx context.Context) error {
	result, err := l.store.Eval(ctx, releaseScript, []string{l.key}, l.owner).Int64()
	if err != nil {
		return fmt.Errorf("release redis lease: %w", err)
	}
	if result == 0 {
		return ErrLeaseLost
	}
	return nil
}
