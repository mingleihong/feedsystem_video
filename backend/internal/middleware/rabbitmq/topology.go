package rabbitmq

import (
	"fmt"

	amqp "github.com/rabbitmq/amqp091-go"
)

type topicBinding struct {
	exchange string
	queue    string
	key      string
}

func (b topicBinding) declare(ch *amqp.Channel) error {
	if err := DeclareTopic(ch, b.exchange, b.queue, b.key); err != nil {
		return fmt.Errorf("declare %s: %w", b.queue, err)
	}
	return nil
}

// DeclareWorkerQueues declares the queues needed by the worker process.
func (r *RabbitMQ) DeclareWorkerQueues(popularityEnabled bool) error {
	ch, err := r.NewChannel()
	if err != nil {
		return err
	}
	defer ch.Close()

	bindings := []topicBinding{socialBinding, likeBinding, commentBinding}
	if popularityEnabled {
		bindings = append(bindings, popularityBinding)
	}
	for _, binding := range bindings {
		if err := binding.declare(ch); err != nil {
			return err
		}
	}
	if err := DeclareNotificationQueues(ch); err != nil {
		return err
	}
	return DeclareTimelineQueue(ch)
}
