package account

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"log"
	"time"

	"feedsystem_video_go/internal/auth"

	"gorm.io/gorm"
)

const (
	accessTokenCacheTTL     = 30 * time.Second
	accessTokenCacheTimeout = 50 * time.Millisecond
)

func (as *AccountService) VerifyAccessToken(ctx context.Context, token string) (*auth.Claims, error) {
	claims, err := auth.ParseToken(token)
	if err != nil {
		return nil, auth.ErrInvalidAccessToken
	}

	var key string
	var digest [sha256.Size]byte
	if as.cache != nil {
		key = as.accessTokenCacheKey(claims.AccountID)
		digest = sha256.Sum256([]byte(token))
		cacheCtx, cancel := context.WithTimeout(ctx, accessTokenCacheTimeout)
		cached, err := as.cache.GetBytes(cacheCtx, key)
		cancel()
		if err == nil && bytes.Equal(cached, digest[:]) {
			return claims, nil
		}
	}

	cacheExpiresAt := time.Now().Add(accessTokenCacheTTL)
	currentToken, err := as.accountRepository.readAccessToken(ctx, claims.AccountID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, auth.ErrAccessTokenRevoked
	}
	if err != nil {
		return nil, err
	}
	if currentToken != token {
		return nil, auth.ErrAccessTokenRevoked
	}

	if as.cache != nil {
		ttl := min(time.Until(cacheExpiresAt), time.Until(claims.ExpiresAt.Time))
		if ttl >= time.Millisecond {
			cacheCtx, cancel := context.WithTimeout(ctx, accessTokenCacheTimeout)
			_ = as.cache.SetBytes(cacheCtx, key, digest[:], ttl)
			cancel()
		}
	}
	return claims, nil
}

func (as *AccountService) accessTokenCacheKey(accountID uint) string {
	return as.cache.Key("auth:access:%d", accountID)
}

func (as *AccountService) invalidateAccessToken(ctx context.Context, accountID uint) {
	if as.cache == nil {
		return
	}
	// The database already committed, so cancellation of the HTTP request
	// should not stop cache invalidation.
	ctx = context.WithoutCancel(ctx)
	key := as.accessTokenCacheKey(accountID)
	var err error
	for range 2 {
		cacheCtx, cancel := context.WithTimeout(ctx, accessTokenCacheTimeout)
		err = as.cache.Del(cacheCtx, key)
		cancel()
		if err == nil {
			return
		}
	}
	log.Printf("invalidate access token cache for account %d: %v", accountID, err)
}
