package services

import (
	"context"
	"errors"
	"fmt"
	"railcompanion/internal/cache"
	"railcompanion/internal/models"
	"railcompanion/internal/repositories"
	"strings"
	"time"
)

var (
	ErrInvalidCategory        = errors.New("invalid assistance category")
	ErrInvalidStateTransition = errors.New("invalid FSM status transition")
)

// CategoryConfig defines the priority score, urgency level, and target staff role
type CategoryConfig struct {
	Priority string
	Score    float64
	Role     string
	Label    string
}

// CategoryRegistry maps categories to their priority rules
var CategoryRegistry = map[string]CategoryConfig{
	"MEDICAL_EMERGENCY": {
		Priority: "CRITICAL",
		Score:    100.0,
		Role:     "TRAIN_DOCTOR",
		Label:    "Medical Emergency — Severe illness or injury",
	},
	"WOMEN_SAFETY_ALERT": {
		Priority: "CRITICAL",
		Score:    95.0,
		Role:     "RPF_POLICE_ESCORT",
		Label:    "Women's Safety & Harassment Alert — Urgent RPF presence required",
	},
	"SECURITY_THREAT": {
		Priority: "CRITICAL",
		Score:    90.0,
		Role:     "RPF_POLICE_ESCORT",
		Label:    "Security Threat — Theft, violence or unauthorized persons",
	},
	"ELECTRICAL_HAZARD": {
		Priority: "MEDIUM",
		Score:    40.0,
		Role:     "COACH_ELECTRICIAN",
		Label:    "Electrical / AC Issue — Charging port, lights or fan fault",
	},
	"WATER_SUPPLY": {
		Priority: "MEDIUM",
		Score:    35.0,
		Role:     "OBHS_STAFF",
		Label:    "Water Supply — Washbasin or toilet tank empty",
	},
	"CLEANLINESS_HYGIENE": {
		Priority: "LOW",
		Score:    20.0,
		Role:     "OBHS_STAFF",
		Label:    "Cleanliness & Hygiene — Spillage or dirty toilet",
	},
	"LINEN_BEDROLL": {
		Priority: "LOW",
		Score:    10.0,
		Role:     "COACH_ATTENDANT",
		Label:    "Linen & Bedroll — Clean blanket, bedsheet or pillow request",
	},
}

// CoachStaffRoster maps coach numbers to their designated on-board attendants
var CoachStaffRoster = map[string]struct {
	StaffID   string
	StaffName string
	Role      string
}{
	"B1": {StaffID: "ATT_B1_01", StaffName: "Akash Sharma", Role: "COACH_ATTENDANT"},
	"B2": {StaffID: "ATT_SURESH_B2", StaffName: "Suresh Patel", Role: "COACH_ATTENDANT"},
	"A1": {StaffID: "ATT_VIKRAM_A1", StaffName: "Vikram Malhotra", Role: "COACH_ATTENDANT"},
	"S1": {StaffID: "ATT_S1_01", StaffName: "Rajesh Kumar", Role: "COACH_ATTENDANT"},
	"S2": {StaffID: "TTE_VERMA_S2", StaffName: "P.K. Verma", Role: "SECTION_TTE"},
}

// CoachAssistService coordinates on-train passenger grievances, FSM, and priority triage
type CoachAssistService struct {
	assistanceRepo *repositories.AssistanceRepository
	berthRepo      *repositories.BerthRepository
	pq             *cache.PriorityQueue
}

func NewCoachAssistService(assistanceRepo *repositories.AssistanceRepository, berthRepo *repositories.BerthRepository, pq *cache.PriorityQueue) *CoachAssistService {
	return &CoachAssistService{
		assistanceRepo: assistanceRepo,
		berthRepo:      berthRepo,
		pq:             pq,
	}
}

// GetCategories returns all available categories for the frontend dropdown
func (s *CoachAssistService) GetCategories() map[string]CategoryConfig {
	return CategoryRegistry
}

// AutoAssignStaff determines the responsible attendant for a coach
func (s *CoachAssistService) AutoAssignStaff(coachNumber string, category string) (string, string) {
	coachClean := strings.ToUpper(strings.TrimSpace(coachNumber))

	// For Women's Safety or Security, direct to Police Escort
	if category == "WOMEN_SAFETY_ALERT" || category == "SECURITY_THREAT" {
		return "RPF_ESCORT_CMD", "RPF_POLICE_ESCORT"
	}
	// For Medical Emergency, direct to Train Doctor
	if category == "MEDICAL_EMERGENCY" {
		return "DOC_EMERGENCY_ONBOARD", "TRAIN_DOCTOR"
	}

	// For coach fittings, linen, hygiene: map to coach attendant
	if staff, exists := CoachStaffRoster[coachClean]; exists {
		return staff.StaffID, staff.Role
	}

	return "HEAD_TTE_ROSTER", "TRAIN_SUPERINTENDENT"
}

