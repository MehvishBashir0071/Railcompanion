package repositories_test

import (
	"railcompanion/internal/repositories"
	"testing"
)

func TestInitDB(t *testing.T) {
	connStr := "postgres://postgres:postgres@localhost:5432/railcompanion?sslmode=disable"
	db, err := repositories.InitDB(connStr)
	if err != nil {
		t.Fatalf("Failed to connect to PostgreSQL container: %v", err)
	}
	defer db.Close()
	t.Log("Successfully connected to PostgreSQL connection pool!")
}
