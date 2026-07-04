package db

import (
	"fmt"
	"log"
	"time"

	"github.com/h2os/onesystem/pkg/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Config holds database configuration
type Config struct {
	Host     string
	Port     int
	User     string
	Password string
	DBName   string
	SSLMode  string
}

var DB *gorm.DB

// InitDB initializes the database connection
func InitDB(config Config) error {
	dsn := fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		config.Host,
		config.Port,
		config.User,
		config.Password,
		config.DBName,
		config.SSLMode,
	)

	var err error
	DB, err = gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Info),
		NowFunc: func() time.Time {
			return time.Now().UTC()
		},
	})

	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}

	sqlDB, err := DB.DB()
	if err != nil {
		return fmt.Errorf("failed to get database instance: %w", err)
	}

	// Set connection pool settings
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(100)
	sqlDB.SetConnMaxLifetime(time.Hour)

	log.Println("Database connection established successfully")
	return nil
}

// AutoMigrate runs database migrations
func AutoMigrate() error {
	if err := DB.AutoMigrate(&models.Resource{}, &models.Namespace{}, &models.NamespaceMember{}, &models.SSHSession{}, &models.AuditLog{}); err != nil {
		// If tables already exist, treat permission errors as non-fatal
		if DB.Migrator().HasTable(&models.Resource{}) {
			log.Printf("Warning: AutoMigrate error (tables exist, continuing): %v", err)
		} else {
			return fmt.Errorf("failed to migrate database: %w", err)
		}
	}

	// Create GIN indexes for JSONB fields
	if err := createGINIndexes(); err != nil {
		return fmt.Errorf("failed to create GIN indexes: %w", err)
	}

	log.Println("Database migration completed successfully")
	return nil
}

// createGINIndexes creates GIN indexes for JSONB columns
func createGINIndexes() error {
	indexes := []string{
		"CREATE INDEX IF NOT EXISTS idx_resources_metadata_gin ON resources USING gin (metadata);",
		"CREATE INDEX IF NOT EXISTS idx_resources_spec_gin ON resources USING gin (spec);",
		"CREATE INDEX IF NOT EXISTS idx_resources_metadata_name ON resources ((metadata->>'name'));",
		"CREATE INDEX IF NOT EXISTS idx_resources_metadata_owner ON resources ((metadata->>'owner'));",
		"CREATE INDEX IF NOT EXISTS idx_resources_metadata_namespace ON resources ((COALESCE(metadata->>'namespace', 'default')));",
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_resources_kind_name_namespace ON resources (LOWER(kind), (metadata->>'name'), (COALESCE(metadata->>'namespace', 'default')));",
	}

	for _, idx := range indexes {
		if err := DB.Exec(idx).Error; err != nil {
			return err
		}
	}

	return nil
}

// Close closes the database connection
func Close() error {
	sqlDB, err := DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}
