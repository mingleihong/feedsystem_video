package http

import (
	"bufio"
	"context"
	"encoding/json"
	"feedsystem_video_go/internal/config"
	rediscache "feedsystem_video_go/internal/middleware/redis"
	"feedsystem_video_go/internal/notification"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
)

func TestNotificationBroadcastReachesEveryAPIInstance(t *testing.T) {
	mr := miniredis.RunT(t)
	client := rediscache.NewFromEnv(&config.RedisConfig{Host: mr.Host(), Port: mr.Server().Addr().Port})
	defer client.Close()
	broadcast := notification.NewBroadcast(client)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var streams []*bufio.Reader
	var otherUsers []chan notification.Notification
	for range 2 {
		handler := NewNotificationHandler(nil)
		go broadcast.Listen(ctx, handler.Push)
		otherUsers = append(otherUsers, handler.subscribe(99))

		router := gin.New()
		handler.RegisterRoutes(router.Group("/notification", func(c *gin.Context) {
			c.Set("accountID", uint(42))
		}))
		server := httptest.NewServer(router)
		t.Cleanup(server.Close)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/notification/stream", nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { response.Body.Close() })
		if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "text/event-stream" {
			t.Fatalf("unexpected SSE response: %s, %s", response.Status, response.Header.Get("Content-Type"))
		}
		streams = append(streams, bufio.NewReader(response.Body))
	}

	channel := client.Key("notification:live")
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for mr.PubSubNumSub(channel)[channel] != 2 {
		select {
		case <-ctx.Done():
			t.Fatal("the API instances did not both subscribe to Redis")
		case <-ticker.C:
		}
	}

	want := notification.Notification{ID: 7, RecipientID: 42, SenderID: 3, Type: "like", TargetID: 12}
	if err := broadcast.Publish(ctx, want); err != nil {
		t.Fatal(err)
	}
	for _, stream := range streams {
		line, err := stream.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		payload, ok := strings.CutPrefix(line, "data: ")
		if !ok {
			t.Fatalf("expected an SSE data frame, got %q", line)
		}
		var got notification.Notification
		if err := json.Unmarshal([]byte(payload), &got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	}
	for _, otherUser := range otherUsers {
		select {
		case got := <-otherUser:
			t.Fatalf("notification reached a different user: %+v", got)
		default:
		}
	}
}
