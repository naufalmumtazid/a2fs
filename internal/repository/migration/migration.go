package migration

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	migrate "github.com/golang-migrate/migrate/v4"
	postgresDriver "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"gorm.io/gorm"
)

const migrationDir = "internal/repository/migration/sql"

func migrateInstance(db *gorm.DB) (*migrate.Migrate, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}

	driver, err := postgresDriver.WithInstance(sqlDB, &postgresDriver.Config{})
	if err != nil {
		return nil, err
	}

	absoluteDir, err := filepath.Abs(migrationDir)
	if err != nil {
		return nil, err
	}
	return migrate.NewWithDatabaseInstance("file://"+filepath.ToSlash(absoluteDir), "postgres", driver)
}

// Migrate applies pending explicit SQL migrations.
func Migrate(db *gorm.DB) error {
	m, err := migrateInstance(db)
	if err != nil {
		return err
	}
	defer m.Close()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	return nil
}

// Rollback applies the latest down migration.
func Rollback(db *gorm.DB) error {
	m, err := migrateInstance(db)
	if err != nil {
		return err
	}
	defer m.Close()

	if err := m.Steps(-1); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	return nil
}

// Refresh drops all database objects managed by the PostgreSQL driver and reapplies migrations.
func Refresh(db *gorm.DB) error {
	m, err := migrateInstance(db)
	if err != nil {
		return err
	}

	if err := m.Drop(); err != nil {
		m.Close()
		return err
	}
	m.Close()

	return Migrate(db)
}

// Add creates paired up/down SQL migration files.
func Add(name string) (string, error) {
	name = normalizeMigrationName(name)
	if name == "" {
		return "", errors.New("migration name is required")
	}
	if err := os.MkdirAll(migrationDir, 0o755); err != nil {
		return "", err
	}

	version := time.Now().UTC().Format("20060102150405")
	base := version + "_" + name
	upFile := filepath.Join(migrationDir, base+".up.sql")
	downFile := filepath.Join(migrationDir, base+".down.sql")
	if _, err := os.Stat(upFile); err == nil {
		return "", fmt.Errorf("migration already exists: %s", base)
	}

	if err := os.WriteFile(upFile, []byte("-- Write the forward SQL migration here.\n"), 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(downFile, []byte("-- Write the rollback SQL here.\n"), 0o644); err != nil {
		return "", err
	}
	return base, nil
}

// Delete removes migration files matching an exact timestamped name or name suffix.
func Delete(name string) error {
	name = normalizeMigrationName(name)
	if name == "" {
		return errors.New("migration name is required")
	}

	matches := make(map[string]struct{})
	for _, suffix := range []string{".up.sql", ".down.sql"} {
		pattern := filepath.Join(migrationDir, "*"+name+"*"+suffix)
		files, err := filepath.Glob(pattern)
		if err != nil {
			return err
		}
		for _, file := range files {
			matches[file] = struct{}{}
		}
	}
	if len(matches) == 0 {
		return fmt.Errorf("migration not found: %s", name)
	}
	for file := range matches {
		if err := os.Remove(file); err != nil {
			return err
		}
	}
	return nil
}

func normalizeMigrationName(name string) string {
	name = strings.TrimSpace(name)
	name = regexp.MustCompile(`[^a-zA-Z0-9_-]+`).ReplaceAllString(name, "_")
	return strings.Trim(name, "-_ ")
}
