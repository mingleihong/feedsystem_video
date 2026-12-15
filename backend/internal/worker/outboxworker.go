package worker

import (
	"context"
	"encoding/json"
	"errors"
	"feedsystem_video_go/internal/middleware/rabbitmq"
	rediscache "feedsystem_video_go/internal/middleware/redis"
	"feedsystem_video_go/internal/video"
	"fmt"
	"strconv"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	redis "github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func RunOutboxPoller(ctx context.Context, db *gorm.DB, mq *rabbitmq.TimelineMQ) error {
	for ctx.Err() == nil {
		var ids []uint
		if err := db.WithContext(ctx).Model(&video.OutboxMsg{}).
			Where("status = ?", "pending").
			Order("create_time ASC, id ASC").
			Limit(100).
			Pluck("id", &ids).Error; err != nil {
			return err
		}

		published := false
		for _, id := range ids {
			sent, err := publishOutboxMessage(ctx, db, mq, id)
			if err != nil {
				return fmt.Errorf("outbox message %d: %w", id, err)
			}
			published = published || sent
		}
		if !published && !waitForRetry(ctx, time.Second) {
			break
		}
	}
	return ctx.Err()
}

func publishOutboxMessage(ctx context.Context, db *gorm.DB, mq *rabbitmq.TimelineMQ, id uint) (bool, error) {
	published := false
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var message video.OutboxMsg
		err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("status = ?", "pending").
			Take(&message, id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := mq.PublishVideo(ctx, message.VideoID, message.CreateTime); err != nil {
			return err
		}
		published = true
		return tx.Delete(&message).Error
	})
	return published, err
}

func RunTimelineConsumer(ctx context.Context, ch *amqp.Channel, cache *rediscache.Client) error {
	deliveries, err := ch.ConsumeWithContext(ctx, rabbitmq.TimelineQueue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case d, ok := <-deliveries:
			if !ok {
				return errors.New("timeline deliveries channel closed")
			}
			var event rabbitmq.TimelineEvent
			if err := json.Unmarshal(d.Body, &event); err != nil || event.VideoID == 0 {
				if err := d.Nack(false, false); err != nil {
					return err
				}
				continue
			}
			if err := updateTimeline(ctx, cache, event); err != nil {
				return errors.Join(err, d.Nack(false, true))
			}
			if err := d.Ack(false); err != nil {
				return err
			}
		}
	}
}

func updateTimeline(ctx context.Context, cache *rediscache.Client, event rabbitmq.TimelineEvent) error {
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
