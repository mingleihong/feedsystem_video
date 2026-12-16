package worker

import (
	"context"
	"errors"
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

const (
	rabbitRetryDelay = 5 * time.Second
	deliveryRetries  = 3
)

type workerTask struct {
	name string
	run  func(context.Context, *rabbitmq.Client) error
}

// Run starts the RabbitMQ workers and reconnects until ctx is canceled.
func Run(ctx context.Context, cfg *config.RabbitMQConfig, sqlDB *gorm.DB, redisClient *rediscache.Client) {
	socialRepo := social.NewSocialRepository(sqlDB)
	videoRepo := video.NewVideoRepository(sqlDB)
	likeRepo := video.NewLikeRepository(sqlDB)
	commentRepo := video.NewCommentRepository(sqlDB)
	notifications := notification.NewRepository(sqlDB)

	tasks := []workerTask{{
		name: "OutboxPoller",
		run: func(ctx context.Context, mq *rabbitmq.Client) error {
			publisher, err := mq.NewPublisher(true)
			if err != nil {
				return err
			}
			defer publisher.Close()
			return RunOutboxPoller(ctx, sqlDB, publisher)
		},
	}}
	addConsumer := func(queue string, handler rabbitmq.Handler, options rabbitmq.ConsumeOptions, ready func(context.Context) bool) {
		tasks = append(tasks, workerTask{
			name: queue,
			run: func(ctx context.Context, mq *rabbitmq.Client) error {
				if ready != nil && !ready(ctx) {
					return errors.New("notifications schema is awaiting API migration")
				}
				return mq.Consume(ctx, queue, handler, options)
			},
		})
	}

	discardAfterRetries := rabbitmq.ConsumeOptions{Retries: deliveryRetries, OnFailure: rabbitmq.Discard}
	addConsumer(rabbitmq.SocialQueue, NewSocialWorker(socialRepo).process, discardAfterRetries, nil)
	addConsumer(rabbitmq.LikeQueue, NewLikeWorker(likeRepo, videoRepo).process, discardAfterRetries, nil)
	addConsumer(rabbitmq.CommentQueue, NewCommentWorker(commentRepo, videoRepo).process, discardAfterRetries, nil)

	var broadcast *notification.Broadcast
	if redisClient != nil {
		broadcast = notification.NewBroadcast(redisClient)
		addConsumer(rabbitmq.PopularityQueue, NewPopularityWorker(redisClient).process, discardAfterRetries, nil)
		handleTimeline := func(ctx context.Context, _ string, body []byte) error {
			return processTimelineEvent(ctx, redisClient, body)
		}
		addConsumer(rabbitmq.TimelineQueue, handleTimeline, rabbitmq.ConsumeOptions{OnFailure: rabbitmq.Requeue}, nil)
	}

	handleNotification := NewNotificationWorker(notifications, videoRepo, broadcast).process
	notificationOptions := rabbitmq.ConsumeOptions{Retries: deliveryRetries, OnFailure: rabbitmq.DeadLetter}
	for _, queue := range []string{rabbitmq.LikeNotificationQueue, rabbitmq.CommentNotificationQueue, rabbitmq.FollowNotificationQueue} {
		addConsumer(queue, handleNotification, notificationOptions, notifications.Ready)
	}

	for ctx.Err() == nil {
		mq, err := rabbitmq.Open(cfg)
		if err == nil {
			err = runSession(ctx, mq, tasks)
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

func runSession(ctx context.Context, mq *rabbitmq.Client, tasks []workerTask) error {
	connClosed := mq.NotifyClose()
	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	workers.Add(len(tasks))
	for _, task := range tasks {
		go func() {
			defer workers.Done()
			for ctx.Err() == nil {
				if err := task.run(ctx, mq); err != nil && ctx.Err() == nil {
					log.Printf("%s: %v", task.name, err)
				}
				if !waitForRetry(ctx, rabbitRetryDelay) {
					return
				}
			}
		}()
	}

	var err error
	select {
	case <-ctx.Done():
		err = ctx.Err()
	case closeErr := <-connClosed:
		if closeErr == nil {
			err = errors.New("rabbitmq connection closed")
		} else {
			err = closeErr
		}
	}
	cancel()
	workers.Wait()
	return err
}
