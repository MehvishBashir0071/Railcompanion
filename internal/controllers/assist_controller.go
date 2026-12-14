package controllers

import (
	"encoding/json"
	"errors"
	"net/http"
	"railcompanion/internal/cache"
	"railcompanion/internal/repositories"
	"railcompanion/internal/services"
	"sort"
	"strconv"
	"strings"
	"time"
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

	// Enrich Redis priority queue items with live PostgreSQL status & details
	type enrichedQueueItem struct {
		TicketNumber       string            `json:"ticket_number"`
		Score              float64           `json:"score"`
		PNRNumber          string            `json:"pnr_number"`
		PassengerName      string            `json:"passenger_name"`
		CoachNumber        string            `json:"coach_number"`
		BerthNumber        int               `json:"berth_number"`
		Category           string            `json:"category"`
		Priority           string            `json:"priority"`
		Description        string            `json:"description"`
		Status             string            `json:"status"`
		AssignedStaffID    string            `json:"assigned_staff_id"`
		EscalatedToHeadTTE bool              `json:"escalated_to_head_tte"`
		TTEWarning         *cache.TTEWarning `json:"tte_warning,omitempty"`
	}

	enriched := make([]enrichedQueueItem, 0, len(items))
	seen := make(map[string]bool)
	for _, item := range items {
		row := enrichedQueueItem{
			TicketNumber: item.TicketNumber,
			Score:        item.Score,
			CoachNumber:  coach,
			Status:       "ASSIGNED",
		}
		if t, dbErr := c.assistanceRepo.GetTicketByNumber(r.Context(), item.TicketNumber); dbErr == nil && t != nil {
			if t.Status == "RESOLVED" || t.Status == "CLOSED" {
				continue
			}
			row.PNRNumber = t.PNRNumber
			row.PassengerName = c.assistanceRepo.GetPassengerNameByPNR(r.Context(), t.PNRNumber)
			row.CoachNumber = t.CoachNumber
			row.BerthNumber = t.BerthNumber
			row.Category = t.Category
			row.Priority = t.Priority
			row.Description = t.Description
			row.Status = t.Status
			row.AssignedStaffID = t.AssignedStaffID
			row.EscalatedToHeadTTE = t.EscalatedToHeadTTE
		}
		row.TTEWarning = c.assistService.GetTTEWarning(r.Context(), row.TicketNumber)
		seen[item.TicketNumber] = true
		enriched = append(enriched, row)
	}

	// Self-healing fallback: also include any active PostgreSQL tickets for this coach if Redis was flushed
	if dbTickets, dbErr := c.assistanceRepo.GetTicketsByCoach(r.Context(), 1, coach, ""); dbErr == nil {
		cats := c.assistService.GetCategories()
		for _, t := range dbTickets {
			if seen[t.TicketNumber] || t.Status == "RESOLVED" || t.Status == "CLOSED" {
				continue
			}
			score := 20.0
			if cfg, ok := cats[t.Category]; ok {
				score = cfg.Score
			}
			enriched = append(enriched, enrichedQueueItem{
				TicketNumber:       t.TicketNumber,
				Score:              score,
				PNRNumber:          t.PNRNumber,
				PassengerName:      c.assistanceRepo.GetPassengerNameByPNR(r.Context(), t.PNRNumber),
				CoachNumber:        t.CoachNumber,
				BerthNumber:        t.BerthNumber,
				Category:           t.Category,
				Priority:           t.Priority,
				Description:        t.Description,
				Status:             t.Status,
				AssignedStaffID:    t.AssignedStaffID,
				EscalatedToHeadTTE: t.EscalatedToHeadTTE,
				TTEWarning:         c.assistService.GetTTEWarning(r.Context(), t.TicketNumber),
			})
		}
	}

	sort.Slice(enriched, func(i, j int) bool {
		return enriched[i].Score > enriched[j].Score
	})

	jsonResponse(w, http.StatusOK, enriched)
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

	// Optional coach-wise filter for TTEs (e.g. ?coaches=S1,S2)
	coachesParam := strings.TrimSpace(r.URL.Query().Get("coaches"))
	coachFilter := make(map[string]bool)
	if coachesParam != "" && strings.ToUpper(coachesParam) != "ALL" {
		for _, ch := range strings.Split(coachesParam, ",") {
			trimmed := strings.ToUpper(strings.TrimSpace(ch))
			if trimmed != "" {
				coachFilter[trimmed] = true
			}
		}
	}

	// Fetch unaddressed escalated/critical tickets from database (ASSIGNED, OPEN, or IN_PROGRESS)
	tickets, err := c.assistanceRepo.GetTicketsByTrain(r.Context(), trainID, "")
	if err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	type escalatedTicketView struct {
		ID                 int               `json:"id"`
		TicketNumber       string            `json:"ticket_number"`
		PNRNumber          string            `json:"pnr_number"`
		PassengerName      string            `json:"passenger_name"`
		TrainID            int               `json:"train_id"`
		CoachNumber        string            `json:"coach_number"`
		BerthNumber        int               `json:"berth_number"`
		Category           string            `json:"category"`
		Priority           string            `json:"priority"`
		Description        string            `json:"description"`
		Status             string            `json:"status"`
		AssignedStaffID    string            `json:"assigned_staff_id"`
		AssignedStaffRole  string            `json:"assigned_staff_role"`
		CreatedAt          time.Time         `json:"created_at"`
		EscalatedToHeadTTE bool              `json:"escalated_to_head_tte"`
		TTEWarning         *cache.TTEWarning `json:"tte_warning,omitempty"`
	}

	escalated := make([]escalatedTicketView, 0)
	for _, t := range tickets {
		if len(coachFilter) > 0 && !coachFilter[strings.ToUpper(t.CoachNumber)] {
			continue
		}
		if t.Status != "RESOLVED" && t.Status != "CLOSED" && (t.EscalatedToHeadTTE || t.Priority == "CRITICAL") {
			escalated = append(escalated, escalatedTicketView{
				ID:                 t.ID,
				TicketNumber:       t.TicketNumber,
				PNRNumber:          t.PNRNumber,
				PassengerName:      c.assistanceRepo.GetPassengerNameByPNR(r.Context(), t.PNRNumber),
				TrainID:            t.TrainID,
				CoachNumber:        t.CoachNumber,
				BerthNumber:        t.BerthNumber,
				Category:           t.Category,
				Priority:           t.Priority,
				Description:        t.Description,
				Status:             t.Status,
				AssignedStaffID:    t.AssignedStaffID,
				AssignedStaffRole:  t.AssignedStaffRole,
				CreatedAt:          t.CreatedAt,
				EscalatedToHeadTTE: t.EscalatedToHeadTTE,
				TTEWarning:         c.assistService.GetTTEWarning(r.Context(), t.TicketNumber),
			})
		}
	}

	jsonResponse(w, http.StatusOK, escalated)
}

