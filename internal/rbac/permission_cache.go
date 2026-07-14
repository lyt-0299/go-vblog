package rbac

import (
	"sync"
	"time"
)

// PermissionSet 用 map 的 key 表示成员关系；value 不承载业务数据。
type PermissionSet map[string]struct{}

func NewPermissionSet(codes []string) PermissionSet {
	set := make(PermissionSet, len(codes))
	for _, code := range codes {
		set[code] = struct{}{}
	}
	return set
}

func (s PermissionSet) Has(code string) bool {
	_, exists := s[code]
	return exists
}

func clonePermissionSet(source PermissionSet) PermissionSet {
	cloned := make(PermissionSet, len(source))
	for code := range source {
		cloned[code] = struct{}{}
	}
	return cloned
}

type permissionCacheEntry struct {
	set       PermissionSet
	expiresAt time.Time
}

// PermissionCache 是 stage10 的 Go 并发实验，不接入生产请求链。
// 它演示 map 所有权、RWMutex 和可测试时钟；多实例失效会在后续阶段实现。
type PermissionCache struct {
	mu      sync.RWMutex
	entries map[uint]permissionCacheEntry
	ttl     time.Duration
}

func NewPermissionCache(ttl time.Duration) *PermissionCache {
	if ttl <= 0 {
		ttl = time.Minute
	}
	return &PermissionCache{entries: make(map[uint]permissionCacheEntry), ttl: ttl}
}

func (c *PermissionCache) Get(userID uint, now time.Time) (PermissionSet, bool) {
	c.mu.RLock()
	entry, ok := c.entries[userID]
	c.mu.RUnlock()
	if !ok || !now.Before(entry.expiresAt) {
		return nil, false
	}
	return clonePermissionSet(entry.set), true
}

func (c *PermissionCache) Put(userID uint, set PermissionSet, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[userID] = permissionCacheEntry{
		set:       clonePermissionSet(set),
		expiresAt: now.Add(c.ttl),
	}
}

func (c *PermissionCache) Delete(userID uint) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, userID)
}
