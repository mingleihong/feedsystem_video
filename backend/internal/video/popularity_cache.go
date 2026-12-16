package video

import (
	"context"
	"strconv"
	"time"

	rediscache "feedsystem_video_go/internal/middleware/redis"
)

// 更新视频流行度缓存
func UpdatePopularityCache(ctx context.Context, cache *rediscache.Client, id uint, change int64) error {
	if cache == nil || id == 0 || change == 0 {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	cacheCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	_ = cache.Del(cacheCtx, cache.Key("video:detail:id=%d", id))
	_ = cache.Del(cacheCtx, cache.Key("video:entity:%d", id))
	cancel()

	if err := ctx.Err(); err != nil {
		return err
	}

	now := time.Now().UTC().Truncate(time.Minute)
	windowKey := cache.Key("hot:video:1m:%s", now.Format("200601021504"))
	member := strconv.FormatUint(uint64(id), 10)

	opCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	_ = cache.ZincrBy(opCtx, windowKey, member, float64(change))
	_ = cache.Expire(opCtx, windowKey, 2*time.Hour)
	return nil
}
