package worker

import (
	"context"
	"log"
	"sync"
	"time"

	"feedsystem_video_go/internal/config"
	"feedsystem_video_go/internal/middleware/rabbitmq"
	rediscache "feedsystem_video_go/internal/middleware/redis"
	"feedsystem_video_go/internal/notification"
	"feedsystem_video_go/internal/social"
	"feedsystem_video_go/internal/video"

	"gorm.io/gorm"
)

const rabbitRetryDelay = 5 * time.Second

// Run starts the RabbitMQ workers and reconnects until ctx is canceled.
func Run(ctx context.Context, cfg *config.RabbitMQConfig, sqlDB *gorm.DB, redisClient *rediscache.Client) {
	for ctx.Err() == nil {
		// Open declares the topology before workers start using it.
		mq, err := rabbitmq.Open(cfg)
		if err == nil {
			err = runWorkers(ctx, mq, sqlDB, redisClient)
			_ = mq.Close()
		}
		if ctx.Err() != nil {
			return
		}
		log.Printf("Worker RabbitMQ: %v，%v 后重连", err, rabbitRetryDelay)
		if !waitForRetry(ctx, rabbitRetryDelay) {
			return
		}
	}
}

func runWorkers(ctx context.Context, mq *rabbitmq.Client, sqlDB *gorm.DB, redisClient *rediscache.Client) error {
	ctx, cancel := context.WithCancel(ctx)

	videos := video.NewVideoRepository(sqlDB)
	var broadcast *notification.Broadcast
	if redisClient != nil {
		broadcast = notification.NewBroadcast(redisClient)
	}
	notifications := NewNotificationWorker(notification.NewRepository(sqlDB), videos, broadcast)
	handlers := map[string]rabbitmq.Handler{
		rabbitmq.SocialQueue:              NewSocialWorker(social.NewSocialRepository(sqlDB)).process,
		rabbitmq.LikeQueue:                NewLikeWorker(video.NewLikeRepository(sqlDB), videos).process,
		rabbitmq.CommentQueue:             NewCommentWorker(video.NewCommentRepository(sqlDB), videos).process,
		rabbitmq.LikeNotificationQueue:    notifications.processLike,
		rabbitmq.CommentNotificationQueue: notifications.processComment,
		rabbitmq.FollowNotificationQueue:  notifications.processFollow,
	}
	if redisClient != nil {
		handlers[rabbitmq.PopularityQueue] = NewPopularityWorker(redisClient).process
		handlers[rabbitmq.TimelineQueue] = NewTimelineWorker(redisClient).process
	}

	stopped := make(chan error, len(handlers))
	for queue, process := range handlers {
		go mq.Consume(ctx, queue, process, stopped)
	}

	var outbox sync.WaitGroup
	outbox.Add(1)
	go runOutboxWorker(ctx, &outbox, mq, sqlDB)

	err := <-stopped
	cancel()
	for range len(handlers) - 1 {
		<-stopped
	}
	outbox.Wait()
	return err
}
