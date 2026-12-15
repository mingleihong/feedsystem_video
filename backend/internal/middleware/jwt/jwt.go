package jwt

import (
	"errors"
	"net/http"
	"strings"

	"feedsystem_video_go/internal/account"
	"feedsystem_video_go/internal/auth"

	"github.com/gin-gonic/gin"
)

func JWTAuth(accountService *account.AccountService) gin.HandlerFunc {
	return headerAuth(accountService, false)
}

func SoftJWTAuth(accountService *account.AccountService) gin.HandlerFunc {
	return headerAuth(accountService, true)
}

func headerAuth(accountService *account.AccountService, optional bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if header == "" {
			if optional {
				c.Next()
			} else {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing authorization header"})
			}
			return
		}
		token, ok := bearerToken(header)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid authorization header"})
			return
		}
		authenticate(c, accountService, token)
	}
}

func SSE(accountService *account.AccountService) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := c.Query("token")
		if token == "" {
			token = c.GetHeader("Authorization")
			if bearer, ok := bearerToken(token); ok {
				token = bearer
			}
		}
		if token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing token"})
			return
		}
		authenticate(c, accountService, token)
	}
}

func bearerToken(header string) (string, bool) {
	scheme, token, ok := strings.Cut(header, " ")
	return token, ok && strings.EqualFold(scheme, "Bearer")
}

func authenticate(c *gin.Context, accountService *account.AccountService, token string) {
	claims, err := accountService.VerifyAccessToken(c.Request.Context(), token)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidAccessToken) || errors.Is(err, auth.ErrAccessTokenRevoked) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		} else {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "token validation unavailable"})
		}
		return
	}
	c.Set("accountID", claims.AccountID)
	c.Set("username", claims.Username)
	c.Set("accessToken", token)
	c.Next()
}

func GetAccountID(c *gin.Context) (uint, error) {
	uidValue, exists := c.Get("accountID")
	if !exists {
		return 0, errors.New("accountID not found")
	}

	accountID, ok := uidValue.(uint)
	if !ok {
		return 0, errors.New("accountID has invalid type")
	}
	return accountID, nil
}

func GetUsername(c *gin.Context) (string, error) {
	val, exists := c.Get("username")
	if !exists {
		return "", errors.New("username not found")
	}
	username, ok := val.(string)
	if !ok {
		return "", errors.New("username has invalid type")
	}
	return username, nil
}
