package tests

// Covers the FileStorage gateway (PutFile, OpenFile, PresignGetFile) from
// docs/functions/files-spec.md, against a local MinIO container.

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"personal/domain"
	"personal/gateways"
)

func (s *IntegrationTestSuite) readFile(ctx context.Context, key string) *domain.File {
	file, err := s.FileStorage().OpenFile(ctx, key)
	require.NoError(s.T(), err)
	if file == nil {
		return nil
	}
	defer file.Body.Close()

	data, err := io.ReadAll(file.Body)
	require.NoError(s.T(), err)
	assert.Equal(s.T(), int64(len(data)), file.Size)
	assert.False(s.T(), file.ModifiedAt.IsZero())

	return &domain.File{Key: file.Key, ContentType: file.ContentType, Data: data}
}

func (s *IntegrationTestSuite) TestFileStorage_PutOpen() {
	ctx := s.Context()
	otherUserCtx := gateways.WithUserID(ctx, gateways.UserIDFromContext(ctx)+1)
	fs := s.FileStorage()

	tests := []struct {
		name    string
		writes  []domain.File
		readCtx context.Context
		readKey string
		want    *domain.File
		wantErr string
	}{
		{
			name:    "write then open returns the same file",
			writes:  []domain.File{{Key: "learning/audio/1.mp3", ContentType: "audio/mpeg", Data: []byte("mp3 bytes")}},
			readKey: "learning/audio/1.mp3",
			want:    &domain.File{Key: "learning/audio/1.mp3", ContentType: "audio/mpeg", Data: []byte("mp3 bytes")},
		},
		{
			name: "overwrite the same key returns the new file",
			writes: []domain.File{
				{Key: "docs/picture.png", ContentType: "image/png", Data: []byte("old")},
				{Key: "docs/picture.png", ContentType: "image/jpeg", Data: []byte("new picture")},
			},
			readKey: "docs/picture.png",
			want:    &domain.File{Key: "docs/picture.png", ContentType: "image/jpeg", Data: []byte("new picture")},
		},
		{
			name:    "missing key returns nil",
			readKey: "missing.txt",
		},
		{
			name:    "another user's file is not visible",
			writes:  []domain.File{{Key: "private.txt", ContentType: "text/plain", Data: []byte("secret")}},
			readCtx: otherUserCtx,
			readKey: "private.txt",
		},
		{
			name:    "key with .. is rejected",
			writes:  []domain.File{{Key: "../other/file.txt", ContentType: "text/plain", Data: []byte("x")}},
			wantErr: "file key",
		},
		{
			name:    "key with leading slash is rejected",
			writes:  []domain.File{{Key: "/file.txt", ContentType: "text/plain", Data: []byte("x")}},
			wantErr: "file key",
		},
		{
			name:    "empty content type is rejected",
			writes:  []domain.File{{Key: "file.txt", Data: []byte("x")}},
			wantErr: "content type is required",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			for _, file := range tt.writes {
				err := fs.PutFile(ctx, file)
				if tt.wantErr != "" {
					require.ErrorContains(s.T(), err, tt.wantErr)
					return
				}
				require.NoError(s.T(), err)
			}

			readCtx := tt.readCtx
			if readCtx == nil {
				readCtx = ctx
			}
			assert.Equal(s.T(), tt.want, s.readFile(readCtx, tt.readKey))
		})
	}
}

func (s *IntegrationTestSuite) TestFileStorage_PresignGet() {
	ctx := s.Context()
	fs := s.FileStorage()
	require.NoError(s.T(), fs.PutFile(ctx, domain.File{Key: "audio/word.mp3", ContentType: "audio/mpeg", Data: []byte("word audio")}))

	tests := []struct {
		name            string
		key             string
		ttl             time.Duration
		wantErr         string
		wantStatus      int
		wantBody        string
		wantContentType string
	}{
		{
			name:            "link returns the file over plain http",
			key:             "audio/word.mp3",
			ttl:             time.Minute,
			wantStatus:      http.StatusOK,
			wantBody:        "word audio",
			wantContentType: "audio/mpeg",
		},
		{
			name:       "link to a missing key returns 404",
			key:        "audio/missing.mp3",
			ttl:        time.Minute,
			wantStatus: http.StatusNotFound,
		},
		{
			name:    "zero ttl is rejected",
			key:     "audio/word.mp3",
			ttl:     0,
			wantErr: "ttl",
		},
		{
			name:    "ttl over 7 days is rejected",
			key:     "audio/word.mp3",
			ttl:     8 * 24 * time.Hour,
			wantErr: "ttl",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			link, err := fs.PresignGetFile(ctx, tt.key, tt.ttl)
			if tt.wantErr != "" {
				require.ErrorContains(s.T(), err, tt.wantErr)
				return
			}
			require.NoError(s.T(), err)

			resp, err := http.Get(link)
			require.NoError(s.T(), err)
			defer resp.Body.Close()

			assert.Equal(s.T(), tt.wantStatus, resp.StatusCode)
			if tt.wantStatus != http.StatusOK {
				return
			}
			body, err := io.ReadAll(resp.Body)
			require.NoError(s.T(), err)
			assert.Equal(s.T(), tt.wantBody, string(body))
			assert.Equal(s.T(), tt.wantContentType, resp.Header.Get("Content-Type"))
		})
	}
}
