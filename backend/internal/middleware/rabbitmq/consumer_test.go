package rabbitmq

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"feedsystem_video_go/internal/events"

	amqp "github.com/rabbitmq/amqp091-go"
)

func TestConsumeSkipsOpeningChannelWhenCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client := &Client{}
	if err := client.Consume(ctx, "test.queue", nil, ConsumeOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Consume returned %v, want context.Canceled", err)
	}
}

func TestHandleDeliveryKeepsQueueFailurePolicies(t *testing.T) {
	transient := errors.New("temporary handler error")
	tests := []struct {
		name        string
		options     ConsumeOptions
		handlerErr  error
		cancel      bool
		wantAttempt int
		wantAction  string
		wantErr     error
	}{
		{name: "success", wantAttempt: 1, wantAction: "ack"},
		{name: "business failure", options: ConsumeOptions{Retries: 1, OnFailure: Discard}, handlerErr: transient, wantAttempt: 2, wantAction: "ack"},
		{name: "notification failure", options: ConsumeOptions{OnFailure: DeadLetter}, handlerErr: transient, wantAttempt: 1, wantAction: "dead-letter"},
		{name: "malformed timeline", options: ConsumeOptions{Retries: 3, OnFailure: Requeue}, handlerErr: fmt.Errorf("decode: %w", events.ErrInvalidEvent), wantAttempt: 1, wantAction: "dead-letter"},
		{name: "timeline failure", options: ConsumeOptions{OnFailure: Requeue}, handlerErr: transient, wantAttempt: 1, wantAction: "requeue", wantErr: transient},
		{name: "shutdown", options: ConsumeOptions{OnFailure: Discard}, handlerErr: transient, cancel: true, wantAttempt: 1, wantErr: context.Canceled},
		{name: "shutdown after completing work", cancel: true, wantAttempt: 1, wantAction: "ack"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			acknowledger := &recordingAcknowledger{}
			attempts := 0
			err := handleDelivery(ctx, "test.queue", amqp.Delivery{Acknowledger: acknowledger}, func(context.Context, string, []byte) error {
				attempts++
				if tt.cancel {
					cancel()
				}
				return tt.handlerErr
			}, tt.options)
			if !errors.Is(err, tt.wantErr) || acknowledger.action != tt.wantAction || attempts != tt.wantAttempt {
				t.Errorf("got (%v, %q, %d attempts), want (%v, %q, %d attempts)", err, acknowledger.action, attempts, tt.wantErr, tt.wantAction, tt.wantAttempt)
			}
		})
	}
}

type recordingAcknowledger struct {
	action string
}

func (a *recordingAcknowledger) Ack(uint64, bool) error {
	a.action = "ack"
	return nil
}

func (a *recordingAcknowledger) Nack(_ uint64, _ bool, requeue bool) error {
	a.action = "dead-letter"
	if requeue {
		a.action = "requeue"
	}
	return nil
}

func (a *recordingAcknowledger) Reject(_ uint64, requeue bool) error {
	return a.Nack(0, false, requeue)
}
