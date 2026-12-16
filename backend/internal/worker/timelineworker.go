package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"feedsystem_video_go/internal/events"
	rediscache "feedsystem_video_go/internal/middleware/redis"

	redis "github.com/redis/go-redis/v9"
)

func processTimelineEvent(ctx context.Context, cache *rediscache.Client, body []byte) error {
	var event events.TimelineEvent
	if err := json.Unmarshal(body, &event); err != nil {
		return fmt.Errorf("%w: %v", events.ErrInvalidEvent, err)
	}
	if event.VideoID == 0 {
		return fmt.Errorf("%w: missing video_id", events.ErrInvalidEvent)
	}

	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	key := cache.Key("feed:global_timeline")
	if err := cache.ZAdd(ctx, key, redis.Z{
		Score:  float64(event.CreateTime),
		Member: strconv.FormatUint(uint64(event.VideoID), 10),
	}); err != nil {
		return err
	}
	return cache.ZRemRangeByRank(ctx, key, 0, -1001)
}
