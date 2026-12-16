package rabbitmq

import (
	"slices"
	"strings"
	"testing"

	"feedsystem_video_go/internal/events"
)

func TestEventBindingsPreserveQueueRouting(t *testing.T) {
	tests := []struct {
		key    string
		queues []string
	}{
		{events.LikeAdded, []string{"like.events", "notification.like"}},
		{events.LikeRemoved, []string{"like.events"}},
		{events.CommentPublished, []string{"comment.events", "notification.comment"}},
		{events.CommentDeleted, []string{"comment.events"}},
		{events.FollowAdded, []string{"notification.social", "social.events"}},
		{events.FollowRemoved, []string{"social.events"}},
		{events.PopularityUpdated, []string{"video.popularity.events"}},
		{events.TimelinePublished, []string{"video.timeline.update.queue"}},
		{"video.unrelated.update", nil},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			var queues []string
			for _, binding := range eventBindings {
				if matchesTopic(binding.key, tt.key) {
					queues = append(queues, binding.queue)
				}
			}
			slices.Sort(queues)
			if !slices.Equal(queues, tt.queues) {
				t.Fatalf("matched queues %v, want %v", queues, tt.queues)
			}
		})
	}
}

// These bindings use literal words and the single-word wildcard.
func matchesTopic(binding, key string) bool {
	pattern, words := strings.Split(binding, "."), strings.Split(key, ".")
	if len(pattern) != len(words) {
		return false
	}
	for i, word := range pattern {
		if word != "*" && word != words[i] {
			return false
		}
	}
	return true
}