type WarnAssistantRequest struct {
	TicketNumber string `json:"ticket_number"`
	TTEID        string `json:"tte_id"`
	TTEName      string `json:"tte_name"`
	Message      string `json:"message"`
}

// WarnAssistant handles POST /api/assist/warn - TTE sends an urgent warning to the assigned Coach Assistant
func (c *AssistController) WarnAssistant(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req WarnAssistantRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON payload"})
		return
	}

	req.TicketNumber = strings.TrimSpace(req.TicketNumber)
	if req.TicketNumber == "" {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "ticket_number is required"})
		return
	}

	warning, err := c.assistService.WarnAssistant(r.Context(), req.TicketNumber, strings.TrimSpace(req.TTEID), strings.TrimSpace(req.TTEName), strings.TrimSpace(req.Message))
	if err != nil {
		if errors.Is(err, repositories.ErrTicketNotFound) {
			jsonResponse(w, http.StatusNotFound, map[string]string{"error": "ticket not found"})
			return
		}
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	jsonResponse(w, http.StatusOK, warning)
}

type ReassignTicketRequest struct {
	TicketNumber string `json:"ticket_number"`
	StaffID      string `json:"staff_id"`
	StaffRole    string `json:"staff_role"`
}

// ReassignTicket handles POST /api/assist/reassign - TTE reassigns an unresponsive ticket to backup staff
func (c *AssistController) ReassignTicket(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req ReassignTicketRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON payload"})
		return
	}

	req.TicketNumber = strings.TrimSpace(req.TicketNumber)
	req.StaffID = strings.TrimSpace(req.StaffID)
	req.StaffRole = strings.TrimSpace(req.StaffRole)
	if req.TicketNumber == "" || req.StaffID == "" {
		jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "ticket_number and staff_id are required"})
		return
	}
	if req.StaffRole == "" {
		req.StaffRole = "BACKUP_STAFF"
	}

	updated, err := c.assistService.ReassignTicket(r.Context(), req.TicketNumber, req.StaffID, req.StaffRole)
	if err != nil {
		if errors.Is(err, repositories.ErrTicketNotFound) {
			jsonResponse(w, http.StatusNotFound, map[string]string{"error": "ticket not found"})
			return
		}
		jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	jsonResponse(w, http.StatusOK, updated)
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
