package rabbitmq

import amqp "github.com/rabbitmq/amqp091-go"

const (
	LikeNotificationQueue    = "notification.like"
	CommentNotificationQueue = "notification.comment"
	FollowNotificationQueue  = "notification.social"

	LikeNotificationKey    = likeLikeRK
	CommentNotificationKey = commentPublishRK
	FollowNotificationKey  = socialFollowRK
)

var (
	likeNotification    = topicBinding{likeExchange, LikeNotificationQueue, LikeNotificationKey}
	commentNotification = topicBinding{commentExchange, CommentNotificationQueue, CommentNotificationKey}
	followNotification  = topicBinding{socialExchange, FollowNotificationQueue, FollowNotificationKey}
)

func DeclareNotificationQueues(ch *amqp.Channel) error {
	for _, binding := range []topicBinding{likeNotification, commentNotification, followNotification} {
		if err := binding.declare(ch); err != nil {
			return err
		}
	}
	return nil
}
