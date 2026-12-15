package account

import (
	"context"
	"time"

	"feedsystem_video_go/internal/auth"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type AccountRepository struct {
	db *gorm.DB
}

func NewAccountRepository(db *gorm.DB) *AccountRepository {
	return &AccountRepository{db: db}
}

func (ar *AccountRepository) CreateAccount(ctx context.Context, account *Account) error {
	if err := ar.db.WithContext(ctx).Create(account).Error; err != nil {
		return err
	}
	return nil
}

func (ar *AccountRepository) RenameWithToken(ctx context.Context, id uint, currentToken, newUsername, newToken string) error {
	query := ar.db.WithContext(ctx).Model(&Account{}).Where("id = ? AND BINARY token = ?", id, currentToken)
	return updateAccount(query, map[string]any{"username": newUsername, "token": newToken})
}

func (ar *AccountRepository) ChangePassword(ctx context.Context, id uint, currentPassword, newPassword string) error {
	query := ar.db.WithContext(ctx).Model(&Account{}).Where("id = ? AND BINARY password = ?", id, currentPassword)
	return updateAccount(query, map[string]any{
		"password": newPassword, "token": "", "refresh_token": "", "refresh_expires_at": nil,
	})
}

func (ar *AccountRepository) FindByID(ctx context.Context, id uint) (*Account, error) {
	var account Account
	if err := ar.db.WithContext(ctx).First(&account, id).Error; err != nil {
		return nil, err
	}
	return &account, nil
}

func (ar *AccountRepository) FindByUsername(ctx context.Context, username string) (*Account, error) {
	var account Account
	if err := ar.db.WithContext(ctx).Where("username = ?", username).First(&account).Error; err != nil {
		return nil, err
	}
	return &account, nil
}

func (ar *AccountRepository) Login(ctx context.Context, account *Account) error {
	query := ar.db.WithContext(ctx).Model(&Account{}).
		Where("id = ? AND BINARY username = ? AND BINARY password = ?", account.ID, account.Username, account.Password)
	return updateAccount(query, map[string]any{
		"token": account.AccessToken, "refresh_token": account.RefreshToken, "refresh_expires_at": account.RefreshExpiresAt,
	})
}

func (ar *AccountRepository) Logout(ctx context.Context, id uint, accessToken string) error {
	query := ar.db.WithContext(ctx).Model(&Account{}).Where("id = ? AND BINARY token = ?", id, accessToken)
	return updateAccount(query, map[string]any{"token": "", "refresh_token": "", "refresh_expires_at": nil})
}

func updateAccount(query *gorm.DB, updates map[string]any) error {
	result := query.Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (ar *AccountRepository) refreshAccessToken(ctx context.Context, refreshToken string) (*Account, error) {
	var account Account
	err := ar.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).
			Select("id", "username", "refresh_token", "refresh_expires_at").
			Where("refresh_token = ?", refreshToken).Take(&account).Error
		if err != nil {
			return err
		}
		now := time.Now()
		if account.RefreshToken != refreshToken || (account.RefreshExpiresAt != nil && !now.Before(*account.RefreshExpiresAt)) {
			return gorm.ErrRecordNotFound
		}
		account.AccessToken, err = auth.GenerateToken(account.ID, account.Username)
		if err != nil {
			return err
		}
		updates := map[string]any{"token": account.AccessToken}
		if account.RefreshExpiresAt == nil {
			// Sessions issued before the expiration column was added start
			// their refresh lifetime on the first successful refresh.
			updates["refresh_expires_at"] = now.Add(refreshTokenTTL)
		}
		return updateAccount(tx.Model(&account), updates)
	})
	return &account, err
}

func (ar *AccountRepository) readAccessToken(ctx context.Context, id uint) (string, error) {
	var account Account
	err := ar.db.WithContext(ctx).Select("token").Take(&account, id).Error
	return account.AccessToken, err
}

func (ar *AccountRepository) UpdateAvatar(ctx context.Context, accountID uint, avatarURL string) error {
	return ar.db.WithContext(ctx).Model(&Account{}).Where("id = ?", accountID).Update("avatar_url", avatarURL).Error
}

func (ar *AccountRepository) UpdateFields(ctx context.Context, id uint, updates map[string]interface{}) error {
	return ar.db.WithContext(ctx).Model(&Account{}).Where("id = ?", id).Updates(updates).Error
}
