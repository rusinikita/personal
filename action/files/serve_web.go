package files

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"personal/domain"
	"personal/gateways"
)

// FileWebHandler serves GET /web/files/*key: streams the current user's file
// so <img> and <audio> tags get a session-checked URL with Range support.
func FileWebHandler(c *gin.Context) {
	ctx := c.Request.Context()

	storage := gateways.FileStorageFromContext(ctx)
	if storage == nil {
		c.String(http.StatusServiceUnavailable, "file storage is not configured")
		return
	}

	key := strings.TrimPrefix(c.Param("key"), "/")
	if err := domain.ValidateFileKey(key); err != nil {
		c.String(http.StatusBadRequest, err.Error())
		return
	}

	file, err := storage.OpenFile(ctx, key)
	if err != nil {
		c.String(http.StatusInternalServerError, "failed to open file")
		return
	}
	if file == nil {
		c.String(http.StatusNotFound, "file not found")
		return
	}
	defer file.Body.Close()

	header := c.Writer.Header()
	header.Set("Content-Type", file.ContentType)
	header.Set("Cache-Control", "private, no-cache")
	header.Set("X-Content-Type-Options", "nosniff")

	http.ServeContent(c.Writer, c.Request, "", file.ModifiedAt, file.Body)
}
