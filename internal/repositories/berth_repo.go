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
	ErrPNRNotFound  = errors.New("pnr session not found")
	ErrSwapInactive = errors.New("swap request is no longer active")
)

// BerthRepository handles seat queries, passenger PNR sessions, and atomic berth swaps
type BerthRepository struct {
	db *sql.DB
}

func NewBerthRepository(db *sql.DB) *BerthRepository {
	return &BerthRepository{db: db}
}

// GetPNRDetails retrieves passenger, coach, and current berth details by 10-digit PNR
func (r *BerthRepository) GetPNRDetails(ctx context.Context, pnr string) (*models.PNRSession, error) {
	cleanPNR := strings.TrimSpace(pnr)
	query := `
		SELECT 
			p.id, p.pnr_number, p.train_id, p.from_station_id, p.to_station_id,
			p.journey_date, p.passenger_name, p.passenger_age, p.passenger_gender,
			p.coach_id, c.coach_number, c.coach_class,
			p.berth_id, b.berth_number, b.berth_type,
			p.current_status, p.created_at
		FROM pnr_sessions p
		JOIN coaches c ON p.coach_id = c.id
		JOIN berths b ON p.berth_id = b.id
		WHERE p.pnr_number = $1
	`
	var s models.PNRSession
	var journeyDate time.Time

	err := r.db.QueryRowContext(ctx, query, cleanPNR).Scan(
		&s.ID, &s.PNRNumber, &s.TrainID, &s.FromStationID, &s.ToStationID,
		&journeyDate, &s.PassengerName, &s.PassengerAge, &s.PassengerGender,
		&s.CoachID, &s.CoachNumber, &s.CoachClass,
		&s.BerthID, &s.BerthNumber, &s.BerthType,
		&s.CurrentStatus, &s.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrPNRNotFound
		}
		return nil, err
	}

	s.JourneyDate = journeyDate.Format("2006-01-02")
	return &s, nil
}

// CreateSwapRequest records a passenger's desire to exchange berths
func (r *BerthRepository) CreateSwapRequest(ctx context.Context, req *models.SwapRequest) (*models.SwapRequest, error) {
	query := `
		INSERT INTO swap_requests (
			requester_pnr, coach_class, current_berth_id, current_berth_type,
			preferred_berth_type, reason, status, expires_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, 'PENDING', NOW() + INTERVAL '24 hours'
		)
		RETURNING id, created_at, expires_at
	`
	err := r.db.QueryRowContext(
		ctx, query,
		req.RequesterPNR, req.CoachClass, req.CurrentBerthID,
		req.CurrentBerthType, req.PreferredBerthType, req.Reason,
	).Scan(&req.ID, &req.CreatedAt, &req.ExpiresAt)
	if err != nil {
		return nil, err
	}

	req.Status = "PENDING"
	return req, nil
}

// GetPendingSwaps returns all active, non-expired swap requests for a specific coach class
func (r *BerthRepository) GetPendingSwaps(ctx context.Context, coachClass string) ([]models.SwapRequest, error) {
	query := `
		SELECT 
			s.id, s.requester_pnr, p.passenger_name, p.passenger_age,
			c.coach_number, s.coach_class,
			s.current_berth_id, b.berth_number, s.current_berth_type,
			s.preferred_berth_type, s.reason, s.status, s.created_at, s.expires_at
		FROM swap_requests s
		JOIN pnr_sessions p ON s.requester_pnr = p.pnr_number
		JOIN coaches c ON p.coach_id = c.id
		JOIN berths b ON s.current_berth_id = b.id
		WHERE s.status = 'PENDING' 
		  AND s.coach_class = $1 
		  AND s.expires_at > NOW()
		ORDER BY s.created_at ASC
	`
	rows, err := r.db.QueryContext(ctx, query, coachClass)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	requests := make([]models.SwapRequest, 0)
	for rows.Next() {
		var req models.SwapRequest
		if err := rows.Scan(
			&req.ID, &req.RequesterPNR, &req.PassengerName, &req.PassengerAge,
			&req.CoachNumber, &req.CoachClass,
			&req.CurrentBerthID, &req.CurrentBerthNumber, &req.CurrentBerthType,
			&req.PreferredBerthType, &req.Reason, &req.Status, &req.CreatedAt, &req.ExpiresAt,
		); err != nil {
			return nil, err
		}
		requests = append(requests, req)
	}

	return requests, rows.Err()
}

// ExecuteAtomicSwap safely exchanges berths between two passengers inside an ACID transaction
func (r *BerthRepository) ExecuteAtomicSwap(ctx context.Context, swapIDA, swapIDB int) error {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Step 1: Deterministic ID sorting to eliminate database deadlocks
	firstID, secondID := swapIDA, swapIDB
	if firstID > secondID {
		firstID, secondID = secondID, firstID
	}

	// Step 2: Lock both swap requests using SELECT ... FOR UPDATE
	lockQuery := `
		SELECT id, requester_pnr, current_berth_id, status 
		FROM swap_requests 
		WHERE id IN ($1, $2) 
		ORDER BY id ASC 
		FOR UPDATE
	`
	rows, err := tx.QueryContext(ctx, lockQuery, firstID, secondID)
	if err != nil {
		return err
	}
	defer rows.Close()

	type swapLock struct {
		pnr     string
		berthID int
		status  string
	}
	locks := make(map[int]swapLock)
	for rows.Next() {
		var id, berthID int
		var pnr, status string
		if err := rows.Scan(&id, &pnr, &berthID, &status); err != nil {
			return err
		}
		locks[id] = swapLock{pnr: pnr, berthID: berthID, status: status}
	}

	if len(locks) != 2 {
		return errors.New("one or both swap requests not found")
	}

	sA, sB := locks[swapIDA], locks[swapIDB]
	if sA.status != "PENDING" && sA.status != "HELD" {
		return fmt.Errorf("%w: swap %d status is %s", ErrSwapInactive, swapIDA, sA.status)
	}
	if sB.status != "PENDING" && sB.status != "HELD" {
		return fmt.Errorf("%w: swap %d status is %s", ErrSwapInactive, swapIDB, sB.status)
	}

	// Step 3: Swap berth allocations on PNR records
	// Passenger A gets Berth B
	if _, err := tx.ExecContext(ctx, `UPDATE pnr_sessions SET berth_id = $1 WHERE pnr_number = $2`, sB.berthID, sA.pnr); err != nil {
		return err
	}
	// Passenger B gets Berth A
	if _, err := tx.ExecContext(ctx, `UPDATE pnr_sessions SET berth_id = $1 WHERE pnr_number = $2`, sA.berthID, sB.pnr); err != nil {
		return err
	}

	// Step 4: Mark swap requests as COMPLETED
	updateStatus := `UPDATE swap_requests SET status = 'COMPLETED', matched_swap_id = $1 WHERE id = $2`
	if _, err := tx.ExecContext(ctx, updateStatus, swapIDB, swapIDA); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, updateStatus, swapIDA, swapIDB); err != nil {
		return err
	}

	// Step 5: Commit transaction atomically
	return tx.Commit()
}
