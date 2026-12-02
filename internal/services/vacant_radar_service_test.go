package services_test

import (
	"context"
	"railcompanion/internal/repositories"
	"railcompanion/internal/services"
	"testing"
	"time"
)

func TestVacantRadarService(t *testing.T) {
	connStr := "postgres://postgres:postgres@localhost:5432/railcompanion?sslmode=disable"
	db, err := repositories.InitDB(connStr)
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	upgradeRepo := repositories.NewUpgradeRepository(db)
	berthRepo := repositories.NewBerthRepository(db)
	svc := services.NewVacantRadarService(upgradeRepo, berthRepo, db)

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

	// 1. Test ScanVacancies for Priya Singh upgrading from Sleeper to 3A
	result, err := svc.ScanVacancies(ctx, "8291038472", "3A")
	if err != nil {
		t.Fatalf("ScanVacancies failed: %v", err)
	}

	if result.TotalVacancies == 0 {
		t.Fatal("Expected vacant 3A berths, got 0")
	}

	t.Logf("Passenger %s (in %s Berth %d %s) scanned %d vacant berths in %s",
		result.PassengerName, result.CurrentCoach, result.CurrentBerth, result.CurrentClass,
		result.TotalVacancies, result.TargetClass,
	)
	t.Logf("Remaining Distance: %d km (%s -> %s), Calculated Upgrade Fare: ₹%d",
		result.RemainingDistanceKM, result.FromStationCode, result.ToStationCode,
		result.Options[0].UpgradeFare,
	)

	// 2. Test ConfirmUpgrade with 1-Click EFT Generation
	targetBerth := result.Options[10] // Pick a vacant berth
	t.Logf("Selected Vacant Option: Coach %s, Berth %d (%s) - ID: %d",
		targetBerth.CoachNumber, targetBerth.BerthNumber, targetBerth.BerthType, targetBerth.BerthID,
	)

	boardingPass, err := svc.ConfirmUpgrade(ctx, "8291038472", targetBerth.BerthID)
	if err != nil {
		t.Fatalf("ConfirmUpgrade failed: %v", err)
	}

	if boardingPass.NewCoach != targetBerth.CoachNumber {
		t.Fatalf("Expected new coach %s, got %s", targetBerth.CoachNumber, boardingPass.NewCoach)
	}
	if boardingPass.NewBerth != targetBerth.BerthNumber {
		t.Fatalf("Expected new berth %d, got %d", targetBerth.BerthNumber, boardingPass.NewBerth)
	}
	if boardingPass.EFTReceiptNumber == "" {
		t.Fatal("Expected official EFT receipt number, got empty")
	}

	t.Logf("🎉 UPGRADE CONFIRMED: Passenger %s moved from %s-%d to %s-%d (%s)!",
		boardingPass.PassengerName, boardingPass.OldCoach, boardingPass.OldBerth,
		boardingPass.NewCoach, boardingPass.NewBerth, boardingPass.NewCoachClass,
	)
	t.Logf("Official Digital EFT Receipt: %s, Total Difference Paid: ₹%d",
		boardingPass.EFTReceiptNumber, boardingPass.UpgradeFarePaid,
	)
}
