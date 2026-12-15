package rabbitmq

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"feedsystem_video_go/internal/config"
	"strconv"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// RabbitMQ 只管理 Connection，Channel 由各组件按需创建
type RabbitMQ struct {
	Conn *amqp.Connection
}

func NewRabbitMQ(cfg *config.RabbitMQConfig) (*RabbitMQ, error) {
	if cfg == nil {
		return nil, errors.New("rabbitmq config is nil")
	}
	url := "amqp://" + cfg.Username + ":" + cfg.Password + "@" + cfg.Host + ":" + strconv.Itoa(cfg.Port) + "/"
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, err
	}
	return &RabbitMQ{Conn: conn}, nil
}

func (r *RabbitMQ) Close() error {
	if r == nil {
		return nil
	}
	if r.Conn != nil {
		return r.Conn.Close()
	}
	return nil
}

func (r *RabbitMQ) NewChannel() (*amqp.Channel, error) {
	if r == nil || r.Conn == nil {
		return nil, errors.New("rabbitmq connection is not initialized")
	}
	return r.Conn.Channel()
}

func DeclareTopic(ch *amqp.Channel, exchange string, queue string, bindingKey string) error {
	if ch == nil {
		return errors.New("channel is not initialized")
	}
	if exchange == "" || queue == "" || bindingKey == "" {
		return errors.New("exchange/queue/bindingKey is required")
	}

	if err := ch.ExchangeDeclare(
		exchange,
		"topic",
		true,
		false,
		false,
		false,
		nil,
	); err != nil {
		return err
	}

	q, err := ch.QueueDeclare(
		queue,
		true,
		false,
		false,
		false,
		amqp.Table{
			"x-dead-letter-exchange":    DLXExchange,
			"x-dead-letter-routing-key": deadLetterQueueName(queue),
		},
	)
	if err != nil {
		return err
	}

	if err := DeclareDLX(ch, q.Name); err != nil {
		return err
	}
	return ch.QueueBind(
		q.Name,
		bindingKey,
		exchange,
		false,
		nil,
	)
}

type PublishOptions struct {
	RequireConfirm bool
	Timestamp      time.Time
}

// PublishJSON publishes a persistent JSON message. RequireConfirm waits for the
// broker's acknowledgment on a channel already in confirm mode.
func PublishJSON(ctx context.Context, ch *amqp.Channel, exchange, routingKey string, payload any, opts ...PublishOptions) error {
	if ch == nil {
		return errors.New("channel is not initialized")
	}
	if exchange == "" || routingKey == "" {
		return errors.New("exchange and routingKey are required")
	}
	var options PublishOptions
	switch len(opts) {
	case 0:
	case 1:
		options = opts[0]
	default:
		return errors.New("expected at most one PublishOptions value")
	}
	if options.RequireConfirm {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if options.Timestamp.IsZero() {
		options.Timestamp = time.Now()
	}
	message := amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Timestamp:    options.Timestamp,
		Body:         b,
	}
	if !options.RequireConfirm {
		return ch.PublishWithContext(ctx, exchange, routingKey, false, false, message)
	}
	confirmation, err := ch.PublishWithDeferredConfirmWithContext(ctx, exchange, routingKey, false, false, message)
	if err != nil {
		return err
	}
	if confirmation == nil {
		return errors.New("rabbitmq publisher confirms are not enabled")
	}
	confirmed, err := confirmation.WaitContext(ctx)
	if err != nil {
		return err
	}
	if !confirmed {
		return errors.New("rabbitmq did not confirm the message")
	}
	return nil
}

func newEventID(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
