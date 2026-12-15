package notification

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Notification struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	RecipientID uint      `gorm:"index;not null" json:"recipient_id"`
	SenderID    uint      `gorm:"not null" json:"sender_id"`
	Type        string    `gorm:"type:varchar(50);not null" json:"type"`
	TargetID    uint      `json:"target_id"`
	Content     string    `gorm:"type:varchar(255)" json:"content"`
	IsRead      bool      `gorm:"default:false" json:"is_read"`
	CreatedAt   time.Time `gorm:"autoCreateTime" json:"created_at"`
	EventID     *string   `gorm:"size:64;uniqueIndex" json:"-"`
}

type ListItem struct {
	Notification
	SenderUsername string `json:"sender_username,omitempty"`
}

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Ready(ctx context.Context) bool {
	return r.db.WithContext(ctx).Migrator().HasIndex(&Notification{}, "EventID")
}

func (r *Repository) Create(ctx context.Context, notification *Notification) (bool, error) {
	result := r.db.WithContext(ctx).
		Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "event_id"}}, DoNothing: true}).
		Create(notification)
	return result.RowsAffected > 0, result.Error
}

func (r *Repository) List(ctx context.Context, recipientID uint) ([]ListItem, error) {
	notifications := make([]ListItem, 0)
	err := r.forRecipient(ctx, recipientID).
		Select("notifications.*, COALESCE(accounts.username, '') AS sender_username").
		Joins("LEFT JOIN accounts ON accounts.id = notifications.sender_id").
		Order("notifications.created_at DESC, notifications.id DESC").
		Limit(50).
		Find(&notifications).Error
	return notifications, err
}

func (r *Repository) MarkRead(ctx context.Context, recipientID uint, id *uint) error {
	query := r.forRecipient(ctx, recipientID)
	if id != nil {
		query = query.Where("id = ?", *id)
	}
	return query.Update("is_read", true).Error
}

func (r *Repository) UnreadCount(ctx context.Context, recipientID uint) (int64, error) {
	var count int64
	err := r.forRecipient(ctx, recipientID).Where("is_read = ?", false).Count(&count).Error
	return count, err
}

func (r *Repository) forRecipient(ctx context.Context, recipientID uint) *gorm.DB {
	return r.db.WithContext(ctx).Model(&Notification{}).Where("recipient_id = ?", recipientID)
}
