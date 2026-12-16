package worker

import (
	"context"
	"errors"
	"feedsystem_video_go/internal/video"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type timelinePublisher interface {
	PublishVideo(ctx context.Context, videoID uint, createTime time.Time) error
}

func RunOutboxPoller(ctx context.Context, db *gorm.DB, publisher timelinePublisher) error {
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
			sent, err := publishOutboxMessage(ctx, db, publisher, id)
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

func publishOutboxMessage(ctx context.Context, db *gorm.DB, publisher timelinePublisher, id uint) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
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
		if err := publisher.PublishVideo(ctx, message.VideoID, message.CreateTime); err != nil {
			return err
		}
		published = true
		return tx.Delete(&message).Error
	})
	return published, err
}
