package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	sloggin "github.com/samber/slog-gin"

	"personal/action/auth"
	"personal/gateways/db"
	"personal/gateways/filestorage"
	"personal/gateways/telegram"
	mcp2 "personal/transport/mcp"
	"personal/transport/web"
)

func main() {
	err := godotenv.Load(".env.local")
	if err != nil {
		log.Println("Error loading .env.local file", err)
	}

	// Initialize database connection
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL environment variable not set")
	}

	pgxPoolConfig, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		log.Fatal("DATABASE_URL format err", err)
	}

	conn, err := pgxpool.NewWithConfig(context.Background(), pgxPoolConfig)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer conn.Close()

	err = conn.Ping(context.Background())
	if err != nil {
		log.Fatalf("Failed to ping database: %v", err)
	}

	// Create database repository
	repo, dbMaintainer := db.NewRepository(conn)

	// Apply migrations
	if err := dbMaintainer.ApplyMigrations(context.Background()); err != nil {
		log.Printf("Warning: Failed to apply migrations: %v", err)
	}

	// Initialize Telegram gateway
	telegramBotToken := os.Getenv("TELEGRAM_BOT_TOKEN")
	if telegramBotToken == "" {
		log.Fatal("TELEGRAM_BOT_TOKEN environment variable not set")
	}
	telegramChatIDStr := os.Getenv("TELEGRAM_CHAT_ID")
	if telegramChatIDStr == "" {
		log.Fatal("TELEGRAM_CHAT_ID environment variable not set")
	}
	telegramChatID, err := strconv.ParseInt(telegramChatIDStr, 10, 64)
	if err != nil {
		log.Fatal("TELEGRAM_CHAT_ID format err", err)
	}
	telegramClient, err := telegram.NewClient(telegramBotToken, telegramChatID)
	if err != nil {
		log.Fatalf("Failed to create telegram client: %v", err)
	}

	// Initialize file storage gateway (Neon Object Storage, S3-compatible)
	fileStorageEnv := map[string]string{}
	for _, name := range []string{"AWS_ENDPOINT_URL_S3", "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_REGION", "S3_BUCKET"} {
		fileStorageEnv[name] = os.Getenv(name)
		if fileStorageEnv[name] == "" {
			log.Fatalf("%s environment variable not set", name)
		}
	}
	fileStorage, err := filestorage.NewClient(
		fileStorageEnv["AWS_ENDPOINT_URL_S3"],
		fileStorageEnv["AWS_ACCESS_KEY_ID"],
		fileStorageEnv["AWS_SECRET_ACCESS_KEY"],
		fileStorageEnv["AWS_REGION"],
		fileStorageEnv["S3_BUCKET"],
	)
	if err != nil {
		log.Fatalf("Failed to create file storage client: %v", err)
	}

	server := mcp2.Server(repo, telegramClient)

	// Create the streamable HTTP handler.
	handler := mcp.NewStreamableHTTPHandler(
		func(req *http.Request) *mcp.Server {
			return server
		},
		&mcp.StreamableHTTPOptions{
			Stateless:                    true,
			JSONResponse:                 true,
			PropagateRequestCancellation: true,
		},
	)

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	config := sloggin.Config{
		WithRequestID:      true,
		WithRequestBody:    true,
		WithRequestHeader:  true,
		WithResponseBody:   true,
		WithResponseHeader: true,
	}

	router := gin.New()
	router.Use(sloggin.NewWithConfig(logger, config), gin.Recovery())

	gin.SetMode(gin.DebugMode)

	// Initialize OAuth users and JWT secret from environment variables
	auth.InitializeAuth()

	authRequired := router.Group("/app")

	authDisabled := os.Getenv("AUTH_DISABLED") != ""

	if !authDisabled {
		if err := repo.DeleteExpiredOAuthState(context.Background()); err != nil {
			log.Printf("Warning: Failed to delete expired OAuth state: %v", err)
		}
		web.RegisterOAuth(router, repo)

		authRequired.Use(auth.Middleware())
	}

	authRequired.Any("/mcp", func(ctx *gin.Context) {
		handler.ServeHTTP(ctx.Writer, ctx.Request)
	})

	// All /web/* dashboards, web session login, and /money/import — see
	// transport/web.
	web.Register(router, repo, fileStorage, authDisabled)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8081"
	}

	err = router.Run(":" + port)
	if err != nil {
		log.Fatal(err)
	}
}