// CreateAssistanceRequest creates, auto-assigns, and enqueues a passenger request
func (s *CoachAssistService) CreateAssistanceRequest(ctx context.Context, pnrNumber, category, description string) (*models.ServiceTicket, error) {
	catClean := strings.ToUpper(strings.TrimSpace(category))
	config, ok := CategoryRegistry[catClean]
	if !ok {
		return nil, fmt.Errorf("%w: '%s'", ErrInvalidCategory, category)
	}

	// 1. Validate PNR from database
	pnr, err := s.berthRepo.GetPNRDetails(ctx, pnrNumber)
	if err != nil {
		return nil, fmt.Errorf("invalid PNR: %w", err)
	}

	// 2. Auto-assign staff based on coach & emergency category
	assignedID, assignedRole := s.AutoAssignStaff(pnr.CoachNumber, catClean)

	// 3. Create ticket in PostgreSQL
	ticket := &models.ServiceTicket{
		PNRNumber:         pnr.PNRNumber,
		TrainID:           pnr.TrainID,
		CoachNumber:       pnr.CoachNumber,
		BerthNumber:       pnr.BerthNumber,
		Category:          catClean,
		Priority:          config.Priority,
		Description:       strings.TrimSpace(description),
		AssignedStaffID:   assignedID,
		AssignedStaffRole: assignedRole,
		Status:            "ASSIGNED", // Auto-assigned immediately with zero delay!
	}

	created, err := s.assistanceRepo.CreateAssistanceTicket(ctx, ticket)
	if err != nil {
		return nil, err
	}

	// Update staff assignment in DB
	_ = s.assistanceRepo.UpdateTicketStatus(ctx, created.ID, "ASSIGNED", assignedID, assignedRole)
	created.Status = "ASSIGNED"
	created.AssignedStaffID = assignedID
	created.AssignedStaffRole = assignedRole

	// 4. Enqueue into Coach Redis Priority Queue
	_ = s.pq.EnqueueCoachTicket(ctx, pnr.CoachNumber, created.TicketNumber, config.Score)

	// 5. If Critical (Medical or Women's Safety), also enqueue into Head TTE master queue
	if config.Priority == "CRITICAL" {
		_ = s.pq.EnqueueEscalation(ctx, pnr.TrainID, created.TicketNumber, config.Score)
	}

	return created, nil
}

// TransitionStatus validates and moves the ticket through the FSM
func (s *CoachAssistService) TransitionStatus(ctx context.Context, ticketNumber, newStatus, staffID string) (*models.ServiceTicket, error) {
	ticket, err := s.assistanceRepo.GetTicketByNumber(ctx, ticketNumber)
	if err != nil {
		return nil, err
	}

	curr := strings.ToUpper(strings.TrimSpace(ticket.Status))
	next := strings.ToUpper(strings.TrimSpace(newStatus))

	// Finite State Machine Validation: ASSIGNED -> OPEN -> IN_PROGRESS -> RESOLVED -> CLOSED
	valid := false
	switch curr {
	case "ASSIGNED":
		valid = (next == "OPEN")
	case "OPEN":
		valid = (next == "IN_PROGRESS")
	case "IN_PROGRESS":
		valid = (next == "RESOLVED")
	case "RESOLVED":
		valid = (next == "CLOSED")
	}

	if !valid {
		return nil, fmt.Errorf("%w: cannot transition from %s to %s", ErrInvalidStateTransition, curr, next)
	}

	if staffID == "" {
		staffID = ticket.AssignedStaffID
	}

	if err := s.assistanceRepo.UpdateTicketStatus(ctx, ticket.ID, next, staffID, ticket.AssignedStaffRole); err != nil {
		return nil, err
	}

	ticket.Status = next
	if next == "RESOLVED" || next == "CLOSED" {
		// Clean up from Redis priority queue upon resolution
		_ = s.pq.RemoveTicket(ctx, ticket.CoachNumber, ticket.TicketNumber)
		_ = s.pq.RemoveEscalation(ctx, ticket.TrainID, ticket.TicketNumber)
		_ = s.pq.ClearTTEWarning(ctx, ticket.TicketNumber)
	}

	return ticket, nil
}

// GetCoachQueue returns all tickets in a coach sorted by emergency priority
func (s *CoachAssistService) GetCoachQueue(ctx context.Context, coachNumber string) ([]cache.PriorityItem, error) {
	return s.pq.GetCoachTickets(ctx, coachNumber, 50)
}

// WarnAssistant attaches an urgent TTE supervisory warning to a ticket and bumps its coach queue priority
func (s *CoachAssistService) WarnAssistant(ctx context.Context, ticketNumber, tteID, tteName, message string) (*cache.TTEWarning, error) {
	ticket, err := s.assistanceRepo.GetTicketByNumber(ctx, ticketNumber)
	if err != nil {
		return nil, err
	}
	if message == "" {
		message = "SLA breached — resolve this passenger request immediately!"
	}
	warning := cache.TTEWarning{
		TTEID:     tteID,
		TTEName:   tteName,
		Message:   message,
		CreatedAt: time.Now().Format("15:04:05"),
	}
	if err := s.pq.SetTTEWarning(ctx, ticket.CoachNumber, ticket.TicketNumber, warning); err != nil {
		return nil, err
	}
	return &warning, nil
}

// GetTTEWarning retrieves any active TTE warning for a ticket
func (s *CoachAssistService) GetTTEWarning(ctx context.Context, ticketNumber string) *cache.TTEWarning {
	w, err := s.pq.GetTTEWarning(ctx, ticketNumber)
	if err != nil {
		return nil
	}
	return w
}

// ReassignTicket allows a TTE to reassign an unresponsive ticket to backup staff
func (s *CoachAssistService) ReassignTicket(ctx context.Context, ticketNumber, newStaffID, newStaffRole string) (*models.ServiceTicket, error) {
	ticket, err := s.assistanceRepo.GetTicketByNumber(ctx, ticketNumber)
	if err != nil {
		return nil, err
	}
	if err := s.assistanceRepo.UpdateTicketStatus(ctx, ticket.ID, ticket.Status, newStaffID, newStaffRole); err != nil {
		return nil, err
	}
	ticket.AssignedStaffID = newStaffID
	ticket.AssignedStaffRole = newStaffRole
	return ticket, nil
}
