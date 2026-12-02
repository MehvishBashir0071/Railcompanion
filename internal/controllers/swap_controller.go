package controllers

import (
	"encoding/json"
	"errors"
	"net/http"
	"railcompanion/internal/models"
	"railcompanion/internal/repositories"
	"railcompanion/internal/services"
	"strings"
)

// SwapController handles HTTP REST endpoints for the BerthSwap engine
type SwapController struct {
	swapService *services.BerthSwapService
	berthRepo   *repositories.BerthRepository
}

func NewSwapController(swapService *services.BerthSwapService, berthRepo *repositories.BerthRepository) *SwapController {
	return &SwapController{
		swapService: swapService,
		berthRepo:   berthRepo,
	}
}

// GetPNRDetails handles GET /api/pnr?pnr=8291038472 - fetches live PNR session from PostgreSQL
func (c *SwapController) GetPNRDetails(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	pnrNumber := strings.TrimSpace(r.URL.Query().Get("pnr"))
	if pnrNumber == "" {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "'pnr' query parameter is required"})
		return
	}

	pnr, err := c.berthRepo.GetPNRDetails(r.Context(), pnrNumber)
	if err != nil {
		if errors.Is(err, repositories.ErrPNRNotFound) {
			jsonResponse(w, http.StatusNotFound, map[string]string{"error": "PNR not found"})
			return
		}
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	jsonResponse(w, http.StatusOK, pnr)
}

// GetReasons handles GET /api/swaps/reasons - returns list of polite, approved swap reasons
func (c *SwapController) GetReasons(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	jsonResponse(w, http.StatusOK, c.swapService.GetAllowedReasons())
}

// RequestSwap handles POST /api/swaps/request
func (c *SwapController) RequestSwap(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req models.SwapRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}

	if strings.TrimSpace(req.RequesterPNR) == "" {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "requester_pnr is required"})
		return
	}

	createdReq, match, otp, err := c.swapService.RequestSwap(r.Context(), &req)
	if err != nil {
		if errors.Is(err, services.ErrInvalidReason) || errors.Is(err, services.ErrInvalidBerth) {
			jsonResponse(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if errors.Is(err, repositories.ErrPNRNotFound) {
			jsonResponse(w, http.StatusNotFound, map[string]string{"error": "PNR not found"})
			return
		}
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	response := map[string]any{
		"request": createdReq,
	}
	if match != nil {
		response["match"] = match
		response["handshake_otp"] = otp // Shared verification OTP sent to both screens
	}

	jsonResponse(w, http.StatusCreated, response)
}

// GetPendingSwaps handles GET /api/swaps/pending?class=SL
func (c *SwapController) GetPendingSwaps(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	class := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("class")))
	if class == "" {
		class = "SL" // Default to Sleeper class
	}

	swaps, err := c.berthRepo.GetPendingSwaps(r.Context(), class)
	if err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	jsonResponse(w, http.StatusOK, swaps)
}

type ConfirmSwapRequest struct {
	SwapIDA   int    `json:"swap_id_a"`
	SwapIDB   int    `json:"swap_id_b"`
	HoldKey   string `json:"hold_key"`
	OTP       string `json:"otp"`
}

// ConfirmSwap handles POST /api/swaps/confirm - verifies OTP and executes atomic database swap
func (c *SwapController) ConfirmSwap(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req ConfirmSwapRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON payload"})
		return
	}

	if req.SwapIDA == 0 || req.SwapIDB == 0 || req.HoldKey == "" || req.OTP == "" {
		jsonResponse(w, http.StatusBadRequest, map[string]string{
			"error": "swap_id_a, swap_id_b, hold_key, and otp are all required",
		})
		return
	}

	err := c.swapService.ConfirmBilateralSwap(r.Context(), req.SwapIDA, req.SwapIDB, req.HoldKey, req.OTP)
	if err != nil {
		if errors.Is(err, services.ErrInvalidOTP) {
			jsonResponse(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
			return
		}
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	jsonResponse(w, http.StatusOK, map[string]string{
		"message": "Berth swap successfully completed and permanent tickets updated!",
	})
}
