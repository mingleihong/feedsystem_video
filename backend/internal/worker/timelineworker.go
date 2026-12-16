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

type TimelineWorker struct {
	cache *rediscache.Client
}

func NewTimelineWorker(cache *rediscache.Client) *TimelineWorker {
	return &TimelineWorker{cache: cache}
}

func (w *TimelineWorker) process(ctx context.Context, body []byte) error {
	var event events.TimelineEvent
	if err := json.Unmarshal(body, &event); err != nil {
		return fmt.Errorf("%w: %v", events.ErrInvalidEvent, err)
	}
	if event.VideoID == 0 {
		return fmt.Errorf("%w: missing video_id", events.ErrInvalidEvent)
	}

	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	key := w.cache.Key("feed:global_timeline")
	if err := w.cache.ZAdd(ctx, key, redis.Z{
		Score:  float64(event.CreateTime),
		Member: strconv.FormatUint(uint64(event.VideoID), 10),
	}); err != nil {
		return err
	}
	return w.cache.ZRemRangeByRank(ctx, key, 0, -1001)
}
