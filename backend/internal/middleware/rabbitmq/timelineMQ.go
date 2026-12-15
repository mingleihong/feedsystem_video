package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type TimelineMQ struct {
	ch *amqp.Channel
}

const (
	timelineExchange   = "video.timeline.events"
	TimelineQueue      = "video.timeline.update.queue"
	timelineBindingKey = "video.timeline.*"
	timelinePublishRK  = "video.timeline.publish"
)

type TimelineEvent struct {
	EventID    string    `json:"event_id"`
	VideoID    uint      `json:"video_id"`
	CreateTime int64     `json:"create_time"`
	OccurredAt time.Time `json:"occurred_at"`
}

func DeclareTimelineQueue(ch *amqp.Channel) error {
	return DeclareTopic(ch, timelineExchange, TimelineQueue, timelineBindingKey)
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
	if err := ctx.Err(); err != nil {
		return err
	}
	payload, err := json.Marshal(timeline)
	if err != nil {
		return err
	}
	confirmation, err := t.ch.PublishWithDeferredConfirmWithContext(ctx, timelineExchange, timelinePublishRK, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Timestamp:    timeline.OccurredAt,
		Body:         payload,
	})
	if err != nil {
		return err
	}
	confirmed, err := confirmation.WaitContext(ctx)
	if err != nil {
		return err
	}
	if !confirmed {
		return errors.New("rabbitmq did not confirm the timeline event")
	}
	return nil
}
