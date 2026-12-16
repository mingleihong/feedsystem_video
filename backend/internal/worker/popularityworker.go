package worker

import (
	"context"
	"encoding/json"

	"feedsystem_video_go/internal/events"
	rediscache "feedsystem_video_go/internal/middleware/redis"
	"feedsystem_video_go/internal/video"
)

type PopularityWorker struct {
	cache *rediscache.Client
}

func NewPopularityWorker(cache *rediscache.Client) *PopularityWorker {
	return &PopularityWorker{cache: cache}
}

func (w *PopularityWorker) process(ctx context.Context, _ string, body []byte) error {
	var evt events.PopularityEvent
	if err := json.Unmarshal(body, &evt); err != nil {
		return nil
	}
	if evt.VideoID == 0 || evt.Change == 0 {
		return nil
	}
	return video.UpdatePopularityCache(ctx, w.cache, evt.VideoID, evt.Change)
}
