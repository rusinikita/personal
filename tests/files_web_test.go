package tests

// Covers GET /web/files/*key from docs/functions/files-spec.md.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"personal/action/files"
	"personal/domain"
	"personal/gateways"
)

func (s *IntegrationTestSuite) filesRouter(userID int64) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		reqCtx := gateways.WithFileStorage(c.Request.Context(), s.FileStorage())
		reqCtx = gateways.WithUserID(reqCtx, userID)
		c.Request = c.Request.WithContext(reqCtx)
		c.Next()
	})
	r.GET("/web/files/*key", files.FileWebHandler)
	return r
}

func (s *IntegrationTestSuite) TestFileWeb_Serve() {
	ctx := s.Context()
	userID := gateways.UserIDFromContext(ctx)
	require.NoError(s.T(), s.FileStorage().PutFile(ctx, domain.File{
		Key: "learning/audio/42.mp3", ContentType: "audio/mpeg", Data: []byte("0123456789"),
	}))
	file, err := s.FileStorage().OpenFile(ctx, "learning/audio/42.mp3")
	require.NoError(s.T(), err)
	require.NotNil(s.T(), file)
	modifiedAt := file.ModifiedAt
	require.NoError(s.T(), file.Body.Close())

	tests := []struct {
		name        string
		userID      int64
		target      string
		headers     map[string]string
		wantStatus  int
		wantBody    string
		wantHeaders map[string]string
	}{
		{
			name:       "returns the file with content type and cache headers",
			userID:     userID,
			target:     "/web/files/learning/audio/42.mp3",
			wantStatus: http.StatusOK,
			wantBody:   "0123456789",
			wantHeaders: map[string]string{
				"Content-Type":           "audio/mpeg",
				"Cache-Control":          "private, no-cache",
				"X-Content-Type-Options": "nosniff",
				"Accept-Ranges":          "bytes",
			},
		},
		{
			name:        "range request returns the requested part",
			userID:      userID,
			target:      "/web/files/learning/audio/42.mp3",
			headers:     map[string]string{"Range": "bytes=2-5"},
			wantStatus:  http.StatusPartialContent,
			wantBody:    "2345",
			wantHeaders: map[string]string{"Content-Range": "bytes 2-5/10"},
		},
		{
			name:       "not modified since last fetch returns 304",
			userID:     userID,
			target:     "/web/files/learning/audio/42.mp3",
			headers:    map[string]string{"If-Modified-Since": modifiedAt.Add(time.Second).UTC().Format(http.TimeFormat)},
			wantStatus: http.StatusNotModified,
		},
		{
			name:       "missing file returns 404",
			userID:     userID,
			target:     "/web/files/learning/audio/missing.mp3",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "another user's file returns 404",
			userID:     userID + 1,
			target:     "/web/files/learning/audio/42.mp3",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "key with .. returns 400",
			userID:     userID,
			target:     "/web/files/learning/%2E%2E/audio/42.mp3",
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			req := httptest.NewRequest(http.MethodGet, tt.target, nil)
			for name, value := range tt.headers {
				req.Header.Set(name, value)
			}
			w := httptest.NewRecorder()
			s.filesRouter(tt.userID).ServeHTTP(w, req)

			assert.Equal(s.T(), tt.wantStatus, w.Code)
			if tt.wantBody != "" {
				assert.Equal(s.T(), tt.wantBody, w.Body.String())
			}
			for name, value := range tt.wantHeaders {
				assert.Equal(s.T(), value, w.Header().Get(name), name)
			}
		})
	}
}

func (s *IntegrationTestSuite) TestFileWeb_NotConfigured() {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/web/files/*key", files.FileWebHandler)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/web/files/a.txt", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(s.T(), http.StatusServiceUnavailable, w.Code)
}
