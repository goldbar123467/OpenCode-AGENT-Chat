package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	_ "modernc.org/sqlite"
)

var (
	globalDB *sql.DB
	dbMu     sync.RWMutex
)

// Config holds database configuration
type Config struct {
	Path string
}

// Open opens a SQLite database connection with WAL mode
func Open(cfg Config) (*sql.DB, error) {
	// Ensure directory exists
	dir := filepath.Dir(cfg.Path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("creating db directory: %w", err)
	}

	// Open with WAL mode pragmas in connection string
	dsn := fmt.Sprintf("file:%s?_journal_mode=WAL&_synchronous=NORMAL&_busy_timeout=30000&_foreign_keys=ON", cfg.Path)

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}

	// Set connection pool settings
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)

	// Verify connection and apply pragmas
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("pinging database: %w", err)
	}

	// Apply additional pragmas
	pragmas := []string{
		"PRAGMA cache_size = -64000", // 64MB cache
		"PRAGMA temp_store = MEMORY",
	}
	for _, pragma := range pragmas {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("setting pragma %q: %w", pragma, err)
		}
	}

	return db, nil
}

// Init initializes the global database connection
func Init(cfg Config) error {
	dbMu.Lock()
	defer dbMu.Unlock()

	if globalDB != nil {
		return nil // Already initialized
	}

	db, err := Open(cfg)
	if err != nil {
		return err
	}

	// Run migrations
	if err := Migrate(context.Background(), db); err != nil {
		db.Close()
		return fmt.Errorf("running migrations: %w", err)
	}

	globalDB = db
	return nil
}

// DB returns the global database connection
func DB() *sql.DB {
	dbMu.RLock()
	defer dbMu.RUnlock()
	return globalDB
}

// Close closes the global database connection
func Close() error {
	dbMu.Lock()
	defer dbMu.Unlock()

	if globalDB == nil {
		return nil
	}

	err := globalDB.Close()
	globalDB = nil
	return err
}

// Tx executes a function within a transaction with retry on lock
func Tx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	return RetryOnLock(ctx, func() error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}

		if err := fn(tx); err != nil {
			tx.Rollback()
			return err
		}

		return tx.Commit()
	})
}
