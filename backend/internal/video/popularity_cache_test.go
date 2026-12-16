package video

import (
	"context"
	"errors"
	"testing"

	"feedsystem_video_go/internal/config"
	rediscache "feedsystem_video_go/internal/middleware/redis"

	"github.com/alicebob/miniredis/v2"
)

func TestUpdatePopularityCacheSkipsCanceledRequest(t *testing.T) {
	server := miniredis.RunT(t)
	cache := rediscache.NewFromEnv(&config.RedisConfig{Host: server.Host(), Port: server.Server().Addr().Port})
	defer cache.Close()
	keys := []string{cache.Key("video:detail:id=%d", 42), cache.Key("video:entity:%d", 42)}
	for _, key := range keys {
		if err := server.Set(key, "cached"); err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := UpdatePopularityCache(ctx, cache, 42, 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("UpdatePopularityCache returned %v, want context.Canceled", err)
	}
	for _, key := range keys {
		if !server.Exists(key) {
			t.Errorf("canceled update deleted %s", key)
		}
	}
}
