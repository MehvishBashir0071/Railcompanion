package controllers

import (
	"encoding/json"
	"errors"
	"net/http"
	"railcompanion/internal/repositories"
	"railcompanion/internal/services"
	"strings"
	"time"
)

// RouteController handles HTTP requests for train stations and split routing
type RouteController struct {
	stationRepo       *repositories.StationRepository
	splitRouteService *services.SplitRouteService
}

func NewRouteController(stationRepo *repositories.StationRepository, splitRouteService *services.SplitRouteService) *RouteController {
	return &RouteController{
		stationRepo:       stationRepo,
		splitRouteService: splitRouteService,
	}
}

// jsonResponse is a clean helper to serialize data with proper JSON headers and HTTP status codes
func jsonResponse(w http.ResponseWriter, statusCode int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(data)
}

// GetStations handles GET /api/stations - returns all stations for search dropdowns
func (c *RouteController) GetStations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	stations, err := c.stationRepo.GetAll(r.Context())
	if err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "failed to load stations"})
		return
	}

	jsonResponse(w, http.StatusOK, stations)
}

// SearchSplitRoutes handles GET /api/routes/split?from=JAT&to=RNC&date=2026-11-28
func (c *RouteController) SearchSplitRoutes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	fromCode := strings.TrimSpace(r.URL.Query().Get("from"))
	toCode := strings.TrimSpace(r.URL.Query().Get("to"))
	dateStr := strings.TrimSpace(r.URL.Query().Get("date"))

	if fromCode == "" || toCode == "" {
		jsonResponse(w, http.StatusBadRequest, map[string]string{
			"error": "both 'from' and 'to' query parameters are required (e.g. ?from=JAT&to=RNC)",
		})
		return
	}

	// Default to today if date not specified
	if dateStr == "" {
		dateStr = time.Now().Format("2006-01-02")
	}

	resp, err := c.splitRouteService.FindRoutes(r.Context(), fromCode, toCode, dateStr)
	if err != nil {
		if errors.Is(err, repositories.ErrStationNotFound) {
			jsonResponse(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	jsonResponse(w, http.StatusOK, resp)
}
