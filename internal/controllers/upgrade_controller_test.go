package controllers_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"railcompanion/internal/controllers"
	"railcompanion/internal/repositories"
	"railcompanion/internal/services"
	"testing"
)

func TestUpgradeController(t *testing.T) {
	connStr := "postgres://postgres:postgres@localhost:5432/railcompanion?sslmode=disable"
	db, err := repositories.InitDB(connStr)
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	upgradeRepo := repositories.NewUpgradeRepository(db)
	berthRepo := repositories.NewBerthRepository(db)
	radarService := services.NewVacantRadarService(upgradeRepo, berthRepo, db)
	controller := controllers.NewUpgradeController(radarService)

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

	// 1. Test GET /api/radar/vacancies (Valid Scan)
	var targetBerthID int
	t.Run("GET /api/radar/vacancies (Valid Scan)", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/radar/vacancies?pnr=8291038472&class=3A", nil)
		w := httptest.NewRecorder()
		controller.ScanVacancies(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d: %s", w.Code, w.Body.String())
		}

		var scanResult map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &scanResult)
		vacancies := scanResult["options"].([]any)
		if len(vacancies) == 0 {
			t.Fatal("Expected vacant berths, got 0")
		}

		firstOpt := vacancies[5].(map[string]any)
		targetBerthID = int(firstOpt["berth_id"].(float64))
		t.Logf("VacantRadar API Scan: Found %v vacancies! Target Berth ID: %d, Upgrade Fare: ₹%v",
			scanResult["total_vacancies"], targetBerthID, firstOpt["upgrade_fare"],
		)
	})

	// 2. Test POST /api/radar/upgrade (1-Click Atomic Upgrade)
	t.Run("POST /api/radar/upgrade (1-Click Upgrade)", func(t *testing.T) {
		payload := map[string]any{
			"pnr_number":      "8291038472",
			"target_berth_id": targetBerthID,
		}
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/api/radar/upgrade", bytes.NewBuffer(body))
		w := httptest.NewRecorder()
		controller.ConfirmUpgrade(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d: %s", w.Code, w.Body.String())
		}

		var pass map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &pass)
		if pass["eft_receipt_number"] == "" {
			t.Fatal("Expected official EFT receipt number in boarding pass!")
		}

		t.Logf("🎉 UPGRADE COMPLETED via REST API! Passenger: %v, New Coach: %v, New Berth: %v, EFT Receipt: %v, Total Paid: ₹%v",
			pass["passenger_name"], pass["new_coach"], pass["new_berth"], pass["eft_receipt_number"], pass["upgrade_fare_paid"],
		)
	})

	// 3. Test Missing PNR (400 Bad Request)
	t.Run("GET /api/radar/vacancies (Missing PNR)", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/radar/vacancies", nil)
		w := httptest.NewRecorder()
		controller.ScanVacancies(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("Expected status 400, got %d", w.Code)
		}
		t.Log("Edge case handled: Missing PNR was rejected with HTTP 400 Bad Request")
	})
}
