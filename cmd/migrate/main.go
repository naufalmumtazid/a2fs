package main

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/joho/godotenv"
	"github.com/naufalmumtazid/a2fs/internal/repository"
	"github.com/naufalmumtazid/a2fs/internal/repository/migration"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]
	if command == "add" {
		if len(os.Args) < 3 {
			slog.Error("Migration name is required")
			os.Exit(1)
		}
		name, err := migration.Add(os.Args[2])
		if err != nil {
			slog.Error("Failed to add migration", "error", err)
			os.Exit(1)
		}
		fmt.Printf("Created migration: %s\n", name)
		return
	}
	if command == "delete" {
		if len(os.Args) < 3 {
			slog.Error("Migration name is required")
			os.Exit(1)
		}
		if err := migration.Delete(os.Args[2]); err != nil {
			slog.Error("Failed to delete migration", "error", err)
			os.Exit(1)
		}
		fmt.Printf("Deleted migration: %s\n", os.Args[2])
		return
	}

	_ = godotenv.Load()
	db, err := repository.Connect(os.Getenv("DB_DSN"))
	if err != nil {
		os.Exit(1)
	}

	switch command {
	case "migrate":
		err = migration.Migrate(db)
	case "rollback":
		err = migration.Rollback(db)
	case "refresh":
		err = migration.Refresh(db)
	default:
		printUsage()
		os.Exit(1)
	}
	if err != nil {
		slog.Error("Migration failed", "error", err)
		os.Exit(1)
	}
	fmt.Printf("Migration command completed: %s\n", command)
}

func printUsage() {
	fmt.Println("Usage: go run ./cmd/migrate <migrate|rollback|refresh|add|delete> [name]")
}
