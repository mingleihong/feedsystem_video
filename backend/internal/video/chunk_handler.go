package video

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"feedsystem_video_go/internal/middleware/jwt"
	rediscache "feedsystem_video_go/internal/middleware/redis"
	"feedsystem_video_go/internal/storage"

	"github.com/gin-gonic/gin"
)

const sessionTTL = 24 * time.Hour

var (
	fileMD5Pattern  = regexp.MustCompile(`^[0-9a-f]{32}$`)
	uploadIDPattern = regexp.MustCompile(`^[0-9a-f]{32}-[1-9][0-9]{0,8}$`)
)

type multipartVideoStorage interface {
	CreateVideoUpload(ctx context.Context, key string) (string, error)
	PresignPart(ctx context.Context, key, uploadID string, number int, size int64, contentMD5 string) (string, error)
	ListParts(ctx context.Context, key, uploadID string) ([]storage.Part, error)
	CompleteUpload(ctx context.Context, key, uploadID string, parts []storage.Part) error
	ObjectSize(ctx context.Context, key string) (int64, error)
	AbortUpload(ctx context.Context, key, uploadID string) error
	PublicURL(key string) string
}

type ChunkUploadHandler struct {
	cache   *rediscache.Client
	storage multipartVideoStorage
}

func NewChunkUploadHandler(cache *rediscache.Client, r2 *storage.R2) *ChunkUploadHandler {
	handler := &ChunkUploadHandler{cache: cache}
	if r2 != nil {
		handler.storage = r2
	}
	return handler
}

func (h *ChunkUploadHandler) accountID(c *gin.Context) (uint, bool) {
	c.Header("Cache-Control", "no-store")
	if h.cache == nil || h.storage == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "video multipart upload requires R2 and Redis"})
		return 0, false
	}
	accountID, err := jwt.GetAccountID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		return 0, false
	}
	return accountID, true
}

func (h *ChunkUploadHandler) sessionKey(accountID uint, uploadID string) string {
	return h.cache.Key("r2_video_upload:%d:%s", accountID, uploadID)
}

func newVideoObjectKey(accountID uint) (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", fmt.Errorf("rand.Read: %w", err)
	}
	return fmt.Sprintf("videos/%d/%s/%s.mp4", accountID, time.Now().UTC().Format("20060102"), hex.EncodeToString(id[:])), nil
}

func (h *ChunkUploadHandler) getSession(ctx context.Context, key string) (chunkUploadSession, error) {
	var session chunkUploadSession
	data, err := h.cache.GetBytes(ctx, key)
	if err != nil {
		return session, err
	}
	err = json.Unmarshal(data, &session)
	return session, err
}

