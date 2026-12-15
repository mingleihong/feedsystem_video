package http

import (
	"encoding/json"
	"errors"
	"feedsystem_video_go/internal/middleware/jwt"
	"feedsystem_video_go/internal/notification"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type NotificationHandler struct {
	repo    *notification.Repository
	mu      sync.RWMutex
	clients map[uint]map[chan notification.Notification]struct{}
}

func NewNotificationHandler(repo *notification.Repository) *NotificationHandler {
	return &NotificationHandler{
		repo:    repo,
		clients: make(map[uint]map[chan notification.Notification]struct{}),
	}
}

func (h *NotificationHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.GET("/stream", h.stream)
	group.POST("/list", h.list)
	group.POST("/markRead", h.markRead)
	group.POST("/unreadCount", h.unreadCount)
}

func (h *NotificationHandler) Push(n notification.Notification) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for client := range h.clients[n.RecipientID] {
		select {
		case client <- n:
		default:
		}
	}
}

func (h *NotificationHandler) subscribe(userID uint) chan notification.Notification {
	client := make(chan notification.Notification, 20)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.clients[userID] == nil {
		h.clients[userID] = make(map[chan notification.Notification]struct{})
	}
	h.clients[userID][client] = struct{}{}
	return client
}

func (h *NotificationHandler) unsubscribe(userID uint, client chan notification.Notification) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.clients[userID], client)
	if len(h.clients[userID]) == 0 {
		delete(h.clients, userID)
	}
}

func (h *NotificationHandler) stream(c *gin.Context) {
	userID, ok := notificationAccountID(c)
	if !ok {
		return
	}

	client := h.subscribe(userID)
	defer h.unsubscribe(userID, client)

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	c.Writer.Flush()

	heartbeat := time.NewTicker(30 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case n := <-client:
			payload, err := json.Marshal(n)
			if err != nil {
				log.Printf("Encode SSE notification: %v", err)
				continue
			}
			if _, err := fmt.Fprintf(c.Writer, "data: %s\n\n", payload); err != nil {
				return
			}
		case <-heartbeat.C:
			if _, err := io.WriteString(c.Writer, ": keepalive\n\n"); err != nil {
				return
			}
		}
		c.Writer.Flush()
	}
}

func (h *NotificationHandler) list(c *gin.Context) {
	userID, ok := notificationAccountID(c)
	if !ok {
		return
	}
	notifications, err := h.repo.List(c.Request.Context(), userID)
	if err != nil {
		writeNotificationError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"notifications": notifications})
}

func (h *NotificationHandler) markRead(c *gin.Context) {
	userID, ok := notificationAccountID(c)
	if !ok {
		return
	}
	var request struct {
		ID *uint `json:"id"`
	}
	if err := c.ShouldBindJSON(&request); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := h.repo.MarkRead(c.Request.Context(), userID, request.ID); err != nil {
		writeNotificationError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "ok"})
}

func (h *NotificationHandler) unreadCount(c *gin.Context) {
	userID, ok := notificationAccountID(c)
	if !ok {
		return
	}
	count, err := h.repo.UnreadCount(c.Request.Context(), userID)
	if err != nil {
		writeNotificationError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"count": count})
}

func notificationAccountID(c *gin.Context) (uint, bool) {
	userID, err := jwt.GetAccountID(c)
	if err != nil || userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid account"})
		return 0, false
	}
	return userID, true
}

func writeNotificationError(c *gin.Context, err error) {
	log.Printf("Notification %s: %v", c.FullPath(), err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "notification request failed"})
}
