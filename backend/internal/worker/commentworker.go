package worker

import (
	"context"
	"encoding/json"
	"strings"

	"feedsystem_video_go/internal/events"
	"feedsystem_video_go/internal/video"
)

type CommentWorker struct {
	comments *video.CommentRepository
	videos   *video.VideoRepository
}

func NewCommentWorker(comments *video.CommentRepository, videos *video.VideoRepository) *CommentWorker {
	return &CommentWorker{comments: comments, videos: videos}
}

func (w *CommentWorker) process(ctx context.Context, _ string, body []byte) error {
	var evt events.CommentEvent
	if err := json.Unmarshal(body, &evt); err != nil {
		return nil
	}
	switch evt.Action {
	case "publish":
		return w.applyPublish(ctx, &evt)
	case "delete":
		return w.applyDelete(ctx, &evt)
	default:
		return nil
	}
}

func (w *CommentWorker) applyPublish(ctx context.Context, evt *events.CommentEvent) error {
	if evt == nil || evt.VideoID == 0 || evt.AuthorID == 0 || strings.TrimSpace(evt.Content) == "" {
		return nil
	}

	ok, err := w.videos.IsExist(ctx, evt.VideoID)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}

	c := &video.Comment{
		Username: strings.TrimSpace(evt.Username),
		VideoID:  evt.VideoID,
		AuthorID: evt.AuthorID,
		Content:  strings.TrimSpace(evt.Content),
	}
	if err := w.comments.CreateComment(ctx, c); err != nil {
		return err
	}
	return w.videos.ChangePopularity(ctx, evt.VideoID, 1)
}

func (w *CommentWorker) applyDelete(ctx context.Context, evt *events.CommentEvent) error {
	if evt == nil || evt.CommentID == 0 {
		return nil
	}
	c, err := w.comments.GetByID(ctx, evt.CommentID)
	if err != nil {
		return err
	}
	if c == nil {
		return nil
	}
	return w.comments.DeleteComment(ctx, c)
}
