package controllers

import (
	"encoding/json"
	"errors"
	"net/http"
	"railcompanion/internal/repositories"
	"railcompanion/internal/services"
	"strconv"
	"strings"
)

// AssistController handles HTTP REST endpoints for the CoachAssist service desk
type AssistController struct {
	assistService  *services.CoachAssistService
	assistanceRepo *repositories.AssistanceRepository
}

func NewAssistController(assistService *services.CoachAssistService, assistanceRepo *repositories.AssistanceRepository) *AssistController {
	return &AssistController{
		assistService:  assistService,
		assistanceRepo: assistanceRepo,
	}
}

// GetCategories handles GET /api/assist/categories
func (c *AssistController) GetCategories(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	jsonResponse(w, http.StatusOK, c.assistService.GetCategories())
}

type CreateTicketRequest struct {
	PNRNumber   string `json:"pnr_number"`
	Category    string `json:"category"`
	Description string `json:"description"`
}

// CreateTicket handles POST /api/assist/tickets - creates and auto-assigns a ticket
func (c *AssistController) CreateTicket(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req CreateTicketRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}

	req.PNRNumber = strings.TrimSpace(req.PNRNumber)
	req.Category = strings.TrimSpace(req.Category)
	req.Description = strings.TrimSpace(req.Description)

	if req.PNRNumber == "" || req.Category == "" || req.Description == "" {
		jsonResponse(w, http.StatusBadRequest, map[string]string{
			"error": "pnr_number, category, and description are all required",
		})
		return
	}

	ticket, err := c.assistService.CreateAssistanceRequest(r.Context(), req.PNRNumber, req.Category, req.Description)
	if err != nil {
		if errors.Is(err, services.ErrInvalidCategory) {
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

	jsonResponse(w, http.StatusCreated, ticket)
}

// GetMyTickets handles GET /api/assist/my-tickets?pnr=8291038472 - passenger's own tickets
func (c *AssistController) GetMyTickets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	pnr := strings.TrimSpace(r.URL.Query().Get("pnr"))
	if pnr == "" {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "'pnr' query parameter is required"})
		return
	}

	tickets, err := c.assistanceRepo.GetTicketsByPNR(r.Context(), pnr)
	if err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	jsonResponse(w, http.StatusOK, tickets)
}

// GetCoachTickets handles GET /api/assist/coach?coach=B1 - attendant's isolated priority queue
func (c *AssistController) GetCoachTickets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	coach := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("coach")))
	if coach == "" {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "'coach' query parameter is required (e.g. ?coach=B1)"})
		return
	}

	items, err := c.assistService.GetCoachQueue(r.Context(), coach)
	if err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	jsonResponse(w, http.StatusOK, items)
}

// GetEscalatedTickets handles GET /api/assist/escalated?train_id=1 - Head TTE emergency alerts
func (c *AssistController) GetEscalatedTickets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	trainIDStr := strings.TrimSpace(r.URL.Query().Get("train_id"))
	trainID, err := strconv.Atoi(trainIDStr)
	if err != nil || trainID <= 0 {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "valid positive 'train_id' query parameter is required"})
		return
	}

	// Fetch unaddressed escalated tickets from database
	tickets, err := c.assistanceRepo.GetTicketsByTrain(r.Context(), trainID, "OPEN")
	if err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	var escalated []any
	for _, t := range tickets {
		if t.EscalatedToHeadTTE || t.Priority == "CRITICAL" {
			escalated = append(escalated, t)
		}
	}

	jsonResponse(w, http.StatusOK, escalated)
}

type TransitionStatusRequest struct {
	TicketNumber string `json:"ticket_number"`
	Status       string `json:"status"`
	StaffID      string `json:"staff_id"`
}

// TransitionStatus handles POST /api/assist/transition - moves ticket through FSM
func (c *AssistController) TransitionStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req TransitionStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON payload"})
		return
	}

	req.TicketNumber = strings.TrimSpace(req.TicketNumber)
	req.Status = strings.TrimSpace(req.Status)
	if req.TicketNumber == "" || req.Status == "" {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "ticket_number and status are required"})
		return
	}

	updated, err := c.assistService.TransitionStatus(r.Context(), req.TicketNumber, req.Status, req.StaffID)
	if err != nil {
		if errors.Is(err, services.ErrInvalidStateTransition) {
			jsonResponse(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if errors.Is(err, repositories.ErrTicketNotFound) {
			jsonResponse(w, http.StatusNotFound, map[string]string{"error": "ticket not found"})
			return
		}
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	jsonResponse(w, http.StatusOK, updated)
}
