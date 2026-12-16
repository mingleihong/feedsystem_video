package worker

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"sync/atomic"

	"feedsystem_video_go/internal/events"
	"feedsystem_video_go/internal/notification"
	"feedsystem_video_go/internal/video"

	"gorm.io/gorm"
)

type NotificationWorker struct {
	repo        *notification.Repository
	videos      *video.VideoRepository
	broadcast   *notification.Broadcast
	schemaReady atomic.Bool
}

func NewNotificationWorker(repo *notification.Repository, videos *video.VideoRepository, broadcast *notification.Broadcast) *NotificationWorker {
	return &NotificationWorker{repo: repo, videos: videos, broadcast: broadcast}
}

func (w *NotificationWorker) processLike(ctx context.Context, body []byte) error {
	var event events.LikeEvent
	if err := json.Unmarshal(body, &event); err != nil {
		log.Printf("Ignore like notification event: %v", err)
		return nil
	}
	return w.notify(ctx, event.EventID, &notification.Notification{
		SenderID: event.UserID, TargetID: event.VideoID, Type: "like", Content: "点赞了你的视频",
	})
}

func (w *NotificationWorker) processComment(ctx context.Context, body []byte) error {
	var event events.CommentEvent
	if err := json.Unmarshal(body, &event); err != nil {
		log.Printf("Ignore comment notification event: %v", err)
		return nil
	}
	return w.notify(ctx, event.EventID, &notification.Notification{
		SenderID: event.AuthorID, TargetID: event.VideoID, Type: "comment", Content: "评论了你的视频",
	})
}

func (w *NotificationWorker) processFollow(ctx context.Context, body []byte) error {
	var event events.SocialEvent
	if err := json.Unmarshal(body, &event); err != nil {
		log.Printf("Ignore follow notification event: %v", err)
		return nil
	}
	if event.VloggerID == 0 {
		log.Print("Ignore follow notification event: missing recipient")
		return nil
	}
	return w.notify(ctx, event.EventID, &notification.Notification{
		RecipientID: event.VloggerID, SenderID: event.FollowerID, TargetID: event.FollowerID,
		Type: "follow", Content: "关注了你",
	})
}

func (w *NotificationWorker) notify(ctx context.Context, eventID string, n *notification.Notification) error {
	if n.SenderID == 0 || n.TargetID == 0 {
		log.Printf("Ignore %s notification event: missing sender or target", n.Type)
		return nil
	}
	if eventID != "" {
		n.EventID = &eventID
	}

	for !w.schemaReady.Load() {
		if w.repo.Ready(ctx) {
			w.schemaReady.Store(true)
			break
		}
		log.Print("notifications schema is awaiting API migration")
		if !waitForRetry(ctx, rabbitRetryDelay) {
			return ctx.Err()
		}
	}
	if n.RecipientID == 0 {
		target, err := w.videos.GetByID(ctx, n.TargetID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if target.AuthorID == 0 || target.AuthorID == n.SenderID {
			return nil
		}
		n.RecipientID = target.AuthorID
	}

	created, err := w.repo.Create(ctx, n)
	if err != nil {
		return err
	}
	if created && w.broadcast != nil {
		if err := w.broadcast.Publish(ctx, *n); err != nil {
			log.Printf("Broadcast notification %d: %v", n.ID, err)
		}
	}
	return nil
}
