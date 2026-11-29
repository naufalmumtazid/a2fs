package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"

	"github.com/naufalmumtazid/a2fs/internal/idx/daytrade"
	idx "github.com/naufalmumtazid/a2fs/internal/idx/fundamental"
	"github.com/naufalmumtazid/a2fs/internal/repository"
	"github.com/naufalmumtazid/a2fs/pkg/downloader"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level:     slog.LevelDebug,
		AddSource: true,
	})))

	if err := godotenv.Load(); err != nil {
		slog.Warn("no .env file, using process environment", "error", err)
	}

	// Assumes repository.Connect returns (*gorm.DB, error).
	db, err := repository.Connect(os.Getenv("DB_DSN"))
	if err != nil {
		slog.Error("database connection failed", "error", err)
		os.Exit(1)
	}

	// Cancelled on Ctrl+C / SIGTERM: stops ingest jobs and the HTTP server.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// downloader -> parser -> database
	headless := os.Getenv("BROWSER_HEADLESS") != "false"
	fetcher := downloader.NewCookieFetcher(headless)
	repo := idx.NewRepository(db)
	importer := idx.NewImporter(repo, os.Getenv("TAXONOMY_DIR"), fetcher)
	service := idx.NewService(fetcher, importer)

	// database -> API
	handler := idx.NewHandler(ctx, service, repo)
	r := gin.Default()
	r.Use(func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
		}
		c.Header("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	})

	idx.RegisterRoutes(r, handler)

	daytradeRepo := daytrade.NewRepository(db)
	daytradeService := daytrade.NewService()
	daytradeHandler := daytrade.NewHandler(ctx, daytradeService, daytradeRepo)
	daytrade.RegisterRoutes(r, daytradeHandler)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	srv := &http.Server{Addr: ":" + port, Handler: r}

	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server failed", "error", err)
			stop()
		}
	}()
	slog.Info("server started", "addr", srv.Addr)

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("shutdown error", "error", err)
	}
}
