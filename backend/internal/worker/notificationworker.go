package worker

import (
	"context"
	"encoding/json"
	"errors"
	"feedsystem_video_go/internal/events"
	"feedsystem_video_go/internal/notification"
	"feedsystem_video_go/internal/video"
	"log"

	"gorm.io/gorm"
)

type NotificationWorker struct {
	repo      *notification.Repository
	videos    *video.VideoRepository
	broadcast *notification.Broadcast
}

func NewNotificationWorker(repo *notification.Repository, videos *video.VideoRepository, broadcast *notification.Broadcast) *NotificationWorker {
	return &NotificationWorker{repo: repo, videos: videos, broadcast: broadcast}
}

func (w *NotificationWorker) process(ctx context.Context, routingKey string, body []byte) error {
	n, err := decodeNotification(routingKey, body)
	if err != nil {
		log.Printf("Ignore notification event %s: %v", routingKey, err)
		return nil
	}
	if n == nil {
		return nil
	}
	if n.Type != "follow" {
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

func decodeNotification(routingKey string, body []byte) (*notification.Notification, error) {
	var n notification.Notification
	var eventID string
	switch routingKey {
	case events.LikeAdded:
		var event events.LikeEvent
		if err := json.Unmarshal(body, &event); err != nil {
			return nil, err
		}
		eventID = event.EventID
		n = notification.Notification{SenderID: event.UserID, TargetID: event.VideoID, Type: "like", Content: "点赞了你的视频"}
	case events.CommentPublished:
		var event events.CommentEvent
		if err := json.Unmarshal(body, &event); err != nil {
			return nil, err
		}
		eventID = event.EventID
		n = notification.Notification{SenderID: event.AuthorID, TargetID: event.VideoID, Type: "comment", Content: "评论了你的视频"}
	case events.FollowAdded:
		var event events.SocialEvent
		if err := json.Unmarshal(body, &event); err != nil {
			return nil, err
		}
		if event.VloggerID == 0 {
			return nil, errors.New("missing follow recipient")
		}
		eventID = event.EventID
		n = notification.Notification{RecipientID: event.VloggerID, SenderID: event.FollowerID, TargetID: event.FollowerID, Type: "follow", Content: "关注了你"}
	default:
		return nil, nil
	}
	if n.SenderID == 0 || n.TargetID == 0 {
		return nil, errors.New("missing sender or target")
	}
	if eventID != "" {
		n.EventID = &eventID
	}
	return &n, nil
}
