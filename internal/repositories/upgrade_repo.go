package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"railcompanion/internal/models"
	"railcompanion/pkg/bitmask"
	"strings"
)

var (
	ErrBerthOccupied = errors.New("target berth is no longer vacant for the requested journey slice")
)

// CandidateVacantBerth holds berth details and its 64-bit occupancy mask
type CandidateVacantBerth struct {
	BerthID       int    `json:"berth_id"`
	CoachID       int    `json:"coach_id"`
	CoachNumber   string `json:"coach_number"`
	CoachClass    string `json:"coach_class"`
	BerthNumber   int    `json:"berth_number"`
	BerthType     string `json:"berth_type"`
	CabinNumber   int    `json:"cabin_number"`
	OccupancyMask int64  `json:"occupancy_mask"`
}

type UpgradeRepository struct {
	db *sql.DB
}

func NewUpgradeRepository(db *sql.DB) *UpgradeRepository {
	return &UpgradeRepository{db: db}
}

// GetCandidateBerthsByClass fetches all berths in target coach class with their occupancy bitmasks
func (r *UpgradeRepository) GetCandidateBerthsByClass(ctx context.Context, trainID int, targetClass, journeyDate string) ([]CandidateVacantBerth, error) {
	query := `
		SELECT 
			b.id, b.coach_id, c.coach_number, c.coach_class,
			b.berth_number, b.berth_type, b.cabin_number,
			COALESCE(ba.occupancy_mask, 0) AS occupancy_mask
		FROM berths b
		JOIN coaches c ON b.coach_id = c.id
		LEFT JOIN berth_allocations ba ON b.id = ba.berth_id AND ba.journey_date = $3
		WHERE c.train_id = $1 AND c.coach_class = $2
		ORDER BY c.coach_number ASC, b.berth_number ASC
	`
	rows, err := r.db.QueryContext(ctx, query, trainID, strings.ToUpper(strings.TrimSpace(targetClass)), journeyDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var candidates []CandidateVacantBerth
	for rows.Next() {
		var cb CandidateVacantBerth
		if err := rows.Scan(
			&cb.BerthID, &cb.CoachID, &cb.CoachNumber, &cb.CoachClass,
			&cb.BerthNumber, &cb.BerthType, &cb.CabinNumber,
			&cb.OccupancyMask,
		); err != nil {
			return nil, err
		}
		candidates = append(candidates, cb)
	}
	return candidates, rows.Err()
}

// ExecuteAtomicUpgrade performs the 1-click seat upgrade inside an ACID transaction with row locks
func (r *UpgradeRepository) ExecuteAtomicUpgrade(ctx context.Context, pnrNumber string, newBerthID, fromIdx, toIdx int, journeyDate string) (*models.PNRSession, error) {
	reqMask, err := bitmask.SegmentMask(fromIdx, toIdx)
	if err != nil {
		return nil, err
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// 1. Lock the passenger's PNR session row
	var pnr models.PNRSession
	pnrQuery := `
		SELECT id, pnr_number, train_id, from_station_id, to_station_id, coach_id, berth_id, current_status
		FROM pnr_sessions
		WHERE pnr_number = $1
		FOR UPDATE
	`
	if err := tx.QueryRowContext(ctx, pnrQuery, pnrNumber).Scan(
		&pnr.ID, &pnr.PNRNumber, &pnr.TrainID, &pnr.FromStationID, &pnr.ToStationID,
		&pnr.CoachID, &pnr.BerthID, &pnr.CurrentStatus,
	); err != nil {
		return nil, fmt.Errorf("failed to lock PNR session: %w", err)
	}

	oldBerthID := pnr.BerthID

	// 2. Lock the target new berth row in coaches/berths table
	var newCoachID int
	if err := tx.QueryRowContext(ctx, `SELECT coach_id FROM berths WHERE id = $1 FOR UPDATE`, newBerthID).Scan(&newCoachID); err != nil {
		return nil, fmt.Errorf("new berth not found: %w", err)
	}

	// 3. Check and lock target berth's allocation
	var newOccupancyMask int64
	allocQuery := `
		SELECT occupancy_mask 
		FROM berth_allocations 
		WHERE berth_id = $1 AND journey_date = $2 
		FOR UPDATE
	`
	err = tx.QueryRowContext(ctx, allocQuery, newBerthID, journeyDate).Scan(&newOccupancyMask)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	// Sub-nanosecond bitwise collision check under row lock!
	if !bitmask.IsAvailable(uint64(newOccupancyMask), reqMask) {
		return nil, ErrBerthOccupied
	}

	// 4. Occupy the new berth for this segment
	updatedNewMask := bitmask.Occupy(uint64(newOccupancyMask), reqMask)
	upsertNewAlloc := `
		INSERT INTO berth_allocations (berth_id, journey_date, occupancy_mask)
		VALUES ($1, $2, $3)
		ON CONFLICT (berth_id, journey_date) 
		DO UPDATE SET occupancy_mask = EXCLUDED.occupancy_mask, updated_at = NOW()
	`
	if _, err := tx.ExecContext(ctx, upsertNewAlloc, newBerthID, journeyDate, int64(updatedNewMask)); err != nil {
		return nil, err
	}

	// 5. Release the old berth for this segment (so someone else can get it!)
	var oldOccupancyMask int64
	_ = tx.QueryRowContext(ctx, `SELECT occupancy_mask FROM berth_allocations WHERE berth_id = $1 AND journey_date = $2 FOR UPDATE`, oldBerthID, journeyDate).Scan(&oldOccupancyMask)
	updatedOldMask := bitmask.Release(uint64(oldOccupancyMask), reqMask)
	_, _ = tx.ExecContext(ctx, `UPDATE berth_allocations SET occupancy_mask = $1, updated_at = NOW() WHERE berth_id = $2 AND journey_date = $3`, int64(updatedOldMask), oldBerthID, journeyDate)

	// 6. Update PNR record to point to new coach and new berth
	updatePNR := `
		UPDATE pnr_sessions 
		SET coach_id = $1, berth_id = $2, current_status = 'UPGRADED'
		WHERE pnr_number = $3
	`
	if _, err := tx.ExecContext(ctx, updatePNR, newCoachID, newBerthID, pnrNumber); err != nil {
		return nil, err
	}

	// 7. Commit transaction atomically
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	// Re-fetch enriched updated PNR details
	return r.getEnrichedPNR(ctx, pnrNumber)
}

func (r *UpgradeRepository) getEnrichedPNR(ctx context.Context, pnr string) (*models.PNRSession, error) {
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
	var journeyDate string
	err := r.db.QueryRowContext(ctx, query, pnr).Scan(
		&s.ID, &s.PNRNumber, &s.TrainID, &s.FromStationID, &s.ToStationID,
		&journeyDate, &s.PassengerName, &s.PassengerAge, &s.PassengerGender,
		&s.CoachID, &s.CoachNumber, &s.CoachClass,
		&s.BerthID, &s.BerthNumber, &s.BerthType,
		&s.CurrentStatus, &s.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	s.JourneyDate = journeyDate
	return &s, nil
}
