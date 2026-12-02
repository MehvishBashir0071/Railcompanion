package controllers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"railcompanion/internal/cache"
	"railcompanion/internal/controllers"
	"railcompanion/internal/repositories"
	"railcompanion/internal/services"
	"testing"
)

func TestSwapController(t *testing.T) {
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
		_ = rdb.FlushDB(context.Background()).Err()
	}
	resetDB()
	defer resetDB()

	berthRepo := repositories.NewBerthRepository(db)
	swapService := services.NewBerthSwapService(berthRepo, rdb)
	controller := controllers.NewSwapController(swapService, berthRepo)

	// 1. Test GET /api/swaps/reasons
	t.Run("GET /api/swaps/reasons", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/swaps/reasons", nil)
		w := httptest.NewRecorder()
		controller.GetReasons(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", w.Code)
		}
		var reasons map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &reasons); err != nil {
			t.Fatalf("Failed to parse reasons JSON: %v", err)
		}
		if len(reasons) < 5 {
			t.Fatalf("Expected at least 5 polite reasons, got %d", len(reasons))
		}
		t.Logf("Endpoint /api/swaps/reasons returned %d polite options", len(reasons))
	})

	// 2. Test POST /api/swaps/request (Invalid Reason) -> 400 Bad Request
	t.Run("POST /api/swaps/request (Invalid Reason)", func(t *testing.T) {
		body := []byte(`{"requester_pnr":"2819482014","preferred_berth_type":"LB","reason":"rude_custom_reason"}`)
		req := httptest.NewRequest(http.MethodPost, "/api/swaps/request", bytes.NewBuffer(body))
		w := httptest.NewRecorder()
		controller.RequestSwap(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("Expected status 400, got %d", w.Code)
		}
		t.Log("Edge case handled: Unapproved rude reason was rejected with HTTP 400")
	})

	// 3. Test Full Match & Handshake OTP Confirmation Flow
	t.Run("POST /api/swaps/request (Valid Match & Confirm)", func(t *testing.T) {
		// Passenger A
		bodyA := []byte(`{"requester_pnr":"2819482014","preferred_berth_type":"LB","reason":"SENIOR_CITIZEN_CARE"}`)
		reqA := httptest.NewRequest(http.MethodPost, "/api/swaps/request", bytes.NewBuffer(bodyA))
		wA := httptest.NewRecorder()
		controller.RequestSwap(wA, reqA)
		if wA.Code != http.StatusCreated {
			t.Fatalf("Expected status 201 for Passenger A, got %d: %s", wA.Code, wA.Body.String())
		}

		// Passenger B
		bodyB := []byte(`{"requester_pnr":"4910284719","preferred_berth_type":"UB","reason":"PEACEFUL_SLEEP"}`)
		reqB := httptest.NewRequest(http.MethodPost, "/api/swaps/request", bytes.NewBuffer(bodyB))
		wB := httptest.NewRecorder()
		controller.RequestSwap(wB, reqB)
		if wB.Code != http.StatusCreated {
			t.Fatalf("Expected status 201 for Passenger B, got %d: %s", wB.Code, wB.Body.String())
		}

		var respB map[string]any
		_ = json.Unmarshal(wB.Body.Bytes(), &respB)
		if respB["match"] == nil {
			t.Fatal("Expected match to be found for Passenger B, got nil")
		}

		sharedOTP := respB["handshake_otp"].(string)
		matchObj := respB["match"].(map[string]any)
		holdKey := matchObj["hold_key"].(string)
		requests := matchObj["requests"].([]any)
		swapIDA := int(requests[0].(map[string]any)["id"].(float64))
		swapIDB := int(requests[1].(map[string]any)["id"].(float64))

		t.Logf("Matched Swap! HoldKey: %s, Shared Handshake OTP: %s", holdKey, sharedOTP)

		// Test Wrong OTP -> 401 Unauthorized
		confirmBad := map[string]any{
			"swap_id_a": swapIDA,
			"swap_id_b": swapIDB,
			"hold_key":  holdKey,
			"otp":       "000000",
		}
		badPayload, _ := json.Marshal(confirmBad)
		reqBad := httptest.NewRequest(http.MethodPost, "/api/swaps/confirm", bytes.NewBuffer(badPayload))
		wBad := httptest.NewRecorder()
		controller.ConfirmSwap(wBad, reqBad)
		if wBad.Code != http.StatusUnauthorized {
			t.Fatalf("Expected status 401 for bad OTP, got %d", wBad.Code)
		}
		t.Log("Edge case handled: Wrong OTP was rejected with HTTP 401 Unauthorized")

		// Confirm with Correct Shared OTP -> 200 OK
		confirmGood := map[string]any{
			"swap_id_a": swapIDA,
			"swap_id_b": swapIDB,
			"hold_key":  holdKey,
			"otp":       sharedOTP,
		}
		goodPayload, _ := json.Marshal(confirmGood)
		reqGood := httptest.NewRequest(http.MethodPost, "/api/swaps/confirm", bytes.NewBuffer(goodPayload))
		wGood := httptest.NewRecorder()
		controller.ConfirmSwap(wGood, reqGood)
		if wGood.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d: %s", wGood.Code, wGood.Body.String())
		}
		t.Log("Verified: Valid Shared Handshake OTP completed the atomic swap successfully!")
	})
}
