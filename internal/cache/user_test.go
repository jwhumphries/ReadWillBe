package cache

import (
	"context"
	"testing"
	"time"

	"github.com/jwhumphries/readwillbe/internal/model"
)

func cacheLen(c *UserCache) int {
	count := 0
	c.cache.Range(func(_, _ interface{}) bool {
		count++
		return true
	})
	return count
}

func TestUserCache_Cleanup(t *testing.T) {
	cache := NewUserCache(10 * time.Millisecond)
	go cache.RunCleanup(t.Context(), 5*time.Millisecond)

	user := model.User{
		ID:    1,
		Email: "test@example.com",
	}

	cache.Set(user)

	cached, found := cache.Get(user.ID)
	if !found {
		t.Error("Get found = false, want true")
	}
	if cached.Email != user.Email {
		t.Errorf("Email = %q, want %q", cached.Email, user.Email)
	}

	deadline := time.After(time.Second)
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for cacheLen(cache) != 0 {
		select {
		case <-deadline:
			t.Fatalf("Cache should be empty after cleanup, has %d entries", cacheLen(cache))
		case <-tick.C:
		}
	}
}

func TestUserCache_RunCleanup_StopsOnCancel(t *testing.T) {
	cache := NewUserCache(time.Minute)
	ctx, cancel := context.WithCancel(t.Context())

	done := make(chan struct{})
	go func() {
		cache.RunCleanup(ctx, time.Hour)
		close(done)
	}()

	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("RunCleanup did not return after its context was cancelled")
	}
}

func TestUserCache_Get_Expired(t *testing.T) {
	ttl := 50 * time.Millisecond
	cache := NewUserCache(ttl)

	user := model.User{ID: 1}
	cache.Set(user)

	time.Sleep(100 * time.Millisecond)

	if _, found := cache.Get(1); found {
		t.Error("Should return false for expired user")
	}
}
