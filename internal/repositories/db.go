package repositories

import (
	"database/sql"
	"time"

	_ "github.com/lib/pq"
)

// InitDB initializes and validates the PostgreSQL connection pool
func InitDB(dataSourceName string) (*sql.DB, error) {
	db, err := sql.Open("postgres", dataSourceName)
	if err != nil {
		return nil, err
	}

	// Configure Connection Pool
	db.SetMaxOpenConns(25)                 // Maximum active connections in the pool
	db.SetMaxIdleConns(10)                 // Pre-warmed idle connections kept alive
	db.SetConnMaxLifetime(5 * time.Minute) // Maximum age of a connection before renewal

	// Validate connectivity with live database
	if err := db.Ping(); err != nil {
		return nil, err
	}

	return db, nil
}
