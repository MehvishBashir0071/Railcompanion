package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"railcompanion/internal/models"
	"strings"
	"time"
)

var (
	ErrTicketNotFound = errors.New("assistance service ticket not found")
)

type AssistanceRepository struct {
	db *sql.DB
}

func NewAssistanceRepository(db *sql.DB) *AssistanceRepository {
	return &AssistanceRepository{db: db}
}

// CreateAssistanceTicket inserts a new passenger service/grievance request
func (r *AssistanceRepository) CreateAssistanceTicket(ctx context.Context, ticket *models.ServiceTicket) (*models.ServiceTicket, error) {
	catPrefix := "GEN"
	if len(ticket.Category) >= 3 {
		catPrefix = ticket.Category[:3]
	}
	ticket.TicketNumber = fmt.Sprintf("TICK-%s-%X", catPrefix, time.Now().UnixNano()%1000000)

	query := `
		INSERT INTO service_tickets (
			ticket_number, pnr_number, train_id, coach_number, berth_number,
			category, priority, description, status
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, 'OPEN'
		)
		RETURNING id, created_at, status
	`
	err := r.db.QueryRowContext(
		ctx, query,
		ticket.TicketNumber, ticket.PNRNumber, ticket.TrainID,
		ticket.CoachNumber, ticket.BerthNumber,
		ticket.Category, ticket.Priority, ticket.Description,
	).Scan(&ticket.ID, &ticket.CreatedAt, &ticket.Status)
	if err != nil {
		return nil, err
	}

	return ticket, nil
}

// GetTicketByNumber retrieves a ticket by its tracking code
func (r *AssistanceRepository) GetTicketByNumber(ctx context.Context, ticketNumber string) (*models.ServiceTicket, error) {
	cleanNum := strings.TrimSpace(ticketNumber)
	query := `
		SELECT 
			id, ticket_number, pnr_number, train_id, coach_number, berth_number,
			category, priority, description, status,
			COALESCE(assigned_staff_id, ''), COALESCE(assigned_staff_role, ''),
			created_at, escalated_to_head_tte, resolved_at
		FROM service_tickets
		WHERE ticket_number = $1
	`
	var t models.ServiceTicket
	err := r.db.QueryRowContext(ctx, query, cleanNum).Scan(
		&t.ID, &t.TicketNumber, &t.PNRNumber, &t.TrainID, &t.CoachNumber, &t.BerthNumber,
		&t.Category, &t.Priority, &t.Description, &t.Status,
		&t.AssignedStaffID, &t.AssignedStaffRole,
		&t.CreatedAt, &t.EscalatedToHeadTTE, &t.ResolvedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrTicketNotFound
		}
		return nil, err
	}
	return &t, nil
}

// GetTicketsByPNR retrieves all service tickets raised for a specific PNR
func (r *AssistanceRepository) GetTicketsByPNR(ctx context.Context, pnrNumber string) ([]models.ServiceTicket, error) {
	query := `
		SELECT 
			id, ticket_number, pnr_number, train_id, coach_number, berth_number,
			category, priority, description, status,
			COALESCE(assigned_staff_id, ''), COALESCE(assigned_staff_role, ''),
			created_at, escalated_to_head_tte, resolved_at
		FROM service_tickets
		WHERE pnr_number = $1
		ORDER BY created_at DESC
	`
	rows, err := r.db.QueryContext(ctx, query, strings.TrimSpace(pnrNumber))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tickets := make([]models.ServiceTicket, 0)
	for rows.Next() {
		var t models.ServiceTicket
		if err := rows.Scan(
			&t.ID, &t.TicketNumber, &t.PNRNumber, &t.TrainID, &t.CoachNumber, &t.BerthNumber,
			&t.Category, &t.Priority, &t.Description, &t.Status,
			&t.AssignedStaffID, &t.AssignedStaffRole,
			&t.CreatedAt, &t.EscalatedToHeadTTE, &t.ResolvedAt,
		); err != nil {
			return nil, err
		}
		tickets = append(tickets, t)
	}
	return tickets, rows.Err()
}

// GetTicketsByTrain retrieves all service tickets on a train
func (r *AssistanceRepository) GetTicketsByTrain(ctx context.Context, trainID int, statusFilter string) ([]models.ServiceTicket, error) {
	query := `
		SELECT 
			id, ticket_number, pnr_number, train_id, coach_number, berth_number,
			category, priority, description, status,
			COALESCE(assigned_staff_id, ''), COALESCE(assigned_staff_role, ''),
			created_at, escalated_to_head_tte, resolved_at
		FROM service_tickets
		WHERE train_id = $1
	`
	var args []any
	args = append(args, trainID)

	if statusFilter != "" {
		query += " AND status = $2"
		args = append(args, statusFilter)
	}
	query += " ORDER BY created_at DESC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tickets []models.ServiceTicket
	for rows.Next() {
		var t models.ServiceTicket
		if err := rows.Scan(
			&t.ID, &t.TicketNumber, &t.PNRNumber, &t.TrainID, &t.CoachNumber, &t.BerthNumber,
			&t.Category, &t.Priority, &t.Description, &t.Status,
			&t.AssignedStaffID, &t.AssignedStaffRole,
			&t.CreatedAt, &t.EscalatedToHeadTTE, &t.ResolvedAt,
		); err != nil {
			return nil, err
		}
		tickets = append(tickets, t)
	}
	return tickets, rows.Err()
}

