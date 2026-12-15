package main

import (
	"context"
	"feedsystem_video_go/internal/config"
	"feedsystem_video_go/internal/db"
	rediscache "feedsystem_video_go/internal/middleware/redis"
	"feedsystem_video_go/internal/observability"
	"feedsystem_video_go/internal/worker"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"gorm.io/gorm"
)

func main() {
	// 本地从 backend/ 启动，读取仓库根目录的 .env。
	_ = godotenv.Load("../.env")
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

	sqlDB, err := connectDatabase(cfg.Database)
	if err != nil {
		log.Fatal(err)
	}
	defer db.CloseDB(sqlDB)

	redisClient := connectRedis(&cfg.Redis)
	defer redisClient.Close()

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

	worker.Run(ctx, &cfg.RabbitMQ, sqlDB, redisClient)
	log.Printf("Worker stopped")
}

func connectDatabase(cfg config.DatabaseConfig) (*gorm.DB, error) {
	const maxAttempts = 10
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		sqlDB, err := db.NewDB(cfg)
		if err == nil {
			return sqlDB, nil
		}
		lastErr = err
		delay := min(time.Second<<attempt, 30*time.Second)
		log.Printf("MySQL 不可用，%v 后重试 (%d/%d): %v", delay, attempt+1, maxAttempts, err)
		time.Sleep(delay)
	}
	return nil, fmt.Errorf("MySQL: 超过最大重试次数: %w", lastErr)
}

func connectRedis(cfg *config.RedisConfig) *rediscache.Client {
	client, err := rediscache.NewFromEnv(cfg)
	if err != nil {
		log.Printf("Redis config error (disabled): %v", err)
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if err := client.Ping(ctx); err != nil {
		log.Printf("Redis not available (disabled): %v", err)
		_ = client.Close()
		return nil
	}

	log.Printf("Redis connected")
	return client
}
