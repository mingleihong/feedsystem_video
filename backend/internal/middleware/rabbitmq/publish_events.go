package rabbitmq

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"feedsystem_video_go/internal/events"
)

func (p *Publisher) Like(ctx context.Context, userID, videoID uint) error {
	return p.publishLike(ctx, events.LikeAdded, "like", userID, videoID)
}

func (p *Publisher) Unlike(ctx context.Context, userID, videoID uint) error {
	return p.publishLike(ctx, events.LikeRemoved, "unlike", userID, videoID)
}

func (p *Publisher) publishLike(ctx context.Context, key, action string, userID, videoID uint) error {
	if userID == 0 || videoID == 0 {
		return errors.New("userID and videoID are required")
	}
	event := events.LikeEvent{
		EventID:    newEventID(),
		Action:     action,
		UserID:     userID,
		VideoID:    videoID,
		OccurredAt: time.Now(),
	}
	return p.publish(ctx, key, event, event.OccurredAt)
}

func (p *Publisher) PublishComment(ctx context.Context, username string, videoID, authorID uint, content string) error {
	event := events.CommentEvent{
		EventID:    newEventID(),
		Action:     "publish",
		Username:   username,
		VideoID:    videoID,
		AuthorID:   authorID,
		Content:    content,
		OccurredAt: time.Now().UTC(),
	}
	return p.publish(ctx, events.CommentPublished, event, event.OccurredAt)
}

func (p *Publisher) DeleteComment(ctx context.Context, commentID uint) error {
	event := events.CommentEvent{
		EventID:    newEventID(),
		Action:     "delete",
		CommentID:  commentID,
		OccurredAt: time.Now().UTC(),
	}
	return p.publish(ctx, events.CommentDeleted, event, event.OccurredAt)
}

func (p *Publisher) Follow(ctx context.Context, followerID, vloggerID uint) error {
	return p.publishFollow(ctx, events.FollowAdded, "follow", followerID, vloggerID)
}

func (p *Publisher) Unfollow(ctx context.Context, followerID, vloggerID uint) error {
	return p.publishFollow(ctx, events.FollowRemoved, "unfollow", followerID, vloggerID)
}

func (p *Publisher) publishFollow(ctx context.Context, key, action string, followerID, vloggerID uint) error {
	if followerID == 0 || vloggerID == 0 {
		return errors.New("followerID and vloggerID are required")
	}
	event := events.SocialEvent{
		EventID:    newEventID(),
		Action:     action,
		FollowerID: followerID,
		VloggerID:  vloggerID,
		OccurredAt: time.Now().UTC(),
	}
	return p.publish(ctx, key, event, event.OccurredAt)
}

func (p *Publisher) UpdatePopularity(ctx context.Context, videoID uint, change int64) error {
	if videoID == 0 || change == 0 {
		return errors.New("videoID and change are required")
	}
	event := events.PopularityEvent{
		EventID:    newEventID(),
		VideoID:    videoID,
		Change:     change,
		OccurredAt: time.Now().UTC(),
	}
	return p.publish(ctx, events.PopularityUpdated, event, event.OccurredAt)
}

func (p *Publisher) PublishVideo(ctx context.Context, videoID uint, createTime time.Time) error {
	if videoID == 0 {
		return errors.New("videoID is required")
	}
	event := events.TimelineEvent{
		EventID:    newEventID(),
		VideoID:    videoID,
		CreateTime: createTime.UnixMilli(),
		OccurredAt: time.Now(),
	}
	return p.publish(ctx, events.TimelinePublished, event, event.OccurredAt)
}

func newEventID() string {
	var id [16]byte
	rand.Read(id[:])
	return hex.EncodeToString(id[:])
}
