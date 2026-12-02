package repositories

import (
	"context"
	"database/sql"
)

// TrainRouteSegment represents a direct travel segment on a specific train
type TrainRouteSegment struct {
	TrainID        int    `json:"train_id"`
	TrainNumber    string `json:"train_number"`
	TrainName      string `json:"train_name"`
	FromStationID  int    `json:"from_station_id"`
	FromStationIdx int    `json:"from_station_idx"` // uint64 bit position for departure
	DepartureTime  string `json:"departure_time"`
	DepartureDay   int    `json:"departure_day"`
	ToStationID    int    `json:"to_station_id"`
	ToStationIdx   int    `json:"to_station_idx"` // uint64 bit position for arrival
	ArrivalTime    string `json:"arrival_time"`
	ArrivalDay     int    `json:"arrival_day"`
	DistanceKM     int    `json:"distance_km"`
}

// TrainRepository handles database queries for trains and schedule timetables
type TrainRepository struct {
	db *sql.DB
}

func NewTrainRepository(db *sql.DB) *TrainRepository {
	return &TrainRepository{db: db}
}

// FindDirectRoutes returns all trains running directly from fromStationID to toStationID
// Uses single-join B-Tree index lookup in < 1ms
func (r *TrainRepository) FindDirectRoutes(ctx context.Context, fromStationID, toStationID int) ([]TrainRouteSegment, error) {
	query := `
		SELECT 
			t.id, t.train_number, t.name,
			s1.station_idx, s1.departure_time, s1.day_offset,
			s2.station_idx, s2.arrival_time, s2.day_offset,
			(s2.distance_km - s1.distance_km) AS distance_km
		FROM trains t
		JOIN train_schedule_stations s1 ON t.id = s1.train_id AND s1.station_id = $1
		JOIN train_schedule_stations s2 ON t.id = s2.train_id AND s2.station_id = $2
		WHERE s1.station_idx < s2.station_idx
		ORDER BY s1.departure_time ASC
	`
	rows, err := r.db.QueryContext(ctx, query, fromStationID, toStationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var segments []TrainRouteSegment
	for rows.Next() {
		var seg TrainRouteSegment
		seg.FromStationID = fromStationID
		seg.ToStationID = toStationID
		if err := rows.Scan(
			&seg.TrainID, &seg.TrainNumber, &seg.TrainName,
			&seg.FromStationIdx, &seg.DepartureTime, &seg.DepartureDay,
			&seg.ToStationIdx, &seg.ArrivalTime, &seg.ArrivalDay,
			&seg.DistanceKM,
		); err != nil {
			return nil, err
		}
		segments = append(segments, seg)
	}

	return segments, rows.Err()
}

// GetAllRouteSegments retrieves all valid forward station-pair segments across all trains
// This allows the SplitRoute 2-Hop BFS graph pathfinder to build the graph in RAM
func (r *TrainRepository) GetAllRouteSegments(ctx context.Context) ([]TrainRouteSegment, error) {
	query := `
		SELECT 
			t.id, t.train_number, t.name,
			s1.station_id, s1.station_idx, s1.departure_time, s1.day_offset,
			s2.station_id, s2.station_idx, s2.arrival_time, s2.day_offset,
			(s2.distance_km - s1.distance_km) AS distance_km
		FROM trains t
		JOIN train_schedule_stations s1 ON t.id = s1.train_id
		JOIN train_schedule_stations s2 ON t.id = s2.train_id
		WHERE s1.station_idx < s2.station_idx
	`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var segments []TrainRouteSegment
	for rows.Next() {
		var seg TrainRouteSegment
		if err := rows.Scan(
			&seg.TrainID, &seg.TrainNumber, &seg.TrainName,
			&seg.FromStationID, &seg.FromStationIdx, &seg.DepartureTime, &seg.DepartureDay,
			&seg.ToStationID, &seg.ToStationIdx, &seg.ArrivalTime, &seg.ArrivalDay,
			&seg.DistanceKM,
		); err != nil {
			return nil, err
		}
		segments = append(segments, seg)
	}

	return segments, rows.Err()
}
