package account

import (
	"context"
	"errors"
	"strings"
	"time"

	"feedsystem_video_go/internal/auth"
	rediscache "feedsystem_video_go/internal/middleware/redis"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const refreshTokenTTL = 7 * 24 * time.Hour

type AccountService struct {
	accountRepository *AccountRepository
	cache             *rediscache.Client
}

var (
	ErrUsernameTaken       = errors.New("username already exists")
	ErrNewUsernameRequired = errors.New("new_username is required")
	ErrInvalidRefreshToken = errors.New("invalid refresh token")
)

func NewAccountService(accountRepository *AccountRepository, cache *rediscache.Client) *AccountService {
	return &AccountService{accountRepository: accountRepository, cache: cache}
}

func (as *AccountService) CreateAccount(ctx context.Context, account *Account) error {
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(account.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	account.Password = string(passwordHash)
	if err := as.accountRepository.CreateAccount(ctx, account); err != nil {
		return err
	}
	return nil
}

func (as *AccountService) Rename(ctx context.Context, accountID uint, currentToken, newUsername string) (string, error) {
	if newUsername == "" {
		return "", ErrNewUsernameRequired
	}

	token, err := auth.GenerateToken(accountID, newUsername)
	if err != nil {
		return "", err
	}

	if err := as.accountRepository.RenameWithToken(ctx, accountID, currentToken, newUsername, token); err != nil {
		var mysqlErr *mysql.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
			return "", ErrUsernameTaken
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", auth.ErrAccessTokenRevoked
		}
		return "", err
	}
	as.invalidateAccessToken(ctx, accountID)
	return token, nil
}

func (as *AccountService) ChangePassword(ctx context.Context, username, oldPassword, newPassword string) error {
	account, err := as.FindByUsername(ctx, username)
	if err != nil {
		return err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(account.Password), []byte(oldPassword)); err != nil {
		return err
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if err := as.accountRepository.ChangePassword(ctx, account.ID, account.Password, string(passwordHash)); err != nil {
		return err
	}
	as.invalidateAccessToken(ctx, account.ID)
	return nil
}

func (as *AccountService) FindByID(ctx context.Context, id uint) (*Account, error) {
	if account, err := as.accountRepository.FindByID(ctx, id); err != nil {
		return nil, err
	} else {
		return account, nil
	}
}

func (as *AccountService) FindByUsername(ctx context.Context, username string) (*Account, error) {
	if account, err := as.accountRepository.FindByUsername(ctx, username); err != nil {
		return nil, err
	} else {
		return account, nil
	}
}

func (as *AccountService) Login(ctx context.Context, username, password string) (LoginResponse, error) {
	account, err := as.FindByUsername(ctx, username)
	if err != nil {
		return LoginResponse{}, err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(account.Password), []byte(password)); err != nil {
		return LoginResponse{}, err
	}
	accessToken, err := auth.GenerateToken(account.ID, account.Username)
	if err != nil {
		return LoginResponse{}, err
	}
	refreshExpiresAt := time.Now().Add(refreshTokenTTL)
	account.AccessToken = accessToken
	account.RefreshToken = auth.GenerateRefreshToken()
	account.RefreshExpiresAt = &refreshExpiresAt
	if err := as.accountRepository.Login(ctx, account); err != nil {
		return LoginResponse{}, err
	}
	as.invalidateAccessToken(ctx, account.ID)
	return LoginResponse{
		Token: accessToken, RefreshToken: account.RefreshToken, AccountID: account.ID, Username: account.Username,
	}, nil
}

func (as *AccountService) Logout(ctx context.Context, accountID uint, accessToken string) error {
	if err := as.accountRepository.Logout(ctx, accountID, accessToken); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return auth.ErrAccessTokenRevoked
		}
		return err
	}
	as.invalidateAccessToken(ctx, accountID)
	return nil
}

func (as *AccountService) UpdateAvatar(ctx context.Context, accountID uint, avatarURL string) error {
	return as.accountRepository.UpdateAvatar(ctx, accountID, avatarURL)
}

func (as *AccountService) UpdateProfile(ctx context.Context, accountID uint, req *UpdateProfileRequest) error {
	updates := map[string]interface{}{}
	if req.Bio != "" {
		updates["bio"] = strings.TrimSpace(req.Bio)
	}
	if req.AvatarURL != "" {
		updates["avatar_url"] = strings.TrimSpace(req.AvatarURL)
	}
	if len(updates) == 0 {
		return errors.New("nothing to update")
	}
	return as.accountRepository.UpdateFields(ctx, accountID, updates)
}

func (as *AccountService) RefreshAccessToken(ctx context.Context, refreshToken string) (LoginResponse, error) {
	if len(refreshToken) != auth.RefreshTokenLength {
		return LoginResponse{}, ErrInvalidRefreshToken
	}
	account, err := as.accountRepository.refreshAccessToken(ctx, refreshToken)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return LoginResponse{}, ErrInvalidRefreshToken
	}
	if err != nil {
		return LoginResponse{}, err
	}
	as.invalidateAccessToken(ctx, account.ID)
	return LoginResponse{Token: account.AccessToken, AccountID: account.ID, Username: account.Username}, nil
}
