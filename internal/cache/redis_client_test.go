package cache_test

import (
	"railcompanion/internal/cache"
	"testing"
)

func TestInitRedis(t *testing.T) {
	addr := "localhost:6379"
	rdb, err := cache.InitRedis(addr)
	if err != nil {
		t.Fatalf("Failed to connect to Redis container: %v", err)
	}
	defer rdb.Close()
	t.Log("Successfully connected to Redis container!")
}
