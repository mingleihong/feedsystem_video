package rabbitmq

import (
	"fmt"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	LikeNotificationQueue    = "notification.like"
	CommentNotificationQueue = "notification.comment"
	FollowNotificationQueue  = "notification.social"

	LikeNotificationKey    = likeLikeRK
	CommentNotificationKey = commentPublishRK
	FollowNotificationKey  = socialFollowRK
)

type notificationBinding struct {
	exchange string
	queue    string
	key      string
}

var (
	likeNotification    = notificationBinding{likeExchange, LikeNotificationQueue, LikeNotificationKey}
	commentNotification = notificationBinding{commentExchange, CommentNotificationQueue, CommentNotificationKey}
	followNotification  = notificationBinding{socialExchange, FollowNotificationQueue, FollowNotificationKey}
)

func (b notificationBinding) declare(ch *amqp.Channel) error {
	if err := DeclareTopic(ch, b.exchange, b.queue, b.key); err != nil {
		return fmt.Errorf("declare %s: %w", b.queue, err)
	}
	return nil
}

func DeclareNotificationQueues(ch *amqp.Channel) error {
	for _, binding := range []notificationBinding{likeNotification, commentNotification, followNotification} {
		if err := binding.declare(ch); err != nil {
			return err
		}
	}
	return nil
}
