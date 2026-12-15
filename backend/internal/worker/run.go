package worker

import (
	"context"
	"errors"
	"feedsystem_video_go/internal/config"
	mqrabbit "feedsystem_video_go/internal/middleware/rabbitmq"
	rediscache "feedsystem_video_go/internal/middleware/redis"
	"feedsystem_video_go/internal/notification"
	"feedsystem_video_go/internal/social"
	"feedsystem_video_go/internal/video"
	"fmt"
	"log"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"gorm.io/gorm"
)

const rabbitRetryDelay = 5 * time.Second

// Run starts the RabbitMQ workers and reconnects until ctx is canceled.
func Run(ctx context.Context, cfg *config.RabbitMQConfig, sqlDB *gorm.DB, redisClient *rediscache.Client) {
	for ctx.Err() == nil {
		mq, err := mqrabbit.NewRabbitMQ(cfg)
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

func runWorkers(ctx context.Context, mq *mqrabbit.RabbitMQ, sqlDB *gorm.DB, redisClient *rediscache.Client) error {
	connClosed := mq.Conn.NotifyClose(make(chan *amqp.Error, 1))
	if err := mq.DeclareWorkerQueues(redisClient != nil); err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	defer func() {
		cancel()
		workers.Wait()
	}()
	start := func(name string, run func(*amqp.Channel) error) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			runWorkerWithRetry(ctx, mq, name, run)
		}()
	}

	socialRepo := social.NewSocialRepository(sqlDB)
	videoRepo := video.NewVideoRepository(sqlDB)
	likeRepo := video.NewLikeRepository(sqlDB)
	commentRepo := video.NewCommentRepository(sqlDB)
	notifications := notification.NewRepository(sqlDB)

	start("SocialWorker", func(ch *amqp.Channel) error {
		return NewSocialWorker(ch, socialRepo, mqrabbit.SocialQueue).Run(ctx)
	})
	start("LikeWorker", func(ch *amqp.Channel) error {
		return NewLikeWorker(ch, likeRepo, videoRepo, mqrabbit.LikeQueue).Run(ctx)
	})
	start("CommentWorker", func(ch *amqp.Channel) error {
		return NewCommentWorker(ch, commentRepo, videoRepo, mqrabbit.CommentQueue).Run(ctx)
	})
	start("OutboxPoller", func(ch *amqp.Channel) error {
		timelineMQ, err := mqrabbit.NewTimelineMQ(ch)
		if err != nil {
			return err
		}
		return RunOutboxPoller(ctx, sqlDB, timelineMQ)
	})

	var broadcast *notification.Broadcast
	if redisClient != nil {
		broadcast = notification.NewBroadcast(redisClient)
		start("PopularityWorker", func(ch *amqp.Channel) error {
			return NewPopularityWorker(ch, redisClient, mqrabbit.PopularityQueue).Run(ctx)
		})
		start("TimelineConsumer", func(ch *amqp.Channel) error {
			return RunTimelineConsumer(ctx, ch, redisClient)
		})
	}
	for _, queue := range []string{mqrabbit.LikeNotificationQueue, mqrabbit.CommentNotificationQueue, mqrabbit.FollowNotificationQueue} {
		start(queue, func(ch *amqp.Channel) error {
			if !notifications.Ready(ctx) {
				return errors.New("notifications schema is awaiting API migration")
			}
			return NewNotificationWorker(ch, queue, notifications, videoRepo, broadcast).Run(ctx)
		})
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-connClosed:
		if err != nil {
			return err
		}
		return amqp.ErrClosed
	}
}

func runWorkerWithRetry(ctx context.Context, mq *mqrabbit.RabbitMQ, name string, run func(*amqp.Channel) error) {
	for ctx.Err() == nil {
		if err := runWorkerChannel(mq, name, run); err != nil && ctx.Err() == nil {
			log.Printf("%s: %v", name, err)
		}
		if !waitForRetry(ctx, rabbitRetryDelay) {
			return
		}
	}
}

func runWorkerChannel(mq *mqrabbit.RabbitMQ, name string, run func(*amqp.Channel) error) error {
	ch, err := mq.NewChannel()
	if err != nil {
		return fmt.Errorf("open channel: %w", err)
	}
	defer ch.Close()
	if err := ch.Qos(50, 0, false); err != nil {
		return fmt.Errorf("set channel QoS: %w", err)
	}
	log.Printf("%s started", name)
	return run(ch)
}
