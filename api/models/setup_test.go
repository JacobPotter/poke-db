package models_test

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/JacobPotter/poke-db/api/models"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// freshDatabase creates an empty database next to DB_NAME and returns a DSN
// for it. It is dropped when the test ends.
func freshDatabase(t *testing.T) string {
	t.Helper()
	models.ConnectDatabase()
	name := os.Getenv("DB_NAME") + "_migrate_race"
	quoted := `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
	require.NoError(t, models.DB.Exec("DROP DATABASE IF EXISTS "+quoted+" WITH (FORCE)").Error)
	require.NoError(t, models.DB.Exec("CREATE DATABASE "+quoted).Error)
	t.Cleanup(func() {
		_ = models.DB.Exec("DROP DATABASE IF EXISTS " + quoted + " WITH (FORCE)").Error
	})

	port := os.Getenv("DB_PORT")
	if port == "" {
		port = "5432"
	}
	return fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=disable TimeZone=UTC",
		os.Getenv("DB_HOST"), os.Getenv("DB_USER"), os.Getenv("DB_PASSWORD"), name, port)
}

// TestConcurrentMigrations reproduces a fresh environment where the API and
// refresh-db migrate an empty database at the same time. Without a migration
// lock, concurrent CREATE TABLEs fail with "duplicate key value violates
// unique constraint pg_type_typname_nsp_index".
func TestConcurrentMigrations(t *testing.T) {
	if os.Getenv("DB_HOST") == "" {
		t.Skip("DB_HOST not set; skipping database integration test")
	}
	dsn := freshDatabase(t)

	const migrators = 6
	dbs := make([]*gorm.DB, migrators)
	for i := range migrators {
		db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
		require.NoError(t, err)
		dbs[i] = db
		t.Cleanup(func() {
			if sqlDB, err := db.DB(); err == nil {
				_ = sqlDB.Close()
			}
		})
	}

	start := make(chan struct{})
	errs := make([]error, migrators)
	var wg sync.WaitGroup
	for i, db := range dbs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			// Mix both entry points, like the API (core) and refresh-db (all).
			if i%2 == 0 {
				errs[i] = models.MigrateCore(db)
			} else {
				errs[i] = models.MigrateAll(db)
			}
		}()
	}
	close(start)
	wg.Wait()

	for i, err := range errs {
		require.NoError(t, err, "migrator %d", i)
	}
	require.True(t, dbs[0].Migrator().HasTable(&models.EvolutionDetails{}))
}
