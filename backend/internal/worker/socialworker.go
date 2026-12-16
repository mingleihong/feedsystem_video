package worker

import (
	"context"
	"encoding/json"
	"errors"
	"feedsystem_video_go/internal/events"
	"feedsystem_video_go/internal/social"

	"github.com/go-sql-driver/mysql"
)

type SocialWorker struct {
	repo *social.SocialRepository
}

func NewSocialWorker(repo *social.SocialRepository) *SocialWorker {
	return &SocialWorker{repo: repo}
}

func (w *SocialWorker) process(ctx context.Context, _ string, body []byte) error {
	var evt events.SocialEvent
	if err := json.Unmarshal(body, &evt); err != nil {
		// 解析事件失败，直接丢弃
		return nil
	}
	if evt.FollowerID == 0 || evt.VloggerID == 0 {
		return nil
	}

	switch evt.Action {
	case "follow":
		err := w.repo.Follow(ctx, &social.Social{
			FollowerID: evt.FollowerID,
			VloggerID:  evt.VloggerID,
		})
		if err == nil {
			return nil
		}
		var mysqlErr *mysql.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
			return nil
		}
		return err
	case "unfollow":
		return w.repo.Unfollow(ctx, &social.Social{
			FollowerID: evt.FollowerID,
			VloggerID:  evt.VloggerID,
		})
	default:
		return nil
	}
}
