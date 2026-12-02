package services_test

import (
	"context"
	"errors"
	"railcompanion/internal/cache"
	"railcompanion/internal/models"
	"railcompanion/internal/repositories"
	"railcompanion/internal/services"
	"testing"
)

func TestBerthSwapService(t *testing.T) {
	connStr := "postgres://postgres:postgres@localhost:5432/railcompanion?sslmode=disable"
	db, err := repositories.InitDB(connStr)
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	rdb, err := cache.InitRedis("localhost:6379")
	if err != nil {
		t.Fatalf("Failed to connect to Redis: %v", err)
	}
	defer rdb.Close()

	ctx := context.Background()
	resetDB := func() {
		_, _ = db.Exec(`
			UPDATE pnr_sessions SET coach_id = 1, berth_id = 3, current_status = 'CONFIRMED' WHERE pnr_number = '2819482014';
			UPDATE pnr_sessions SET coach_id = 1, berth_id = 1, current_status = 'CONFIRMED' WHERE pnr_number = '4910284719';
			UPDATE pnr_sessions SET coach_id = 1, berth_id = 2, current_status = 'CONFIRMED' WHERE pnr_number = '8291038472';
			DELETE FROM swap_requests;
			DELETE FROM service_tickets;
			DELETE FROM berth_allocations;
			INSERT INTO berth_allocations (berth_id, journey_date, occupancy_mask) VALUES 
			(3, '2026-11-28', 32767),
			(1, '2026-11-28', 120),
			(2, '2026-11-28', 992)
			ON CONFLICT (berth_id, journey_date) DO UPDATE SET occupancy_mask = EXCLUDED.occupancy_mask;
		`)
		_ = rdb.FlushDB(ctx).Err()
	}
	resetDB()
	defer resetDB()

	berthRepo := repositories.NewBerthRepository(db)
	svc := services.NewBerthSwapService(berthRepo, rdb)

	// 1. Test 2-Way Bilateral Match with Shared Handshake OTP
	t.Run("2-Way Bilateral Match with Shared OTP", func(t *testing.T) {
		reqA := &models.SwapRequest{
			RequesterPNR:       "2819482014",
			PreferredBerthType: "LB",
			Reason:             "SENIOR_CITIZEN_CARE",
		}
		savedA, _, _, err := svc.RequestSwap(ctx, reqA)
		if err != nil {
			t.Fatalf("RequestSwap A failed: %v", err)
		}
		t.Logf("Passenger A (Ramesh, has %s) submitted request for LB (ID: %d)", savedA.CurrentBerthType, savedA.ID)

		reqB := &models.SwapRequest{
			RequesterPNR:       "4910284719",
			PreferredBerthType: "UB",
			Reason:             "PEACEFUL_SLEEP",
		}
		savedB, match, sharedOTP, err := svc.RequestSwap(ctx, reqB)
		if err != nil {
			t.Fatalf("RequestSwap B failed: %v", err)
		}
		t.Logf("Passenger B (Ankit, has %s) submitted request for UB (ID: %d)", savedB.CurrentBerthType, savedB.ID)

		if match == nil {
			t.Fatal("Expected instant 2-way bilateral match, got nil")
		}
		if match.Type != "BILATERAL_2_WAY" {
			t.Fatalf("Expected BILATERAL_2_WAY, got %s", match.Type)
		}
		t.Logf("Generated Shared Handshake OTP: %s for HoldKey: %s", sharedOTP, match.HoldKey)

		// Test Invalid OTP rejection
		err = svc.ConfirmBilateralSwap(ctx, match.Requests[0].ID, match.Requests[1].ID, match.HoldKey, "999999")
		if !errors.Is(err, services.ErrInvalidOTP) {
			t.Fatalf("Expected ErrInvalidOTP, got %v", err)
		}
		t.Log("Edge case verified: Wrong OTP '999999' was rejected with ErrInvalidOTP")

		// Confirm with valid shared OTP
		err = svc.ConfirmBilateralSwap(ctx, match.Requests[0].ID, match.Requests[1].ID, match.HoldKey, sharedOTP)
		if err != nil {
			t.Fatalf("ConfirmBilateralSwap with valid OTP failed: %v", err)
		}
		t.Log("Confirmed 2-way swap with valid shared OTP and executed atomic database update!")
	})

	// 2. Test 3-Way Circular DFS Cycle Matching
	t.Run("3-Way Circular Cycle DFS Match", func(t *testing.T) {
		candA := models.SwapRequest{ID: 101, CurrentBerthType: "UB", PreferredBerthType: "LB", CoachClass: "SL"}
		candB := models.SwapRequest{ID: 102, CurrentBerthType: "LB", PreferredBerthType: "MB", CoachClass: "SL"}
		candC := models.SwapRequest{ID: 103, CurrentBerthType: "MB", PreferredBerthType: "UB", CoachClass: "SL"}

		candidates := []models.SwapRequest{candB, candC}
		match, sharedOTP, err := svc.FindMatchWithCandidates(ctx, &candA, candidates)
		if err != nil {
			t.Fatalf("FindMatchWithCandidates failed: %v", err)
		}

		if match.Type != "CIRCULAR_3_WAY" {
			t.Fatalf("Expected CIRCULAR_3_WAY, got %s", match.Type)
		}
		if len(match.Requests) != 3 {
			t.Fatalf("Expected 3 requests in circular cycle, got %d", len(match.Requests))
		}

		t.Logf("Discovered 3-Way Circular Cycle via DFS with Shared OTP %s: %d (%s->%s) -> %d (%s->%s) -> %d (%s->%s)",
			sharedOTP,
			match.Requests[0].ID, match.Requests[0].CurrentBerthType, match.Requests[0].PreferredBerthType,
			match.Requests[1].ID, match.Requests[1].CurrentBerthType, match.Requests[1].PreferredBerthType,
			match.Requests[2].ID, match.Requests[2].CurrentBerthType, match.Requests[2].PreferredBerthType,
		)
	})
}
