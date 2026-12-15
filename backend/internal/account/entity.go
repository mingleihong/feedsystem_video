package account

import "time"

type Account struct {
	ID               uint       `gorm:"primaryKey" json:"id"`
	Username         string     `gorm:"unique" json:"username"`
	Password         string     `json:"-"`
	AccessToken      string     `gorm:"column:token" json:"-"`
	RefreshToken     string     `gorm:"size:64;index" json:"-"`
	RefreshExpiresAt *time.Time `json:"-"`
	AvatarURL        string     `gorm:"type:varchar(512)" json:"avatar_url,omitempty"`
	Bio              string     `gorm:"type:varchar(255)" json:"bio,omitempty"`
}

type CreateAccountRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type RenameRequest struct {
	NewUsername string `json:"new_username"`
}

type FindByIDRequest struct {
	ID uint `json:"id"`
}

type ChangePasswordRequest struct {
	Username    string `json:"username"`
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}

type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type LoginResponse struct {
	Token        string `json:"token"`
	RefreshToken string `json:"refresh_token"`
	AccountID    uint   `json:"account_id"`
	Username     string `json:"username"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}
