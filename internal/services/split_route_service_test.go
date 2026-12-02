package services_test

import (
	"context"
	"railcompanion/internal/repositories"
	"railcompanion/internal/services"
	"testing"
	"time"
)

func TestSplitRouteService(t *testing.T) {
	connStr := "postgres://postgres:postgres@localhost:5432/railcompanion?sslmode=disable"
	db, err := repositories.InitDB(connStr)
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	stationRepo := repositories.NewStationRepository(db)
	trainRepo := repositories.NewTrainRepository(db)
	svc := services.NewSplitRouteService(stationRepo, trainRepo, db)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// Search for routes from Jammu (JAT) to Ranchi (RNC) on 2026-11-28
	resp, err := svc.FindRoutes(ctx, "JAT", "RNC", "2026-11-28")
	if err != nil {
		t.Fatalf("FindRoutes failed: %v", err)
	}

	if resp.TotalFound == 0 {
		t.Fatalf("Expected at least 1 route option, got 0")
	}

	t.Logf("Found %d journey options between %s and %s for date %s",
		resp.TotalFound, resp.Origin.Name, resp.Destination.Name, resp.JourneyDate,
	)

	for i, opt := range resp.Options {
		t.Logf("Option %d [%s]: Total Duration = %d mins, Distance = %d km, Legs = %d",
			i+1, opt.Type, opt.TotalDurationMinutes, opt.TotalDistanceKM, len(opt.Legs),
		)
		for j, leg := range opt.Legs {
			t.Logf("  Leg %d: Train %s (%s) from %s (%s) to %s (%s) - Seats Available: %d [%s]",
				j+1, leg.TrainNumber, leg.TrainName,
				leg.FromStation.Code, leg.DepartureTime,
				leg.ToStation.Code, leg.ArrivalTime,
				leg.AvailableSeats, leg.Status,
			)
		}
	}
}
