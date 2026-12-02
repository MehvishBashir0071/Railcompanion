package controllers_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"railcompanion/internal/controllers"
	"railcompanion/internal/repositories"
	"railcompanion/internal/services"
	"testing"
)

func TestRouteController(t *testing.T) {
	connStr := "postgres://postgres:postgres@localhost:5432/railcompanion?sslmode=disable"
	db, err := repositories.InitDB(connStr)
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	stationRepo := repositories.NewStationRepository(db)
	trainRepo := repositories.NewTrainRepository(db)
	splitService := services.NewSplitRouteService(stationRepo, trainRepo, db)
	controller := controllers.NewRouteController(stationRepo, splitService)

	// 1. Test GET /api/stations
	t.Run("GET /api/stations", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/stations", nil)
		w := httptest.NewRecorder()

		controller.GetStations(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", w.Code)
		}

		var stations []map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &stations); err != nil {
			t.Fatalf("Invalid JSON returned: %v", err)
		}
		if len(stations) < 16 {
			t.Fatalf("Expected at least 16 stations, got %d", len(stations))
		}
		t.Logf("Endpoint /api/stations returned %d stations successfully", len(stations))
	})

	// 2. Test GET /api/routes/split?from=JAT&to=RNC&date=2026-11-28
	t.Run("GET /api/routes/split (Valid)", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/routes/split?from=JAT&to=RNC&date=2026-11-28", nil)
		w := httptest.NewRecorder()

		controller.SearchSplitRoutes(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d: %s", w.Code, w.Body.String())
		}

		var result map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatalf("Failed to parse JSON response: %v", err)
		}
		t.Logf("Endpoint returned search result: found %v options", result["total_found"])
	})

	// 3. Test Missing Parameters (Should return 400 Bad Request)
	t.Run("GET /api/routes/split (Missing Params)", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/routes/split?from=JAT", nil)
		w := httptest.NewRecorder()

		controller.SearchSplitRoutes(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("Expected status 400, got %d", w.Code)
		}
		t.Log("Edge case handled: Missing parameters returned HTTP 400 Bad Request")
	})

	// 4. Test Nonexistent Station (Should return 404 Not Found)
	t.Run("GET /api/routes/split (Nonexistent Station)", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/routes/split?from=XYZ&to=RNC", nil)
		w := httptest.NewRecorder()

		controller.SearchSplitRoutes(w, req)

		if w.Code != http.StatusNotFound {
			t.Fatalf("Expected status 404, got %d", w.Code)
		}
		t.Log("Edge case handled: Nonexistent station returned HTTP 404 Not Found")
	})
}
