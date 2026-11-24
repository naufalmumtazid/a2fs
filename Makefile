export PKG_CONFIG_PATH := $(CURDIR)/pkgconfig:$(PKG_CONFIG_PATH)

.PHONY: build build-desktop run-web run-desktop run test migrate rollback refresh migration delete-migration

# SQL migrations use golang-migrate and DB_DSN from .env
migrate:
	go run ./cmd/migrate migrate

# Roll back the latest SQL migration
rollback:
	go run ./cmd/migrate rollback

# Drop all database objects and reapply SQL migrations
refresh:
	go run ./cmd/migrate refresh

# Add paired explicit SQL migration files: make migration name=add_example_column
migration:
	go run ./cmd/migrate add $(name)

# Delete paired SQL migration files: make delete-migration name=20261121000000_add_example_column
delete-migration:
	go run ./cmd/migrate delete $(name)

# Membangun file binary utama
build:
	go build -o bin/main cmd/main.go

# Membangun file binary khusus untuk desktop
build-desktop:
	go build -o bin/desktop internal/ui/desktop/main.go

# Jalankan Next.js saja (di Terminal 1)
run-web:
	cd internal/ui/web && npm run dev

# Jalankan WebView Go saja (di Terminal 2)
run-desktop:
	go run internal/ui/desktop/main.go

# Jalankan aplikasi Go
run:
	go run cmd/main.go

test:
	go test -v ./...