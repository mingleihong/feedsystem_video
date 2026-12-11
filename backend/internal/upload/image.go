package upload

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"log"
	"net/http"
	"path"
	"strings"

	"github.com/gin-gonic/gin"
)

const maxImageSize = 10 << 20

type imageStorage interface {
	PutObject(ctx context.Context, key string, body io.Reader, size int64, contentType string) error
	PublicURL(key string) string
}

// Image uploads the multipart file and returns its public URL, or writes an HTTP error.
func Image(c *gin.Context, store imageStorage, objectDir string) (string, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxImageSize+(1<<20))
	f, err := c.FormFile("file")
	if err != nil {
		var sizeErr *http.MaxBytesError
		if errors.As(err, &sizeErr) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid file size"})
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"error": "missing file"})
		}
		return "", false
	}
	if f.Size <= 0 || f.Size > maxImageSize {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid file size"})
		return "", false
	}

	ext := strings.ToLower(path.Ext(f.Filename))
	var contentType string
	switch ext {
	case ".jpg", ".jpeg":
		contentType = "image/jpeg"
	case ".png":
		contentType = "image/png"
	case ".webp":
		contentType = "image/webp"
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "only .jpg/.jpeg/.png/.webp is allowed"})
		return "", false
	}

	file, err := f.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read uploaded image"})
		return "", false
	}
	defer file.Close()

	sample := make([]byte, min(512, f.Size))
	if _, err := io.ReadFull(file, sample); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read uploaded image"})
		return "", false
	}
	if http.DetectContentType(sample) != contentType {
		c.JSON(http.StatusBadRequest, gin.H{"error": "image content does not match the file extension"})
		return "", false
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read uploaded image"})
		return "", false
	}

	key := path.Join(objectDir, rand.Text()+ext)
	if err := store.PutObject(c.Request.Context(), key, file, f.Size, contentType); err != nil {
		log.Printf("R2 image upload failed: %v", err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "failed to upload image to R2"})
		return "", false
	}
	return store.PublicURL(key), true
}
