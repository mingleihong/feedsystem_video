package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Publisher sends persistent JSON events through the shared topic exchange.
type Publisher struct {
	ch      *amqp.Channel
	confirm bool
}

// NewPublisher opens a channel owned by the caller. Outbox publishers use broker confirms.
func (c *Client) NewPublisher(confirm bool) (*Publisher, error) {
	ch, err := c.conn.Channel()
	if err != nil {
		return nil, err
	}
	if confirm {
		if err := ch.Confirm(false); err != nil {
			_ = ch.Close()
			return nil, fmt.Errorf("enable publisher confirms: %w", err)
		}
	}
	return &Publisher{ch: ch, confirm: confirm}, nil
}

func (p *Publisher) Close() error {
	return p.ch.Close()
}

func (p *Publisher) publish(ctx context.Context, key string, event any, timestamp time.Time) error {
	body, err := json.Marshal(event)
	if err != nil {
		return err
	}
	message := amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Timestamp:    timestamp,
		Body:         body,
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	confirmation, err := p.ch.PublishWithDeferredConfirm(eventsExchange, key, false, false, message)
	if err != nil || !p.confirm {
		return err
	}
	confirmed, err := confirmation.WaitContext(ctx)
	if err != nil {
		return err
	}
	if !confirmed {
		return errors.New("rabbitmq rejected the published message")
	}
	return nil
}
