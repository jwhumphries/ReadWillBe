package cache

import (
	"context"
	"testing"
	"time"

	"readwillbe/internal/model"

	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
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
		Model: gorm.Model{ID: 1},
		Email: "test@example.com",
	}

	cache.Set(user)

	cached, found := cache.Get(user.ID)
	assert.True(t, found)
	assert.Equal(t, user.Email, cached.Email)

	assert.Eventually(t, func() bool { return cacheLen(cache) == 0 },
		time.Second, 5*time.Millisecond, "Cache should be empty after cleanup")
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

	user := model.User{Model: gorm.Model{ID: 1}}
	cache.Set(user)

	time.Sleep(100 * time.Millisecond)

	_, found := cache.Get(1)
	assert.False(t, found, "Should return false for expired user")
}
