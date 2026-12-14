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

func TestAssistController(t *testing.T) {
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

	assistanceRepo := repositories.NewAssistanceRepository(db)
	berthRepo := repositories.NewBerthRepository(db)
	pq := cache.NewPriorityQueue(rdb)

	assistService := services.NewCoachAssistService(assistanceRepo, berthRepo, pq)
	controller := controllers.NewAssistController(assistService, assistanceRepo)

	// 1. Test GET /api/assist/categories
	t.Run("GET /api/assist/categories", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/assist/categories", nil)
		w := httptest.NewRecorder()
		controller.GetCategories(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", w.Code)
		}

		var categories map[string]map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &categories); err != nil {
			t.Fatalf("Failed to parse JSON: %v", err)
		}
		if _, exists := categories["WOMEN_SAFETY_ALERT"]; !exists {
			t.Fatal("WOMEN_SAFETY_ALERT category missing from API response!")
		}
		t.Logf("Endpoint /api/assist/categories returned %d categories including WOMEN_SAFETY_ALERT", len(categories))
	})

	// 2. Test POST /api/assist/tickets (Invalid Category -> 400 Bad Request)
	t.Run("POST /api/assist/tickets (Invalid Category)", func(t *testing.T) {
		body := []byte(`{"pnr_number":"8291038472","category":"INVALID_CAT","description":"test"}`)
		req := httptest.NewRequest(http.MethodPost, "/api/assist/tickets", bytes.NewBuffer(body))
		w := httptest.NewRecorder()
		controller.CreateTicket(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("Expected status 400, got %d", w.Code)
		}
		t.Log("Edge case handled: Invalid category rejected with HTTP 400 Bad Request")
	})

	// 3. Test POST /api/assist/tickets (Valid Women Safety Alert) & Full Lifecycle
	t.Run("POST /api/assist/tickets (Valid Women Safety Alert & FSM)", func(t *testing.T) {
		body := []byte(`{
			"pnr_number": "8291038472",
			"category": "WOMEN_SAFETY_ALERT",
			"description": "Urgent: Unsafe situation in coach aisle"
		}`)
		req := httptest.NewRequest(http.MethodPost, "/api/assist/tickets", bytes.NewBuffer(body))
		w := httptest.NewRecorder()
		controller.CreateTicket(w, req)

		if w.Code != http.StatusCreated {
			t.Fatalf("Expected status 201, got %d: %s", w.Code, w.Body.String())
		}

		var createdTicket map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &createdTicket)
		ticketNum := createdTicket["ticket_number"].(string)
		t.Logf("Created Ticket: %s, Auto-assigned to: %s (%s)",
			ticketNum, createdTicket["assigned_staff_id"], createdTicket["assigned_staff_role"],
		)

		// 4. Test GET /api/assist/coach?coach=S1
		reqCoach := httptest.NewRequest(http.MethodGet, "/api/assist/coach?coach=S1", nil)
		wCoach := httptest.NewRecorder()
		controller.GetCoachTickets(wCoach, reqCoach)
		if wCoach.Code != http.StatusOK {
			t.Fatalf("Expected status 200 for coach queue, got %d", wCoach.Code)
		}
		t.Logf("Coach S1 Queue: %s", wCoach.Body.String())

		// 5. Test POST /api/assist/transition: ASSIGNED -> OPEN -> IN_PROGRESS
		bodyOpen := []byte(`{"ticket_number":"` + ticketNum + `","status":"OPEN","staff_id":"RPF_PATROL_1"}`)
		reqOpen := httptest.NewRequest(http.MethodPost, "/api/assist/transition", bytes.NewBuffer(bodyOpen))
		wOpen := httptest.NewRecorder()
		controller.TransitionStatus(wOpen, reqOpen)
		if wOpen.Code != http.StatusOK {
			t.Fatalf("Expected status 200 for OPEN, got %d: %s", wOpen.Code, wOpen.Body.String())
		}

		bodyProgress := []byte(`{"ticket_number":"` + ticketNum + `","status":"IN_PROGRESS","staff_id":"RPF_PATROL_1"}`)
		reqProg := httptest.NewRequest(http.MethodPost, "/api/assist/transition", bytes.NewBuffer(bodyProgress))
		wProg := httptest.NewRecorder()
		controller.TransitionStatus(wProg, reqProg)
		if wProg.Code != http.StatusOK {
			t.Fatalf("Expected status 200 for IN_PROGRESS, got %d: %s", wProg.Code, wProg.Body.String())
		}
		t.Logf("Ticket %s transitioned OPEN -> IN_PROGRESS by RPF officer", ticketNum)

		// 6. Test POST /api/assist/transition to RESOLVED
		bodyResolve := []byte(`{"ticket_number":"` + ticketNum + `","status":"RESOLVED","staff_id":"RPF_PATROL_1"}`)
		reqRes := httptest.NewRequest(http.MethodPost, "/api/assist/transition", bytes.NewBuffer(bodyResolve))
		wRes := httptest.NewRecorder()
		controller.TransitionStatus(wRes, reqRes)
		if wRes.Code != http.StatusOK {
			t.Fatalf("Expected status 200 for RESOLVED, got %d: %s", wRes.Code, wRes.Body.String())
		}
		t.Logf("Ticket %s successfully marked RESOLVED and closed!", ticketNum)
	})
}
