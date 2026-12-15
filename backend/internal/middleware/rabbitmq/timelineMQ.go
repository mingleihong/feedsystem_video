package rabbitmq

import (
	"context"
	"errors"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type TimelineMQ struct {
	ch *amqp.Channel
}

const (
	timelineExchange  = "video.timeline.events"
	TimelineQueue     = "video.timeline.update.queue"
	timelinePublishRK = "video.timeline.publish"
)

var timelineBinding = topicBinding{timelineExchange, TimelineQueue, "video.timeline.*"}

type TimelineEvent struct {
	EventID    string    `json:"event_id"`
	VideoID    uint      `json:"video_id"`
	CreateTime int64     `json:"create_time"`
	OccurredAt time.Time `json:"occurred_at"`
}

func DeclareTimelineQueue(ch *amqp.Channel) error {
	return timelineBinding.declare(ch)
}

func NewTimelineMQ(ch *amqp.Channel) (*TimelineMQ, error) {
	if err := ch.Confirm(false); err != nil {
		return nil, err
	}
	return &TimelineMQ{ch: ch}, nil
}

func (t *TimelineMQ) PublishVideo(ctx context.Context, videoID uint, createTime time.Time) error {
	if t == nil || t.ch == nil {
		return errors.New("timeline mq is not initialized")
	}
	if videoID == 0 {
		return errors.New("videoID are required")
	}
	id, err := newEventID(16)
	if err != nil {
		return err
	}
	timeline := TimelineEvent{
		EventID:    id,
		VideoID:    videoID,
		CreateTime: createTime.UnixMilli(),
		OccurredAt: time.Now(),
	}
	return PublishJSON(ctx, t.ch, timelineExchange, timelinePublishRK, timeline, PublishOptions{
		RequireConfirm: true,
		Timestamp:      timeline.OccurredAt,
	})
}
