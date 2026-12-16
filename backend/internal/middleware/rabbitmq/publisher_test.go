package rabbitmq

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestPublisherStopsBeforeSendingWhenContextEnds(t *testing.T) {
	for _, confirm := range []bool{false, true} {
		t.Run(fmt.Sprintf("confirm=%t", confirm), func(t *testing.T) {
			// A send attempt would touch the nil channel.
			publisher := &Publisher{confirm: confirm}

			t.Run("already canceled", func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				if err := publisher.Like(ctx, 1, 2); !errors.Is(err, context.Canceled) {
					t.Fatalf("Like returned %v, want context.Canceled", err)
				}
			})

			t.Run("deadline exceeded", func(t *testing.T) {
				ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
				defer cancel()
				if err := publisher.Like(ctx, 1, 2); !errors.Is(err, context.DeadlineExceeded) {
					t.Fatalf("Like returned %v, want context.DeadlineExceeded", err)
				}
			})

			t.Run("canceled during encoding", func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				err := publisher.publish(ctx, "test.event", cancelOnMarshal{cancel}, time.Now())
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("publish returned %v, want context.Canceled", err)
				}
			})
		})
	}
}

type cancelOnMarshal struct {
	cancel context.CancelFunc
}

func (event cancelOnMarshal) MarshalJSON() ([]byte, error) {
	event.cancel()
	return []byte(`{}`), nil
}
