package filestorage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"personal/domain"
	"personal/gateways"
)

// MaxPresignTTL is the longest validity of a presigned URL allowed by SigV4.
const MaxPresignTTL = 7 * 24 * time.Hour

// Client stores files in one S3-compatible bucket (Neon Object Storage in
// production, MinIO in tests), under "users/{user_id}/" taken from ctx.
type Client struct {
	s3     *minio.Client
	bucket string
}

// NewClient creates a file storage client. endpointURL includes the scheme
// (https://... or http://...), which decides whether TLS is used.
func NewClient(endpointURL, accessKey, secretKey, region, bucket string) (*Client, error) {
	endpoint, err := url.Parse(endpointURL)
	if err != nil {
		return nil, fmt.Errorf("parse s3 endpoint url: %w", err)
	}
	if endpoint.Host == "" || (endpoint.Scheme != "http" && endpoint.Scheme != "https") {
		return nil, fmt.Errorf("s3 endpoint url must be http(s)://host, got %q", endpointURL)
	}
	if bucket == "" {
		return nil, errors.New("s3 bucket is required")
	}

	s3, err := minio.New(endpoint.Host, &minio.Options{
		Creds:        credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure:       endpoint.Scheme == "https",
		Region:       region,
		BucketLookup: minio.BucketLookupPath,
	})
	if err != nil {
		return nil, fmt.Errorf("create s3 client: %w", err)
	}

	return &Client{s3: s3, bucket: bucket}, nil
}

func (c *Client) PutFile(ctx context.Context, file domain.File) error {
	objectKey, err := userObjectKey(ctx, file.Key)
	if err != nil {
		return err
	}
	if file.ContentType == "" {
		return errors.New("file content type is required")
	}

	_, err = c.s3.PutObject(ctx, c.bucket, objectKey, bytes.NewReader(file.Data), int64(len(file.Data)),
		minio.PutObjectOptions{ContentType: file.ContentType})
	if err != nil {
		return fmt.Errorf("put file: %w", err)
	}

	return nil
}

func (c *Client) OpenFile(ctx context.Context, key string) (*domain.FileObject, error) {
	objectKey, err := userObjectKey(ctx, key)
	if err != nil {
		return nil, err
	}

	object, err := c.s3.GetObject(ctx, c.bucket, objectKey, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("open file: %w", err)
	}

	info, err := object.Stat()
	if err != nil {
		_ = object.Close()
		if minio.ToErrorResponse(err).StatusCode == http.StatusNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("stat file: %w", err)
	}

	return &domain.FileObject{
		Key:         key,
		ContentType: info.ContentType,
		Size:        info.Size,
		ModifiedAt:  info.LastModified,
		Body:        object,
	}, nil
}

func (c *Client) PresignGetFile(ctx context.Context, key string, ttl time.Duration) (string, error) {
	objectKey, err := userObjectKey(ctx, key)
	if err != nil {
		return "", err
	}
	if ttl < time.Second || ttl > MaxPresignTTL {
		return "", fmt.Errorf("presigned url ttl must be between 1s and %s", MaxPresignTTL)
	}

	u, err := c.s3.PresignedGetObject(ctx, c.bucket, objectKey, ttl, nil)
	if err != nil {
		return "", fmt.Errorf("presign file: %w", err)
	}

	return u.String(), nil
}

func userObjectKey(ctx context.Context, key string) (string, error) {
	if err := domain.ValidateFileKey(key); err != nil {
		return "", err
	}

	return fmt.Sprintf("users/%d/%s", gateways.UserIDFromContext(ctx), key), nil
}