func (h *ChunkUploadHandler) InitChunkUpload(c *gin.Context) {
	accountID, ok := h.accountID(c)
	if !ok {
		return
	}
	var req InitChunkUploadRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid video upload request"})
		return
	}
	if req.FileSize > maxVideoSize || !strings.EqualFold(filepath.Ext(req.Filename), ".mp4") || !fileMD5Pattern.MatchString(req.FileHash) ||
		len(req.PartHashes) != int((req.FileSize+ChunkSize-1)/ChunkSize) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid MP4 filename or upload manifest"})
		return
	}
	for _, hash := range req.PartHashes {
		if !fileMD5Pattern.MatchString(hash) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid part MD5"})
			return
		}
	}

	// A file's fingerprint lets the same account resume after reopening the page.
	uploadID := fmt.Sprintf("%s-%d", req.FileHash, req.FileSize)
	key := h.sessionKey(accountID, uploadID)
	ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
	defer cancel()

	lockKey := key + ":init"
	token, locked, err := h.cache.Lock(ctx, lockKey, 45*time.Second)
	if err != nil {
		uploadCacheError(c, err)
		return
	}
	if !locked {
		c.JSON(http.StatusConflict, gin.H{"error": "upload initialization in progress, please retry"})
		return
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = h.cache.Unlock(cleanupCtx, lockKey, token)
	}()

	session, err := h.getSession(ctx, key)
	if err == nil {
		if !slices.Equal(session.PartHashes, req.PartHashes) {
			c.JSON(http.StatusConflict, gin.H{"error": "upload manifest differs from the saved session"})
			return
		}
		status, statusErr := h.status(ctx, uploadID, session)
		if !errors.Is(statusErr, storage.ErrUploadNotFound) {
			h.writeStatus(c, status, statusErr)
			return
		}
	} else if !rediscache.IsMiss(err) {
		uploadCacheError(c, err)
		return
	}

	objectKey, err := newVideoObjectKey(accountID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate video object key"})
		return
	}
	r2UploadID, err := h.storage.CreateVideoUpload(ctx, objectKey)
	if err != nil {
		uploadStorageError(c, err)
		return
	}
	session = chunkUploadSession{ObjectKey: objectKey, R2UploadID: r2UploadID, FileSize: req.FileSize, PartHashes: req.PartHashes}
	data, err := json.Marshal(session)
	if err == nil {
		err = h.cache.SetBytes(ctx, key, data, sessionTTL)
	}
	if err != nil {
		// Redis may have saved the session even if its reply was lost. Init can
		// replace it on retry if the associated R2 upload was aborted.
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if abortErr := h.storage.AbortUpload(cleanupCtx, objectKey, r2UploadID); abortErr != nil {
			log.Printf("R2 video upload cleanup: %v", abortErr)
		}
		uploadCacheError(c, err)
		return
	}

	status, err := h.signMissingParts(ctx, uploadID, session, nil)
	h.writeStatus(c, status, err)
}

func (h *ChunkUploadHandler) readSession(c *gin.Context) (string, chunkUploadSession, bool) {
	accountID, ok := h.accountID(c)
	if !ok {
		return "", chunkUploadSession{}, false
	}
	var req chunkUploadRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<10)
	if err := c.ShouldBindJSON(&req); err != nil || !uploadIDPattern.MatchString(req.UploadID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid upload ID"})
		return "", chunkUploadSession{}, false
	}
	session, err := h.getSession(c.Request.Context(), h.sessionKey(accountID, req.UploadID))
	if rediscache.IsMiss(err) {
		c.JSON(http.StatusNotFound, gin.H{"error": "upload session not found"})
	} else if err != nil {
		uploadCacheError(c, err)
	}
	return req.UploadID, session, err == nil
}

func (h *ChunkUploadHandler) ChunkStatus(c *gin.Context) {
	uploadID, session, ok := h.readSession(c)
	if !ok {
		return
	}
	status, err := h.status(c.Request.Context(), uploadID, session)
	h.writeStatus(c, status, err)
}

func (h *ChunkUploadHandler) status(ctx context.Context, uploadID string, session chunkUploadSession) (chunkUploadStatus, error) {
	parts, err := h.storage.ListParts(ctx, session.ObjectKey, session.R2UploadID)
	if errors.Is(err, storage.ErrUploadNotFound) {
		playURL, headErr := h.completedURL(ctx, session)
		if headErr != nil {
			return chunkUploadStatus{}, headErr
		}
		status := newUploadStatus(uploadID, session)
		status.PlayURL = playURL
		for number := 1; number <= status.TotalChunks; number++ {
			status.UploadedParts = append(status.UploadedParts, number)
		}
		return status, nil
	}
	if err != nil {
		return chunkUploadStatus{}, err
	}
	return h.signMissingParts(ctx, uploadID, session, validParts(session, parts))
}

func newUploadStatus(uploadID string, session chunkUploadSession) chunkUploadStatus {
	return chunkUploadStatus{
		UploadID:      uploadID,
		ChunkSize:     ChunkSize,
		TotalChunks:   len(session.PartHashes),
		UploadedParts: []int{},
		PendingParts:  []signedUploadPart{},
	}
}

