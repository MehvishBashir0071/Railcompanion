package repositories_test

import (
	"context"
	"railcompanion/internal/repositories"
	"testing"
	"time"
)

func TestUpgradeRepository(t *testing.T) {
	connStr := "postgres://postgres:postgres@localhost:5432/railcompanion?sslmode=disable"
	db, err := repositories.InitDB(connStr)
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	repo := repositories.NewUpgradeRepository(db)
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

	// 1. Test GetCandidateBerthsByClass for 3A (Coach B1)
	candidates, err := repo.GetCandidateBerthsByClass(ctx, 1, "3A", "2026-11-28")
	if err != nil {
		t.Fatalf("GetCandidateBerthsByClass failed: %v", err)
	}
	if len(candidates) < 72 {
		t.Fatalf("Expected at least 72 berths in 3A coach, got %d", len(candidates))
	}
	t.Logf("Found %d berths in 3A coach B1 ready for vacancy scanning", len(candidates))

	// Pick target AC berth to upgrade into (first berth of Coach B1)
	targetACBerth := candidates[0] // e.g. Berth 1 in B1
	t.Logf("Target AC Berth: %s - Berth %d (%s) [ID: %d]",
		targetACBerth.CoachNumber, targetACBerth.BerthNumber, targetACBerth.BerthType, targetACBerth.BerthID,
	)

	// 2. Test ExecuteAtomicUpgrade
	// Upgrading Ankit Verma (PNR 4910284719) from Sleeper to 3A for station stops 3 to 7
	upgradedPNR, err := repo.ExecuteAtomicUpgrade(ctx, "4910284719", targetACBerth.BerthID, 3, 7, "2026-11-28")
	if err != nil {
		t.Fatalf("ExecuteAtomicUpgrade failed: %v", err)
	}

	if upgradedPNR.CoachNumber != targetACBerth.CoachNumber {
		t.Fatalf("Expected coach %s, got %s", targetACBerth.CoachNumber, upgradedPNR.CoachNumber)
	}
	if upgradedPNR.BerthID != targetACBerth.BerthID {
		t.Fatalf("Expected berth ID %d, got %d", targetACBerth.BerthID, upgradedPNR.BerthID)
	}
	if upgradedPNR.CurrentStatus != "UPGRADED" {
		t.Fatalf("Expected status UPGRADED, got %s", upgradedPNR.CurrentStatus)
	}

	t.Logf("VERIFIED UPGRADE SUCCESS: Passenger %s upgraded to %s Berth %d (%s)! Status: %s",
		upgradedPNR.PassengerName, upgradedPNR.CoachNumber, upgradedPNR.BerthNumber,
		upgradedPNR.BerthType, upgradedPNR.CurrentStatus,
	)
}
