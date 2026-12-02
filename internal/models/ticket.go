package models

import "time"

// ServiceTicket represents an on-train passenger service or grievance request
type ServiceTicket struct {
	ID                 int        `json:"id" db:"id"`
	TicketNumber       string     `json:"ticket_number" db:"ticket_number"`
	PNRNumber          string     `json:"pnr_number" db:"pnr_number"`
	TrainID            int        `json:"train_id" db:"train_id"`
	CoachNumber        string     `json:"coach_number" db:"coach_number"`
	BerthNumber        int        `json:"berth_number" db:"berth_number"`
	Category           string     `json:"category" db:"category"` // "MEDICAL_EMERGENCY", "SECURITY", "CLEANLINESS", "ELECTRICAL", "WATER"
	Priority           string     `json:"priority" db:"priority"` // "CRITICAL", "HIGH", "MEDIUM", "LOW"
	Description        string     `json:"description" db:"description"`
	Status             string     `json:"status" db:"status"`     // "OPEN", "ASSIGNED", "IN_PROGRESS", "RESOLVED", "CLOSED"
	AssignedStaffID    string     `json:"assigned_staff_id,omitempty" db:"assigned_staff_id"`
	AssignedStaffRole  string     `json:"assigned_staff_role,omitempty" db:"assigned_staff_role"`
	CreatedAt          time.Time  `json:"created_at" db:"created_at"`
	EscalatedToHeadTTE bool       `json:"escalated_to_head_tte" db:"escalated_to_head_tte"`
	ResolvedAt         *time.Time `json:"resolved_at,omitempty" db:"resolved_at"`
}
