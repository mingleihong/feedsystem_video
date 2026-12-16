package rabbitmq

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"

	"feedsystem_video_go/internal/config"

	amqp "github.com/rabbitmq/amqp091-go"
)

type Client struct {
	conn *amqp.Connection
}

// Open establishes a connection and prepares the routes before any publisher or consumer starts.
func Open(cfg *config.RabbitMQConfig) (*Client, error) {
	if cfg == nil {
		return nil, errors.New("rabbitmq config is nil")
	}
	address := url.URL{
		Scheme: "amqp",
		User:   url.UserPassword(cfg.Username, cfg.Password),
		Host:   net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		Path:   "/",
	}
	conn, err := amqp.Dial(address.String())
	if err != nil {
		return nil, err
	}
	if err := declareTopology(conn); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("declare RabbitMQ topology: %w", err)
	}
	return &Client{conn: conn}, nil
}

func (c *Client) Close() error {
	return c.conn.Close()
}

func (c *Client) NotifyClose() <-chan *amqp.Error {
	return c.conn.NotifyClose(make(chan *amqp.Error, 1))
}
