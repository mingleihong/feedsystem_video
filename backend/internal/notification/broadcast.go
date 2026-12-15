package notification

import (
	"context"
	"encoding/json"
	"feedsystem_video_go/internal/middleware/redis"
	"log"
	"time"
)

type Broadcast struct {
	redis   *redis.Client
	channel string
}

func NewBroadcast(client *redis.Client) *Broadcast {
	return &Broadcast{redis: client, channel: client.Key("notification:live")}
}

func (b *Broadcast) Publish(ctx context.Context, notification Notification) error {
	payload, err := json.Marshal(notification)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	return b.redis.Publish(ctx, b.channel, payload)
}

func (b *Broadcast) Listen(ctx context.Context, deliver func(Notification)) {
	subscribeCtx, cancel := context.WithTimeout(ctx, time.Second)
	subscription := b.redis.Subscribe(subscribeCtx, b.channel)
	cancel()
	defer subscription.Close()

	messages := subscription.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case message, ok := <-messages:
			if !ok {
				return
			}
			var notification Notification
			if err := json.Unmarshal([]byte(message.Payload), &notification); err != nil {
				log.Printf("Decode live notification: %v", err)
				continue
			}
			if notification.ID != 0 && notification.RecipientID != 0 {
				deliver(notification)
			}
		}
	}
}
