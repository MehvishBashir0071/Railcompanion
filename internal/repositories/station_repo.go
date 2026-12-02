package repositories

import (
	"context"
	"database/sql"
	"errors"
	"railcompanion/internal/models"
	"strings"
)

var (
	ErrStationNotFound = errors.New("station not found")
)

// Single source of truth for the station projection query
const baseStationSelect = `
	SELECT id, code, name, COALESCE(latitude, 0), COALESCE(longitude, 0)
	FROM stations
`

// StationRepository defines database operations for railway stations
type StationRepository struct {
	db *sql.DB
}

func NewStationRepository(db *sql.DB) *StationRepository {
	return &StationRepository{db: db}
}

// scanStation is a reusable scanner that eliminates all repetitive scanning logic
func scanStation(scanner interface{ Scan(dest ...any) error }) (*models.Station, error) {
	var s models.Station
	if err := scanner.Scan(&s.ID, &s.Code, &s.Name, &s.Latitude, &s.Longitude); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrStationNotFound
		}
		return nil, err
	}
	return &s, nil
}

// GetAll returns all railway stations sorted alphabetically by code
func (r *StationRepository) GetAll(ctx context.Context) ([]models.Station, error) {
	query := baseStationSelect + " ORDER BY code ASC"
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var stations []models.Station
	for rows.Next() {
		s, err := scanStation(rows)
		if err != nil {
			return nil, err
		}
		stations = append(stations, *s)
	}
	return stations, rows.Err()
}

// GetStation is a unified finder: lookup by ID (if id > 0) or by Code (if code != "")
// Hits the B-Tree primary index in O(log N) with zero SQL function overhead
func (r *StationRepository) GetStation(ctx context.Context, id int, code string) (*models.Station, error) {
	var query string
	var arg any

	if id > 0 {
		query = baseStationSelect + " WHERE id = $1"
		arg = id
	} else {
		query = baseStationSelect + " WHERE code = $1"
		arg = strings.ToUpper(strings.TrimSpace(code))
	}

	return scanStation(r.db.QueryRowContext(ctx, query, arg))
}
