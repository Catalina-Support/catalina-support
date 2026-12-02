// Package database creates and configures the single connection to PostgreSQL.
package database

import (
	"context"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"catalina-support/backend/shared/config"
)

// SchemaReady checks the minimum table that startup needs. It does not keep a
// parallel version of the schema: migrations remain the only source of truth.
func SchemaReady(ctx context.Context, db *gorm.DB) (bool, error) {
	var ready bool
	err := db.WithContext(ctx).
		Raw("SELECT to_regclass('public.installation_settings') IS NOT NULL").
		Scan(&ready).Error
	return ready, err
}

// Connect opens the connection, configures it and checks that the database responds.
//
// The schema is NOT created here: the only path is backend/migrations (docs/architecture.md,
// section 7). That is why AutoMigrate is not used anywhere.
func Connect(cfg config.Config) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(cfg.DSN()), &gorm.Config{
		// GORM writes on its own, so it is limited to errors: application notices and
		// information go through go-logs.
		Logger: logger.Default.LogMode(logger.Error),
	})
	if err != nil {
		return nil, err
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}

	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(time.Hour)

	if err := sqlDB.Ping(); err != nil {
		return nil, err
	}

	return db, nil
}
