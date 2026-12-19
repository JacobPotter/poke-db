// Package models are the DB and data structures for the application
package models

import (
	"fmt"
	"io"
	"log"
	"os"
	"time"

	_ "ariga.io/atlas-provider-gorm/gormschema"
	"github.com/joho/godotenv"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/plugin/opentelemetry/tracing"
)

// --- Wiring: database connection ---

var DB *gorm.DB

// ConnectDatabase establishes a connection to the database and performs necessary migrations.
// It initializes the `DB` variable with the connected database.
// If an error occurs during the connection or migration, a fatal log is generated.
func ConnectDatabase() {
	for _, envPath := range []string{".env", "../.env", "../../.env"} {
		if err := godotenv.Load(envPath); err == nil {
			break
		}
	}

	port := os.Getenv("DB_PORT")
	if port == "" {
		port = "5432"
	}

	dsn := fmt.Sprintf(
		"host=%s user=%s password=%s dbname=%s port=%s sslmode=disable TimeZone=UTC",
		os.Getenv("DB_HOST"),
		os.Getenv("DB_USER"),
		os.Getenv("DB_PASSWORD"),
		os.Getenv("DB_NAME"),
		port,
	)
	database, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: queryLogger(os.Stdout)})

	if err != nil {
		log.Fatalf("failed to connect database: %v", err.Error())
	}
	// A client span per query, under the caller's span when the query uses
	// db.WithContext. Metrics stay with Prometheus, so only traces are on.
	if err := database.Use(queryTracing()); err != nil {
		log.Fatalf("failed to enable database tracing: %v", err.Error())
	}

	if err = MigrateCore(database); err != nil {
		log.Fatalf("Failed to migrate database: %v", err.Error())
	}

	DB = database
}

// queryLogger logs failed and slow queries with placeholders instead of their
// values, which include email addresses and password hashes. A missing row is
// an ordinary result here, not an error to log.
func queryLogger(w io.Writer) logger.Interface {
	return logger.New(log.New(w, "\r\n", log.LstdFlags), logger.Config{
		SlowThreshold:             200 * time.Millisecond,
		LogLevel:                  logger.Warn,
		IgnoreRecordNotFoundError: true,
		ParameterizedQueries:      true,
	})
}

// queryTracing traces queries, also without their values.
func queryTracing() gorm.Plugin {
	return tracing.NewPlugin(tracing.WithoutMetrics(), tracing.WithoutQueryVariables(),
		tracing.WithDBSystem("postgresql"))
}

func coreModels() []any {
	return []any{
		&PokemonSpecies{},
		&Pokemon{},
		&PokemonAbility{},
		&MoveType{},
		&Item{},
		&Move{},
		&Location{},
		&Region{},
		&EvolutionTrigger{},
		&Subscriber{},
		&NewsletterIssue{},
		&NewsletterDelivery{},
		&User{},
		&Session{},
		&Identity{},
	}
}

// --- Logic: migrations under an advisory lock ---

// migrationLockKey identifies the Postgres advisory lock that serializes
// schema migrations ("pokedb" in ASCII).
const migrationLockKey int64 = 0x706f6b656462

// MigrateCore creates or updates the core tables the API needs.
// It is safe to run concurrently with other migrations (see withMigrationLock).
func MigrateCore(db *gorm.DB) error {
	return withMigrationLock(db, func(conn *gorm.DB) error {
		return conn.AutoMigrate(coreModels()...)
	})
}

// MigrateAll creates or updates all tables, including the evolution tables
// populated by the refresh job.
// Requires PostgreSQL 15+ (EvolutionDetails uses a NULLS NOT DISTINCT unique index).
// It is safe to run concurrently with other migrations (see withMigrationLock).
func MigrateAll(db *gorm.DB) error {
	return withMigrationLock(db, func(conn *gorm.DB) error {
		return conn.AutoMigrate(append(coreModels(),
			&EvolutionChain{},
			&EvolutionChainLink{},
			&EvolutionDetails{},
		)...)
	})
}

// withMigrationLock runs fn while holding a session-level Postgres advisory
// lock, so processes migrating the same database (the API, API replicas,
// refresh-db) take turns instead of racing. Concurrent CREATE TABLEs on a fresh
// database otherwise fail with duplicate key errors on pg_type/pg_class.
// The lock and fn share one pinned connection; Postgres releases the lock if
// that connection drops.
func withMigrationLock(db *gorm.DB, fn func(conn *gorm.DB) error) error {
	return db.Connection(func(conn *gorm.DB) error {
		if err := conn.Exec("SELECT pg_advisory_lock(?)", migrationLockKey).Error; err != nil {
			return fmt.Errorf("acquiring migration lock: %w", err)
		}
		defer func() {
			if err := conn.Exec("SELECT pg_advisory_unlock(?)", migrationLockKey).Error; err != nil {
				log.Printf("releasing migration lock: %v", err)
			}
		}()
		return fn(conn)
	})
}
