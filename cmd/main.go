package main

import (
	"log/slog"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"github.com/naufalmumtazid/a2fs/internal/idx"
	"github.com/naufalmumtazid/a2fs/internal/repository"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		slog.Error("ENV Error", "", err)
		return
	}

	repository.Connect(os.Getenv("DB_DSN"))
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level:     slog.LevelDebug,
		AddSource: true,
	}))

	slog.SetDefault(logger)

	r := gin.Default()
	idx.RegisterRoutes(r)

	r.Run()
}
