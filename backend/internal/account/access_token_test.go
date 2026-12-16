package account

import (
	"context"
	"crypto/sha256"
	"testing"

	"feedsystem_video_go/internal/auth"
	"feedsystem_video_go/internal/config"
	rediscache "feedsystem_video_go/internal/middleware/redis"

	"github.com/alicebob/miniredis/v2"
)

func TestAccessTokenCacheHitAndInvalidation(t *testing.T) {
	server := miniredis.RunT(t)
	cache := rediscache.NewFromEnv(&config.RedisConfig{Host: server.Host(), Port: server.Server().Addr().Port})
	t.Cleanup(func() { _ = cache.Close() })
	service := NewAccountService(nil, cache)

	token, err := auth.GenerateToken(42, "viewer")
	if err != nil {
		t.Fatal(err)
	}
	key := "v1:auth:access:42"
	digest := sha256.Sum256([]byte(token))
	if err := server.Set(key, string(digest[:])); err != nil {
		t.Fatal(err)
	}
	claims, err := service.VerifyAccessToken(context.Background(), token)
	if err != nil || claims.AccountID != 42 {
		t.Fatalf("cache hit claims = %+v, error = %v", claims, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	service.invalidateAccessToken(ctx, 42)
	if server.Exists(key) {
		t.Fatal("request cancellation prevented cache invalidation after commit")
	}
}
