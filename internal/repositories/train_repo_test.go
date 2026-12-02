package repositories_test

import (
	"context"
	"railcompanion/internal/repositories"
	"testing"
	"time"
)

func TestTrainRepository(t *testing.T) {
	connStr := "postgres://postgres:postgres@localhost:5432/railcompanion?sslmode=disable"
	db, err := repositories.InitDB(connStr)
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	stationRepo := repositories.NewStationRepository(db)
	trainRepo := repositories.NewTrainRepository(db)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// 1. Get Station IDs for JAT (Jammu) and RNC (Ranchi)
	jat, err := stationRepo.GetStation(ctx, 0, "JAT")
	if err != nil {
		t.Fatalf("Failed to get JAT: %v", err)
	}
	rnc, err := stationRepo.GetStation(ctx, 0, "RNC")
	if err != nil {
		t.Fatalf("Failed to get RNC: %v", err)
	}

	// 2. Test FindDirectRoutes between Jammu and Ranchi
	directs, err := trainRepo.FindDirectRoutes(ctx, jat.ID, rnc.ID)
	if err != nil {
		t.Fatalf("FindDirectRoutes failed: %v", err)
	}
	if len(directs) == 0 {
		t.Fatalf("Expected at least 1 direct train between JAT and RNC, got 0")
	}

	train := directs[0]
	t.Logf("Found direct train: %s (%s) from stop %d (%s) to stop %d (%s), Distance: %d km",
		train.TrainName, train.TrainNumber,
		train.FromStationIdx, train.DepartureTime,
		train.ToStationIdx, train.ArrivalTime,
		train.DistanceKM,
	)

	if train.TrainNumber != "18102" {
		t.Fatalf("Expected train 18102, got %s", train.TrainNumber)
	}
	if train.FromStationIdx != 0 || train.ToStationIdx != 15 {
		t.Fatalf("Expected indices 0 and 15, got %d and %d", train.FromStationIdx, train.ToStationIdx)
	}
	if train.DistanceKM != 1886 {
		t.Fatalf("Expected distance 1886 km, got %d", train.DistanceKM)
	}

	// 3. Test GetAllRouteSegments
	allSegs, err := trainRepo.GetAllRouteSegments(ctx)
	if err != nil {
		t.Fatalf("GetAllRouteSegments failed: %v", err)
	}
	if len(allSegs) == 0 {
		t.Fatalf("Expected route segments across network, got 0")
	}
	t.Logf("Loaded %d total route segments for in-memory graph search", len(allSegs))
}
