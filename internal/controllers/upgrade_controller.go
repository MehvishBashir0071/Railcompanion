package controllers

import (
	"encoding/json"
	"errors"
	"net/http"
	"railcompanion/internal/repositories"
	"railcompanion/internal/services"
	"strings"
)

// UpgradeController handles HTTP REST endpoints for the VacantRadar engine
type UpgradeController struct {
	radarService *services.VacantRadarService
}

func NewUpgradeController(radarService *services.VacantRadarService) *UpgradeController {
	return &UpgradeController{
		radarService: radarService,
	}
}

// ScanVacancies handles GET /api/radar/vacancies?pnr=8291038472&class=3A
func (c *UpgradeController) ScanVacancies(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	pnr := strings.TrimSpace(r.URL.Query().Get("pnr"))
	targetClass := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("class")))

	if pnr == "" {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "'pnr' query parameter is required"})
		return
	}
	if targetClass == "" {
		targetClass = "3A" // Default to 3-Tier AC
	}

	res, err := c.radarService.ScanVacancies(r.Context(), pnr, targetClass)
	if err != nil {
		if errors.Is(err, repositories.ErrPNRNotFound) {
			jsonResponse(w, http.StatusNotFound, map[string]string{"error": "PNR not found"})
			return
		}
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	jsonResponse(w, http.StatusOK, res)
}

type ConfirmUpgradeRequest struct {
	PNRNumber     string `json:"pnr_number"`
	TargetBerthID int    `json:"target_berth_id"`
}

// ConfirmUpgrade handles POST /api/radar/upgrade - executes the 1-click atomic seat upgrade
func (c *UpgradeController) ConfirmUpgrade(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req ConfirmUpgradeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON payload"})
		return
	}

	req.PNRNumber = strings.TrimSpace(req.PNRNumber)
	if req.PNRNumber == "" || req.TargetBerthID <= 0 {
		jsonResponse(w, http.StatusBadRequest, map[string]string{
			"error": "pnr_number and valid target_berth_id are required",
		})
		return
	}

	pass, err := c.radarService.ConfirmUpgrade(r.Context(), req.PNRNumber, req.TargetBerthID)
	if err != nil {
		if errors.Is(err, repositories.ErrBerthOccupied) {
			jsonResponse(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		if errors.Is(err, repositories.ErrPNRNotFound) {
			jsonResponse(w, http.StatusNotFound, map[string]string{"error": "PNR not found"})
			return
		}
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	jsonResponse(w, http.StatusOK, pass)
}
