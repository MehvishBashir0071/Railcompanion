package repositories_test

import (
	"context"
	"errors"
	"railcompanion/internal/repositories"
	"testing"
	"time"
)

func TestStationRepository(t *testing.T) {
	connStr := "postgres://postgres:postgres@localhost:5432/railcompanion?sslmode=disable"
	db, err := repositories.InitDB(connStr)
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	repo := repositories.NewStationRepository(db)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// 1. Test GetAll
	stations, err := repo.GetAll(ctx)
	if err != nil {
		t.Fatalf("GetAll failed: %v", err)
	}
	if len(stations) < 16 {
		t.Fatalf("Expected at least 16 stations, got %d", len(stations))
	}
	t.Logf("GetAll returned %d stations successfully", len(stations))

	// 2. Test GetStation by Code (case-insensitive & trimmed)
	jat, err := repo.GetStation(ctx, 0, "  jat  ")
	if err != nil {
		t.Fatalf("GetStation by code failed: %v", err)
	}
	if jat.Code != "JAT" || jat.Name != "Jammu Tawi" {
		t.Fatalf("Expected 'Jammu Tawi' (JAT), got '%s' (%s)", jat.Name, jat.Code)
	}
	t.Logf("Found station: %s (%s)", jat.Name, jat.Code)

	// 3. Test GetStation by ID
	byID, err := repo.GetStation(ctx, jat.ID, "")
	if err != nil {
		t.Fatalf("GetStation by ID failed: %v", err)
	}
	if byID.Code != "JAT" {
		t.Fatalf("Expected JAT, got %s", byID.Code)
	}

	// 4. Test Not Found
	_, err = repo.GetStation(ctx, 0, "NONEXISTENT")
	if !errors.Is(err, repositories.ErrStationNotFound) {
		t.Fatalf("Expected ErrStationNotFound, got %v", err)
	}
	t.Log("Edge case handled: Non-existent station returned ErrStationNotFound")
}