func validParts(session chunkUploadSession, parts []storage.Part) map[int]storage.Part {
	valid := make(map[int]storage.Part, len(parts))
	for _, part := range parts {
		if part.Number >= 1 && part.Number <= len(session.PartHashes) &&
			part.Size == session.partSize(part.Number) &&
			strings.EqualFold(strings.Trim(part.ETag, `"`), session.PartHashes[part.Number-1]) {
			valid[part.Number] = part
		}
	}
	return valid
}

func (h *ChunkUploadHandler) signMissingParts(ctx context.Context, uploadID string, session chunkUploadSession, valid map[int]storage.Part) (chunkUploadStatus, error) {
	status := newUploadStatus(uploadID, session)
	for i, hash := range session.PartHashes {
		number := i + 1
		if _, ok := valid[number]; ok {
			status.UploadedParts = append(status.UploadedParts, number)
			continue
		}
		digest, err := hex.DecodeString(hash)
		if err != nil {
			return status, err
		}
		md5Header := base64.StdEncoding.EncodeToString(digest)
		signedURL, err := h.storage.PresignPart(ctx, session.ObjectKey, session.R2UploadID, number, session.partSize(number), md5Header)
		if err != nil {
			return status, err
		}
		status.PendingParts = append(status.PendingParts, signedUploadPart{Number: number, URL: signedURL, ContentMD5: md5Header})
	}
	return status, nil
}

func (h *ChunkUploadHandler) CompleteChunkUpload(c *gin.Context) {
	_, session, ok := h.readSession(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	parts, err := h.storage.ListParts(ctx, session.ObjectKey, session.R2UploadID)
	if errors.Is(err, storage.ErrUploadNotFound) {
		playURL, headErr := h.completedURL(ctx, session)
		h.writeCompletion(c, playURL, headErr)
		return
	}
	if err != nil {
		uploadStorageError(c, err)
		return
	}
	valid := validParts(session, parts)
	if len(valid) != len(session.PartHashes) {
		c.JSON(http.StatusConflict, gin.H{"error": "video parts are missing or invalid", "missing": len(session.PartHashes) - len(valid)})
		return
	}
	ordered := make([]storage.Part, 0, len(valid))
	for number := 1; number <= len(valid); number++ {
		ordered = append(ordered, valid[number])
	}
	if err := h.storage.CompleteUpload(ctx, session.ObjectKey, session.R2UploadID, ordered); err != nil {
		// R2 may have accepted a concurrent completion or lost the first reply.
		playURL, headErr := h.completedURL(ctx, session)
		if headErr == nil {
			h.writeCompletion(c, playURL, nil)
		} else {
			uploadStorageError(c, err)
		}
		return
	}
	h.writeCompletion(c, h.storage.PublicURL(session.ObjectKey), nil)
}

func (h *ChunkUploadHandler) completedURL(ctx context.Context, session chunkUploadSession) (string, error) {
	size, err := h.storage.ObjectSize(ctx, session.ObjectKey)
	if err != nil {
		return "", err
	}
	if size != session.FileSize {
		return "", errors.New("completed video has an unexpected size")
	}
	return h.storage.PublicURL(session.ObjectKey), nil
}

func (h *ChunkUploadHandler) writeStatus(c *gin.Context, status chunkUploadStatus, err error) {
	if err != nil {
		uploadStorageError(c, err)
		return
	}
	c.JSON(http.StatusOK, status)
}

func (h *ChunkUploadHandler) writeCompletion(c *gin.Context, playURL string, err error) {
	if err != nil {
		uploadStorageError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"url": playURL, "play_url": playURL})
}

func uploadCacheError(c *gin.Context, err error) {
	log.Printf("video upload session: %v", err)
	c.JSON(http.StatusServiceUnavailable, gin.H{"error": "video upload session storage is unavailable"})
}

func uploadStorageError(c *gin.Context, err error) {
	if errors.Is(err, storage.ErrUploadNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "video upload no longer exists"})
		return
	}
	log.Printf("R2 video upload: %v", err)
	c.JSON(http.StatusBadGateway, gin.H{"error": "R2 video storage request failed"})
}
