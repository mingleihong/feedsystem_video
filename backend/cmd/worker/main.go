package main

import (
	"context"
	"feedsystem_video_go/internal/config"
	"feedsystem_video_go/internal/db"
	mqrabbit "feedsystem_video_go/internal/middleware/rabbitmq"
	rediscache "feedsystem_video_go/internal/middleware/redis"
	"feedsystem_video_go/internal/notification"
	"feedsystem_video_go/internal/observability"
	"feedsystem_video_go/internal/social"
	"feedsystem_video_go/internal/video"
	"feedsystem_video_go/internal/worker"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	amqp "github.com/rabbitmq/amqp091-go"
	"gorm.io/gorm"
)

const (
	socialExchange   = "social.events"
	socialQueue      = "social.events"
	socialBindingKey = "social.*"

	likeExchange   = "like.events"
	likeQueue      = "like.events"
	likeBindingKey = "like.*"

	commentExchange   = "comment.events"
	commentQueue      = "comment.events"
	commentBindingKey = "comment.*"

	popularityExchange   = "video.popularity.events"
	popularityQueue      = "video.popularity.events"
	popularityBindingKey = "video.popularity.*"
)

func connectWithRetry(name string, maxRetries int, fn func() error) {
	for i := 0; i < maxRetries; i++ {
		if err := fn(); err == nil {
			return
		}
		wait := time.Duration(1<<i) * time.Second
		if wait > 30*time.Second {
			wait = 30 * time.Second
		}
		log.Printf("%s 不可用，%v 后重试 (%d/%d)...", name, wait, i+1, maxRetries)
		time.Sleep(wait)
	}
	log.Fatalf("%s: 超过最大重试次数", name)
}

// runWorkerWithRetry 在同一连接上为每个任务单独重建 Channel。
func runWorkerWithRetry(ctx context.Context, name string, conn *amqp.Connection, fn func(*amqp.Channel) error) {
	for ctx.Err() == nil {
		ch, err := conn.Channel()
		if err != nil {
			log.Printf("%s: 创建 Channel 失败: %v", name, err)
		} else {
			if err := ch.Qos(50, 0, false); err != nil {
				log.Printf("%s: QoS 设置失败: %v", name, err)
			} else {
				log.Printf("%s started", name)
				if err := fn(ch); err != nil && ctx.Err() == nil {
					log.Printf("%s: %v", name, err)
				}
			}
			_ = ch.Close()
		}
		if !waitForReconnect(ctx) {
			return
		}
	}
}

