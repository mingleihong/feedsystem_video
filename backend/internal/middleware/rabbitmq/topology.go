package rabbitmq

import (
	"fmt"

	"feedsystem_video_go/internal/events"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	eventsExchange     = "app.events"
	deadLetterExchange = "dlx.events"

	LikeQueue       = "like.events"
	CommentQueue    = "comment.events"
	SocialQueue     = "social.events"
	PopularityQueue = "video.popularity.events"
	TimelineQueue   = "video.timeline.update.queue"

	LikeNotificationQueue    = "notification.like"
	CommentNotificationQueue = "notification.comment"
	FollowNotificationQueue  = "notification.social"
)

type queueBinding struct {
	queue string
	key   string
}

var eventBindings = [...]queueBinding{
	{LikeQueue, "like.*"},
	{CommentQueue, "comment.*"},
	{SocialQueue, "social.*"},
	{PopularityQueue, "video.popularity.*"},
	{TimelineQueue, "video.timeline.*"},
	{LikeNotificationQueue, events.LikeAdded},
	{CommentNotificationQueue, events.CommentPublished},
	{FollowNotificationQueue, events.FollowAdded},
}

func declareTopology(conn *amqp.Connection) error {
	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	defer ch.Close()

	for _, exchange := range []string{eventsExchange, deadLetterExchange} {
		if err := ch.ExchangeDeclare(exchange, "topic", true, false, false, false, nil); err != nil {
			return fmt.Errorf("exchange %s: %w", exchange, err)
		}
	}
	for _, binding := range eventBindings {
		if err := declareQueue(ch, binding); err != nil {
			return fmt.Errorf("queue %s: %w", binding.queue, err)
		}
	}
	return nil
}

func declareQueue(ch *amqp.Channel, binding queueBinding) error {
	deadLetterQueue := binding.queue + ".dlx"
	if _, err := ch.QueueDeclare(deadLetterQueue, true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare dead-letter queue: %w", err)
	}
	if err := ch.QueueBind(deadLetterQueue, deadLetterQueue, deadLetterExchange, false, nil); err != nil {
		return fmt.Errorf("bind dead-letter queue: %w", err)
	}
	if _, err := ch.QueueDeclare(binding.queue, true, false, false, false, amqp.Table{
		"x-dead-letter-exchange":    deadLetterExchange,
		"x-dead-letter-routing-key": deadLetterQueue,
	}); err != nil {
		return fmt.Errorf("declare event queue: %w", err)
	}
	if err := ch.QueueBind(binding.queue, binding.key, eventsExchange, false, nil); err != nil {
		return fmt.Errorf("bind event queue: %w", err)
	}
	return nil
}
