package rabbitmq

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"feedsystem_video_go/internal/events"

	amqp "github.com/rabbitmq/amqp091-go"
)

type Handler func(ctx context.Context, body []byte) error

const deliveryRetries = 3

// Consume runs one queue subscription and reports its exit on stopped.
func (c *Client) Consume(ctx context.Context, queue string, handle Handler, stopped chan<- error) {
	if err := ctx.Err(); err != nil {
		stopped <- err
		return
	}

	ch, err := c.conn.Channel()
	if err != nil {
		stopped <- fmt.Errorf("%s: open consumer channel: %w", queue, err)
		return
	}
	if err := ch.Qos(50, 0, false); err != nil {
		_ = ch.Close()
		stopped <- fmt.Errorf("%s: set consumer QoS: %w", queue, err)
		return
	}
	deliveries, err := ch.ConsumeWithContext(ctx, queue, "", false, false, false, false, nil)
	if err != nil {
		_ = ch.Close()
		stopped <- fmt.Errorf("%s: subscribe: %w", queue, err)
		return
	}
	log.Printf("Consuming %s", queue)
	for err == nil {
		select {
		case <-ctx.Done():
			err = ctx.Err()
		case delivery, ok := <-deliveries:
			if !ok {
				err = errors.New("deliveries closed")
				break
			}
			err = handleDelivery(ctx, queue, delivery, handle)
		}
	}
	_ = ch.Close()
	stopped <- fmt.Errorf("%s: %w", queue, err)
}

func handleDelivery(ctx context.Context, queue string, delivery amqp.Delivery, handle Handler) error {
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := handle(ctx, delivery.Body)
		if err == nil {
			// A completed handler should be acknowledged even if shutdown just started.
			return delivery.Ack(false)
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if errors.Is(err, events.ErrInvalidEvent) || attempt >= deliveryRetries {
			log.Printf("%s: dead-lettered %s after %d attempts: %v", queue, delivery.RoutingKey, attempt+1, err)
			return delivery.Nack(false, false)
		}
		delay := time.Second << attempt
		log.Printf("%s: %s attempt %d failed, retrying in %s: %v", queue, delivery.RoutingKey, attempt+1, delay, err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
}