// UpdateTicketStatus updates the FSM state and assigned staff
func (r *AssistanceRepository) UpdateTicketStatus(ctx context.Context, ticketID int, newStatus, staffID, staffRole string) error {
	var query string
	if newStatus == "RESOLVED" || newStatus == "CLOSED" {
		query = `
			UPDATE service_tickets 
			SET status = $1, assigned_staff_id = $2, assigned_staff_role = $3, resolved_at = NOW()
			WHERE id = $4
		`
	} else {
		query = `
			UPDATE service_tickets 
			SET status = $1, assigned_staff_id = $2, assigned_staff_role = $3
			WHERE id = $4
		`
	}
	res, err := r.db.ExecContext(ctx, query, newStatus, staffID, staffRole, ticketID)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrTicketNotFound
	}
	return nil
}

// GetSLAOverdueTickets finds and escalates critical tickets unhandled for > thresholdMinutes
func (r *AssistanceRepository) GetSLAOverdueTickets(ctx context.Context, thresholdMinutes int) ([]models.ServiceTicket, error) {
	query := fmt.Sprintf(`
		UPDATE service_tickets
		SET escalated_to_head_tte = TRUE
		WHERE id IN (
			SELECT id FROM service_tickets
			WHERE status IN ('OPEN', 'ASSIGNED')
			  AND priority IN ('CRITICAL', 'HIGH')
			  AND escalated_to_head_tte = FALSE
			  AND created_at < NOW() - INTERVAL '%d minutes'
		)
		RETURNING 
			id, ticket_number, pnr_number, train_id, coach_number, berth_number,
			category, priority, description, status,
			COALESCE(assigned_staff_id, ''), COALESCE(assigned_staff_role, ''),
			created_at, escalated_to_head_tte, resolved_at
	`, thresholdMinutes)

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var overdue []models.ServiceTicket
	for rows.Next() {
		var t models.ServiceTicket
		if err := rows.Scan(
			&t.ID, &t.TicketNumber, &t.PNRNumber, &t.TrainID, &t.CoachNumber, &t.BerthNumber,
			&t.Category, &t.Priority, &t.Description, &t.Status,
			&t.AssignedStaffID, &t.AssignedStaffRole,
			&t.CreatedAt, &t.EscalatedToHeadTTE, &t.ResolvedAt,
		); err != nil {
			return nil, err
		}
		overdue = append(overdue, t)
	}
	return overdue, rows.Err()
}

// GetTicketsByCoach retrieves all service tickets specifically for a coach attendant's view
func (r *AssistanceRepository) GetTicketsByCoach(ctx context.Context, trainID int, coachNumber string, statusFilter string) ([]models.ServiceTicket, error) {
	query := `
		SELECT 
			id, ticket_number, pnr_number, train_id, coach_number, berth_number,
			category, priority, description, status,
			COALESCE(assigned_staff_id, ''), COALESCE(assigned_staff_role, ''),
			created_at, escalated_to_head_tte, resolved_at
		FROM service_tickets
		WHERE train_id = $1 AND coach_number = $2
	`
	var args []any
	args = append(args, trainID, coachNumber)

	if statusFilter != "" {
		query += " AND status = $3"
		args = append(args, statusFilter)
	}
	query += " ORDER BY created_at DESC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tickets []models.ServiceTicket
	for rows.Next() {
		var t models.ServiceTicket
		if err := rows.Scan(
			&t.ID, &t.TicketNumber, &t.PNRNumber, &t.TrainID, &t.CoachNumber, &t.BerthNumber,
			&t.Category, &t.Priority, &t.Description, &t.Status,
			&t.AssignedStaffID, &t.AssignedStaffRole,
			&t.CreatedAt, &t.EscalatedToHeadTTE, &t.ResolvedAt,
		); err != nil {
			return nil, err
		}
		tickets = append(tickets, t)
	}
	return tickets, rows.Err()
}

// GetPassengerNameByPNR looks up the passenger's name for a given PNR
func (r *AssistanceRepository) GetPassengerNameByPNR(ctx context.Context, pnrNumber string) string {
	var name string
	_ = r.db.QueryRowContext(ctx, `SELECT COALESCE(passenger_name, '') FROM pnr_sessions WHERE pnr_number = $1`, strings.TrimSpace(pnrNumber)).Scan(&name)
	return name
}
