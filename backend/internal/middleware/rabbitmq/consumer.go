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

type Handler func(ctx context.Context, routingKey string, body []byte) error

type FailureAction int

const (
	Requeue FailureAction = iota
	Discard
	DeadLetter
)

type ConsumeOptions struct {
	Retries   int
	OnFailure FailureAction
}

func (c *Client) Consume(ctx context.Context, queue string, handle Handler, options ConsumeOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	ch, err := c.conn.Channel()
	if err != nil {
		return fmt.Errorf("open consumer channel: %w", err)
	}
	defer ch.Close()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ch.Qos(50, 0, false); err != nil {
		return fmt.Errorf("set consumer QoS: %w", err)
	}
	deliveries, err := ch.ConsumeWithContext(ctx, queue, "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("subscribe to %s: %w", queue, err)
	}
	log.Printf("Consuming %s", queue)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case delivery, ok := <-deliveries:
			if !ok {
				return fmt.Errorf("consumer for %s closed", queue)
			}
			if err := handleDelivery(ctx, queue, delivery, handle, options); err != nil {
				return err
			}
		}
	}
}

func handleDelivery(ctx context.Context, queue string, delivery amqp.Delivery, handle Handler, options ConsumeOptions) error {
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := handle(ctx, delivery.RoutingKey, delivery.Body)
		if err == nil {
			// A completed handler should be acknowledged even if shutdown just started.
			return delivery.Ack(false)
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if errors.Is(err, events.ErrInvalidEvent) {
			return delivery.Nack(false, false)
		}
		if attempt >= options.Retries {
			switch options.OnFailure {
			case Discard:
				log.Printf("%s: discarded %s after %d attempts: %v", queue, delivery.RoutingKey, attempt+1, err)
				return delivery.Ack(false)
			case DeadLetter:
				log.Printf("%s: dead-lettered %s after %d attempts: %v", queue, delivery.RoutingKey, attempt+1, err)
				return delivery.Nack(false, false)
			default:
				return errors.Join(err, delivery.Nack(false, true))
			}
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
