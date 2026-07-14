package rbac

import (
	"sync"
	"testing"
	"time"
)

func TestPermissionSetOwnership(t *testing.T) {
	now := time.Date(2026, time.July, 14, 12, 0, 0, 0, time.UTC)
	cache := NewPermissionCache(time.Minute)
	original := NewPermissionSet([]string{PermissionK8sPodList})
	cache.Put(7, original, now)

	// Put 保存副本：调用方之后改 original 不能污染缓存。
	original[PermissionK8sPodExec] = struct{}{}
	got, ok := cache.Get(7, now)
	if !ok || got.Has(PermissionK8sPodExec) {
		t.Fatalf("cache leaked caller mutation: %#v", got)
	}

	// Get 也返回副本：调用方删除结果不能改写下一次读取。
	delete(got, PermissionK8sPodList)
	again, ok := cache.Get(7, now)
	if !ok || !again.Has(PermissionK8sPodList) {
		t.Fatalf("caller mutated cached snapshot: %#v", again)
	}

	if _, ok := cache.Get(7, now.Add(time.Minute)); ok {
		t.Fatal("entry must be expired at expiresAt")
	}
}

func TestPermissionCacheConcurrentAccess(t *testing.T) {
	cache := NewPermissionCache(time.Minute)
	var wg sync.WaitGroup
	for worker := 0; worker < 20; worker++ {
		worker := worker
		wg.Add(1)
		go func() {
			defer wg.Done()
			userID := uint(worker % 4)
			for index := 0; index < 1000; index++ {
				now := time.Now()
				cache.Put(userID, NewPermissionSet([]string{PermissionK8sPodList}), now)
				_, _ = cache.Get(userID, now)
				if index%10 == 0 {
					cache.Delete(userID)
				}
			}
		}()
	}
	wg.Wait()
}