func waitForReconnect(ctx context.Context) bool {
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func main() {
	// 本地从 backend/ 启动，读取仓库根目录的 .env。
	_ = godotenv.Load("../.env")
	// 加载配置
	configPath := os.Getenv("CONFIG_PATH")
	if configPath == "" {
		configPath = "configs/config.yaml"
	}
	log.Printf("Loading config from %s", configPath)
	cfg, usedDefault, err := config.LoadLocalDev(configPath)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}
	if usedDefault {
		log.Printf("Config File %s not found, using default local config", configPath)
	} else {
		log.Printf("Config loaded from file: %s", configPath)
	}
	// 连接数据库（带重试）
	var sqlDB *gorm.DB
	connectWithRetry("MySQL", 10, func() error {
		var err error
		sqlDB, err = db.NewDB(cfg.Database)
		return err
	})
	defer db.CloseDB(sqlDB)

	redisClient, err := rediscache.NewFromEnv(&cfg.Redis)
	var cache *rediscache.Client
	if err != nil {
		log.Printf("Redis config error: %v", err)
	} else {
		defer redisClient.Close()
		pingCtx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		err := redisClient.Ping(pingCtx)
		cancel()
		if err != nil {
			log.Printf("Redis not available (popularity worker disabled): %v", err)
		} else {
			cache = redisClient
			log.Printf("Redis connected")
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pprofServer, err := observability.NewPprofServer(
		"Worker",
		cfg.ObservabilityConfig.Pprof.Enabled,
		cfg.ObservabilityConfig.Pprof.WorkerAddr,
	)
	if err != nil {
		log.Printf("Failed to start worker pprof server: %v", err)
	}
	if pprofServer != nil {
		defer pprofServer.Close()
	}

	for ctx.Err() == nil {
		rmq, err := mqrabbit.NewRabbitMQ(&cfg.RabbitMQ)
		if err == nil {
			err = runWorkers(ctx, rmq.Conn, sqlDB, cache, redisClient)
			_ = rmq.Close()
		}
		if ctx.Err() != nil {
			break
		}
		log.Printf("Worker RabbitMQ: %v，5 秒后重连", err)
		if !waitForReconnect(ctx) {
			break
		}
	}
	log.Printf("Worker stopped")
}

func runWorkers(ctx context.Context, conn *amqp.Connection, sqlDB *gorm.DB, cache, redisClient *rediscache.Client) error {
	connClosed := conn.NotifyClose(make(chan *amqp.Error, 1))
	if err := declareTopology(conn, cache != nil); err != nil {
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
			runWorkerWithRetry(ctx, name, conn, run)
		}()
	}

	socialRepo := social.NewSocialRepository(sqlDB)
	videoRepo := video.NewVideoRepository(sqlDB)
	likeRepo := video.NewLikeRepository(sqlDB)
	commentRepo := video.NewCommentRepository(sqlDB)
	notifications := notification.NewRepository(sqlDB)
	var broadcast *notification.Broadcast
	if redisClient != nil {
		broadcast = notification.NewBroadcast(redisClient)
	}

	start("SocialWorker", func(ch *amqp.Channel) error {
		return worker.NewSocialWorker(ch, socialRepo, socialQueue).Run(ctx)
	})
	start("LikeWorker", func(ch *amqp.Channel) error {
		return worker.NewLikeWorker(ch, likeRepo, videoRepo, likeQueue).Run(ctx)
	})
	start("CommentWorker", func(ch *amqp.Channel) error {
		return worker.NewCommentWorker(ch, commentRepo, videoRepo, commentQueue).Run(ctx)
	})
	if cache != nil {
		start("PopularityWorker", func(ch *amqp.Channel) error {
			return worker.NewPopularityWorker(ch, cache, popularityQueue).Run(ctx)
		})
	}
	start("OutboxPoller", func(ch *amqp.Channel) error {
		mq, err := mqrabbit.NewTimelineMQ(ch)
		if err != nil {
			return err
		}
		return worker.RunOutboxPoller(ctx, sqlDB, mq)
	})
	if redisClient != nil {
		start("TimelineConsumer", func(ch *amqp.Channel) error {
			return worker.RunTimelineConsumer(ctx, ch, redisClient)
		})
	}
	for _, queue := range []string{mqrabbit.LikeNotificationQueue, mqrabbit.CommentNotificationQueue, mqrabbit.FollowNotificationQueue} {
		start(queue, func(ch *amqp.Channel) error {
			if !notifications.Ready(ctx) {
				return fmt.Errorf("notifications schema is awaiting API migration")
			}
			return worker.NewNotificationWorker(ch, queue, notifications, videoRepo, broadcast).Run(ctx)
		})
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case err, ok := <-connClosed:
		if ok {
			return err
		}
		return amqp.ErrClosed
	}
}

func declareTopology(conn *amqp.Connection, popularityEnabled bool) error {
	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	defer ch.Close()

	for _, topic := range []struct{ exchange, queue, binding string }{
		{socialExchange, socialQueue, socialBindingKey},
		{likeExchange, likeQueue, likeBindingKey},
		{commentExchange, commentQueue, commentBindingKey},
	} {
		if err := mqrabbit.DeclareTopic(ch, topic.exchange, topic.queue, topic.binding); err != nil {
			return fmt.Errorf("declare %s: %w", topic.queue, err)
		}
	}
	if popularityEnabled {
		if err := mqrabbit.DeclareTopic(ch, popularityExchange, popularityQueue, popularityBindingKey); err != nil {
			return fmt.Errorf("declare %s: %w", popularityQueue, err)
		}
	}
	if err := mqrabbit.DeclareNotificationQueues(ch); err != nil {
		return err
	}
	if err := mqrabbit.DeclareTimelineQueue(ch); err != nil {
		return fmt.Errorf("declare %s: %w", mqrabbit.TimelineQueue, err)
	}
	return nil
}
