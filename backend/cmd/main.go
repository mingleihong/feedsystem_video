package main

import (
	"context"
	"errors"
	"feedsystem_video_go/internal/config"
	"feedsystem_video_go/internal/db"
	apphttp "feedsystem_video_go/internal/http"
	"feedsystem_video_go/internal/middleware/rabbitmq"
	rediscache "feedsystem_video_go/internal/middleware/redis"
	"feedsystem_video_go/internal/notification"
	"feedsystem_video_go/internal/observability"
	"feedsystem_video_go/internal/storage"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/joho/godotenv"
)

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

	r2, err := storage.NewR2(cfg.R2)
	if err != nil {
		log.Printf("R2 media uploads disabled: %v", err)
	}

	// 连接数据库
	//log.Printf("Database config: %v", cfg.Database)
	sqlDB, err := db.NewDB(cfg.Database)
	if err != nil {
		log.Fatalf("Failed to connect database: %v", err)
	}
	if err := db.AutoMigrate(sqlDB); err != nil {
		log.Fatalf("Failed to auto migrate database: %v", err)
	}
	defer db.CloseDB(sqlDB)

	// 连接 Redis（可选）
	redisClient, err := rediscache.NewFromEnv(&cfg.Redis)
	if err != nil {
		log.Printf("Redis config error (disabled): %v", err)
		redisClient = nil
	} else {
		pingCtx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		err := redisClient.Ping(pingCtx)
		cancel()
		if err != nil {
			log.Printf("Redis not available (disabled): %v", err)
			_ = redisClient.Close()
			redisClient = nil
		} else {
			defer redisClient.Close()
			log.Printf("Redis connected")
		}
	}

	// 连接 RabbitMQ (可选，用于消息队列)
	var eventPublisher apphttp.EventPublisher
	rmq, err := rabbitmq.Open(&cfg.RabbitMQ)
	if err != nil {
		log.Printf("RabbitMQ disabled: %v", err)
	} else {
		publisher, err := rmq.NewPublisher(false)
		if err != nil {
			_ = rmq.Close()
			log.Printf("RabbitMQ publisher disabled: %v", err)
		} else {
			defer rmq.Close()
			defer publisher.Close()
			eventPublisher = publisher
			log.Printf("RabbitMQ connected")
		}
	}
	// Pprof
	pprofServer, err := observability.NewPprofServer(
		"API",
		cfg.ObservabilityConfig.Pprof.Enabled,
		cfg.ObservabilityConfig.Pprof.ApiAddr,
	)
	if err != nil {
		log.Printf("Failed to start API pprof server: %v", err)
	}
	if pprofServer != nil {
		defer pprofServer.Close()
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	notifications := apphttp.NewNotificationHandler(notification.NewRepository(sqlDB))
	if redisClient != nil {
		go notification.NewBroadcast(redisClient).Listen(ctx, notifications.Push)
	}

	server := &http.Server{
		Addr:        ":" + strconv.Itoa(cfg.Server.Port),
		Handler:     apphttp.SetRouter(sqlDB, redisClient, eventPublisher, r2, notifications),
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	serverErr := make(chan error, 1)
	go func() {
		serverErr <- server.ListenAndServe()
	}()
	log.Printf("Server is running on port %d", cfg.Server.Port)
	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Failed to run server: %v", err)
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("API shutdown: %v", err)
		}
	}
}
