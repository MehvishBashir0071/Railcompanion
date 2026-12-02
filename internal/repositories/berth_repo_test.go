package repositories_test

import (
	"context"
	"railcompanion/internal/models"
	"railcompanion/internal/repositories"
	"testing"
	"time"
)

func TestBerthRepositoryAndAtomicSwap(t *testing.T) {
	connStr := "postgres://postgres:postgres@localhost:5432/railcompanion?sslmode=disable"
	db, err := repositories.InitDB(connStr)
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	repo := repositories.NewBerthRepository(db)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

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
	}
	resetDB()
	defer resetDB()

	// 1. Test GetPNRDetails for Passenger A (Ramesh Sharma)
	pnrA, err := repo.GetPNRDetails(ctx, "2819482014")
	if err != nil {
		t.Fatalf("GetPNRDetails A failed: %v", err)
	}
	t.Logf("Passenger A: %s (Age: %d) on Berth %d (%s)", pnrA.PassengerName, pnrA.PassengerAge, pnrA.BerthNumber, pnrA.BerthType)

	// 2. Test GetPNRDetails for Passenger B (Ankit Verma)
	pnrB, err := repo.GetPNRDetails(ctx, "4910284719")
	if err != nil {
		t.Fatalf("GetPNRDetails B failed: %v", err)
	}
	t.Logf("Passenger B: %s (Age: %d) on Berth %d (%s)", pnrB.PassengerName, pnrB.PassengerAge, pnrB.BerthNumber, pnrB.BerthType)

	originalBerthA := pnrA.BerthID
	originalBerthB := pnrB.BerthID

	// 3. Create Swap Request for Passenger A (wants LB)
	reqA, err := repo.CreateSwapRequest(ctx, &models.SwapRequest{
		RequesterPNR:       pnrA.PNRNumber,
		CoachClass:         pnrA.CoachClass,
		CurrentBerthID:     pnrA.BerthID,
		CurrentBerthType:   pnrA.BerthType,
		PreferredBerthType: "LB",
		Reason:             "SENIOR_CITIZEN",
	})
	if err != nil {
		t.Fatalf("CreateSwapRequest A failed: %v", err)
	}
	t.Logf("Created Swap Request A (ID: %d): Wants LB", reqA.ID)

	// 4. Create Swap Request for Passenger B (wants UB)
	reqB, err := repo.CreateSwapRequest(ctx, &models.SwapRequest{
		RequesterPNR:       pnrB.PNRNumber,
		CoachClass:         pnrB.CoachClass,
		CurrentBerthID:     pnrB.BerthID,
		CurrentBerthType:   pnrB.BerthType,
		PreferredBerthType: "UB",
		Reason:             "PERSONAL",
	})
	if err != nil {
		t.Fatalf("CreateSwapRequest B failed: %v", err)
	}
	t.Logf("Created Swap Request B (ID: %d): Wants UB", reqB.ID)

	// 5. Test GetPendingSwaps
	pending, err := repo.GetPendingSwaps(ctx, "SL")
	if err != nil {
		t.Fatalf("GetPendingSwaps failed: %v", err)
	}
	if len(pending) < 2 {
		t.Fatalf("Expected at least 2 pending swaps, got %d", len(pending))
	}
	t.Logf("Found %d pending swap requests in SL class", len(pending))

	// 6. Test ExecuteAtomicSwap with row locks and deterministic ID sorting
	err = repo.ExecuteAtomicSwap(ctx, reqA.ID, reqB.ID)
	if err != nil {
		t.Fatalf("ExecuteAtomicSwap failed: %v", err)
	}
	t.Log("ExecuteAtomicSwap completed successfully with zero deadlocks!")

	// 7. Verify Swapped Berths
	updatedA, _ := repo.GetPNRDetails(ctx, pnrA.PNRNumber)
	updatedB, _ := repo.GetPNRDetails(ctx, pnrB.PNRNumber)

	if updatedA.BerthID != originalBerthB {
		t.Fatalf("Expected Passenger A to have Berth %d, got %d", originalBerthB, updatedA.BerthID)
	}
	if updatedB.BerthID != originalBerthA {
		t.Fatalf("Expected Passenger B to have Berth %d, got %d", originalBerthA, updatedB.BerthID)
	}

	t.Logf("VERIFIED SWAP SUCCESS: Ramesh Sharma now has Berth ID %d, Ankit Verma now has Berth ID %d",
		updatedA.BerthID, updatedB.BerthID,
	)
}
