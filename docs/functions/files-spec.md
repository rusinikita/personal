# Files - Complete Specification

## Overview

Infrastructure enabler: a file storage gateway around `minio-go` for a private S3 bucket in Neon Object Storage (the same Neon project as the Postgres database), and one web handler that shows a stored file to a logged-in user.

- **Gateway** writes a file, opens it for streaming, and creates a time-limited public read link (presigned GET URL)
- **Web pages** show a file through the app: `GET /web/files/*key` behind `WebMiddleware` streams the bytes from the bucket, so `<img>` and `<audio>` tags get a stable, session-checked URL with Range support (audio seeking, Safari playback). The bucket is never exposed to the browser
- **Presigned links** are only for places without a web session (a link in chat or Telegram); no feature uses them yet

Every object key is prefixed with the `user_id` from the context (`users/{user_id}/{key}`), so the gateway and the handler only ever reach the current user's files, without a table lookup. No MCP tools, no tables: features that store files (pronunciation audio in `learning-spec.md`, images and PDFs in `docs-spec.md`) keep their own metadata and link to a file by its key.

## Architecture Diagrams

### Entity Relation Diagram

No entities and no tables. Files are objects in the bucket, keyed `users/{user_id}/{key}`; metadata tables are added by the features that own the files.

### C4 Context Diagram

```mermaid
graph TB
    Action[Future actions: learning audio, docs files]
    Browser[Browser: img / audio tags]
    Outside[Chat / Telegram link]

    subgraph "Personal App"
        Handler[GET /web/files/*key<br/>action/files]
        FS[FileStorage gateway<br/>gateways/filestorage]
    end

    S3[Neon Object Storage<br/>private bucket]
    RustFS[Local RustFS container<br/>tests only]

    Action -->|PutFile / PresignGetFile| FS
    Browser -->|session cookie, Range| Handler
    Handler -->|OpenFile| FS
    FS -->|PutObject / GetObject / presign, path-style SigV4| S3
    FS -.->|same calls in E2E tests| RustFS
    Outside -->|GET presigned URL| S3
```

## Database Schema

### SQL DDL

None. No migration file is added.

## Go Code Structure

### Domain Models

```go
// domain/file.go

// File is a file to write. Key is relative to the user's prefix
// (e.g. "learning/audio/42.mp3"); the gateway adds "users/{user_id}/".
type File struct {
    Key         string
    ContentType string
    Data        []byte
}

// FileObject is an opened stored file. The caller closes Body.
type FileObject struct {
    Key         string
    ContentType string
    Size        int64
    ModifiedAt  time.Time
    Body        io.ReadSeekCloser
}
```

### Repository Interface

New gateway interface, separate from `gateways.DB`, in `gateways/interfaces.go`:

```go
// FileStorage stores files in an S3-compatible bucket, scoped by the user_id from ctx.
type FileStorage interface {
    PutFile(ctx context.Context, file domain.File) error                                // creates or overwrites
    OpenFile(ctx context.Context, key string) (*domain.FileObject, error)               // nil when not found
    PresignGetFile(ctx context.Context, key string, ttl time.Duration) (string, error)  // public read URL valid for ttl
}
```

Context wiring in `gateways/context.go`, mirroring `WithTelegram`/`TelegramFromContext`:

```go
func WithFileStorage(ctx context.Context, fs FileStorage) context.Context
func FileStorageFromContext(ctx context.Context) FileStorage
```

Implementation: `gateways/filestorage/client.go` — wraps `*minio.Client` (`BucketLookup: minio.BucketLookupPath`, region set explicitly) and the bucket name. Constructor `NewClient(endpointURL, accessKey, secretKey, region, bucket string) (*Client, error)`: parses the scheme of `endpointURL` into minio's `Secure` flag. `OpenFile` returns the `*minio.Object` as `Body` (it supports `Seek`). Key validation (`ValidateFileKey`: not empty, no `..` segment, no leading `/`) is shared by the gateway and the handler; an empty content type or a ttl out of range returns an error before any S3 call.

`transport/web.Register` takes the `FileStorage` and puts it into the request context for the files route.

## MCP Tools / HTTP Handlers / Bot Commands

### GET /web/files/*key

`action/files.FileWebHandler`, behind `WebMiddleware`. Opens the current user's file and streams it with `http.ServeContent`: `Content-Type` from the object, Range requests (206), `Last-Modified` with `If-Modified-Since` (304). Headers `Cache-Control: private, no-cache` (the browser keeps the file but revalidates, so an overwritten key shows the new bytes) and `X-Content-Type-Options: nosniff`. Invalid key → 400, missing file → 404.

## Configuration

- **`AWS_ENDPOINT_URL_S3`**: bucket endpoint with scheme, e.g. `https://br-xxx.storage.c-1.us-east-2.aws.neon.tech`; required
- **`AWS_ACCESS_KEY_ID`** / **`AWS_SECRET_ACCESS_KEY`**: Neon credential with `storage:read` and `storage:write` scopes; required
- **`AWS_REGION`**: bucket region, e.g. `us-east-2`; required
- **`S3_BUCKET`**: bucket name; required
- Presigned URL ttl: 1 second to 7 days (SigV4 limit)

The client is created in `main.go` and passed to `web.Register`, like the Telegram client is wired; a missing env var fails the app at startup. `.env.example` lists the five variables.

## E2E Tests

A RustFS container (`rustfs/rustfs`, S3-compatible, started with `testcontainers.GenericContainer`) is started in `SetupSuite` next to Postgres; the test bucket is created once in setup. MinIO images are no longer published, so the tests don't use MinIO.

In `tests/filestorage_test.go`:

- `TestFileStorage_PutOpen`: write then open returns the same bytes, content type and size; overwrite the same key returns the new bytes; missing key returns nil; a file written by another user is not visible; invalid key and empty content type return an error
- `TestFileStorage_PresignGet`: the link, fetched with a plain `http.Get`, returns the same bytes and content type; a link to a missing key returns 404; ttl of 0 or over 7 days returns an error

In `tests/files_web_test.go`:

- `TestFileWeb_*`: success returns the bytes, content type and cache headers; Range request returns 206 with the requested part; `If-Modified-Since` returns 304; missing file → 404; another user's file → 404; key with `..` → 400; file storage not configured → 503

## Changelog

- **28-11-26** — initial version: `FileStorage` gateway on `minio-go` (write, open for streaming, presigned read link), `GET /web/files/*key` handler that streams the current user's file to web pages, S3 env vars required at startup with the client wired into `main.go`, E2E tests against a local RustFS container (MinIO images are no longer published)
