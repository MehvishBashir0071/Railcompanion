package services

import (
	"context"
	"database/sql"
	"fmt"
	"railcompanion/internal/models"
	"railcompanion/internal/repositories"
	"railcompanion/pkg/bitmask"
	"sort"
	"strconv"
	"strings"
)

// JourneyLeg represents a single train leg in an itinerary
type JourneyLeg struct {
	TrainID        int             `json:"train_id"`
	TrainNumber    string          `json:"train_number"`
	TrainName      string          `json:"train_name"`
	FromStation    *models.Station `json:"from_station"`
	DepartureTime  string          `json:"departure_time"`
	DepartureDay   int             `json:"departure_day"`
	ToStation      *models.Station `json:"to_station"`
	ArrivalTime    string          `json:"arrival_time"`
	ArrivalDay     int             `json:"arrival_day"`
	DistanceKM     int             `json:"distance_km"`
	AvailableSeats int             `json:"available_seats"`
	Status         string          `json:"status"` // "AVAILABLE" or "WAITLIST"
}

// JourneyOption represents a complete travel option (Direct or 2-Hop Split)
type JourneyOption struct {
	Type                 string          `json:"type"` // "DIRECT" or "SPLIT_2_HOP"
	TotalDurationMinutes int             `json:"total_duration_minutes"`
	TotalDistanceKM      int             `json:"total_distance_km"`
	LayoverMinutes       int             `json:"layover_minutes,omitempty"`
	JunctionStation      *models.Station `json:"junction_station,omitempty"`
	Legs                 []JourneyLeg    `json:"legs"`
}

// SplitRouteResponse is the complete search result returned to the client
type SplitRouteResponse struct {
	Origin      *models.Station `json:"origin"`
	Destination *models.Station `json:"destination"`
	JourneyDate string          `json:"journey_date"`
	TotalFound  int             `json:"total_found"`
	Options     []JourneyOption `json:"options"`
}

// SplitRouteService coordinates route pathfinding and bitmask seat checks
type SplitRouteService struct {
	stationRepo *repositories.StationRepository
	trainRepo   *repositories.TrainRepository
	db          *sql.DB
}

func NewSplitRouteService(stationRepo *repositories.StationRepository, trainRepo *repositories.TrainRepository, db *sql.DB) *SplitRouteService {
	return &SplitRouteService{
		stationRepo: stationRepo,
		trainRepo:   trainRepo,
		db:          db,
	}
}

// parseTimeToMinutes converts (dayOffset, "HH:MM") into absolute minutes from journey start
func parseTimeToMinutes(dayOffset int, timeStr string) int {
	parts := strings.Split(strings.TrimSpace(timeStr), ":")
	if len(parts) != 2 {
		return 0
	}
	h, _ := strconv.Atoi(parts[0])
	m, _ := strconv.Atoi(parts[1])
	return (dayOffset * 1440) + (h * 60) + m
}

// calculateLayover computes layover minutes between Train 1 arrival and Train 2 departure
func calculateLayover(arrDay int, arrTime string, depDay int, depTime string) int {
	arrMins := parseTimeToMinutes(arrDay, arrTime)
	depMins := parseTimeToMinutes(depDay, depTime)
	return depMins - arrMins
}

// countAvailableSeats queries berth allocations and checks bitmask availability in < 1µs
func (s *SplitRouteService) countAvailableSeats(ctx context.Context, trainID int, fromIdx, toIdx int, journeyDate string) (int, error) {
	reqMask, err := bitmask.SegmentMask(fromIdx, toIdx)
	if err != nil {
		return 0, err
	}

	// Query all berths for this train and check bitmask availability
	query := `
		SELECT b.id, COALESCE(ba.occupancy_mask, 0)
		FROM berths b
		JOIN coaches c ON b.coach_id = c.id
		LEFT JOIN berth_allocations ba ON b.id = ba.berth_id AND ba.journey_date = $2
		WHERE c.train_id = $1
	`
	rows, err := s.db.QueryContext(ctx, query, trainID, journeyDate)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	availableCount := 0
	for rows.Next() {
		var berthID int
		var mask int64
		if err := rows.Scan(&berthID, &mask); err != nil {
			return 0, err
		}
		// Sub-nanosecond bitwise availability check
		if bitmask.IsAvailable(uint64(mask), reqMask) {
			availableCount++
		}
	}
	return availableCount, rows.Err()
}

// FindRoutes searches for direct and 2-hop split routes between fromCode and toCode
func (s *SplitRouteService) FindRoutes(ctx context.Context, fromCode, toCode, journeyDate string) (*SplitRouteResponse, error) {
	fromStation, err := s.stationRepo.GetStation(ctx, 0, fromCode)
	if err != nil {
		return nil, fmt.Errorf("origin station error: %w", err)
	}
	toStation, err := s.stationRepo.GetStation(ctx, 0, toCode)
	if err != nil {
		return nil, fmt.Errorf("destination station error: %w", err)
	}

	stationCache := make(map[int]*models.Station)
	stationCache[fromStation.ID] = fromStation
	stationCache[toStation.ID] = toStation

	getStationCached := func(id int) (*models.Station, error) {
		if st, ok := stationCache[id]; ok {
			return st, nil
		}
		st, err := s.stationRepo.GetStation(ctx, id, "")
		if err != nil {
			return nil, err
		}
		stationCache[id] = st
		return st, nil
	}

	var options []JourneyOption

	// 1. Direct Routes Search
	directSegs, err := s.trainRepo.FindDirectRoutes(ctx, fromStation.ID, toStation.ID)
	if err == nil {
		for _, seg := range directSegs {
			depMins := parseTimeToMinutes(seg.DepartureDay, seg.DepartureTime)
			arrMins := parseTimeToMinutes(seg.ArrivalDay, seg.ArrivalTime)
			duration := arrMins - depMins

			seats, _ := s.countAvailableSeats(ctx, seg.TrainID, seg.FromStationIdx, seg.ToStationIdx, journeyDate)
			status := "AVAILABLE"
			if seats == 0 {
				status = "WAITLIST"
			}

			leg := JourneyLeg{
				TrainID:        seg.TrainID,
				TrainNumber:    seg.TrainNumber,
				TrainName:      seg.TrainName,
				FromStation:    fromStation,
				DepartureTime:  seg.DepartureTime,
				DepartureDay:   seg.DepartureDay,
				ToStation:      toStation,
				ArrivalTime:    seg.ArrivalTime,
				ArrivalDay:     seg.ArrivalDay,
				DistanceKM:     seg.DistanceKM,
				AvailableSeats: seats,
				Status:         status,
			}

			options = append(options, JourneyOption{
				Type:                 "DIRECT",
				TotalDurationMinutes: duration,
				TotalDistanceKM:      seg.DistanceKM,
				Legs:                 []JourneyLeg{leg},
			})
		}
	}

	// 2. 2-Hop BFS Graph Pathfinding
	allSegs, err := s.trainRepo.GetAllRouteSegments(ctx)
	if err == nil && len(allSegs) > 0 {
		// Build in-memory adjacency list
		adjMap := make(map[int][]repositories.TrainRouteSegment)
		for _, seg := range allSegs {
			adjMap[seg.FromStationID] = append(adjMap[seg.FromStationID], seg)
		}

		// Hop 1: Explore all outgoing edges from origin
		for _, leg1 := range adjMap[fromStation.ID] {
			junctionID := leg1.ToStationID
			if junctionID == toStation.ID {
				continue // Skip direct (already captured)
			}

			// Hop 2: Explore all outgoing edges from junction station
			for _, leg2 := range adjMap[junctionID] {
				if leg2.ToStationID != toStation.ID {
					continue
				}

				// Enforce Layover Window Constraint: 60m <= layover <= 360m (1hr to 6hrs)
				layover := calculateLayover(leg1.ArrivalDay, leg1.ArrivalTime, leg2.DepartureDay, leg2.DepartureTime)
				if layover < 60 || layover > 360 {
					continue
				}

				junctionStation, err := getStationCached(junctionID)
				if err != nil {
					continue
				}

				// Check seats for both legs
				seats1, _ := s.countAvailableSeats(ctx, leg1.TrainID, leg1.FromStationIdx, leg1.ToStationIdx, journeyDate)
				status1 := "AVAILABLE"
				if seats1 == 0 {
					status1 = "WAITLIST"
				}

				seats2, _ := s.countAvailableSeats(ctx, leg2.TrainID, leg2.FromStationIdx, leg2.ToStationIdx, journeyDate)
				status2 := "AVAILABLE"
				if seats2 == 0 {
					status2 = "WAITLIST"
				}

				depStart := parseTimeToMinutes(leg1.DepartureDay, leg1.DepartureTime)
				arrEnd := parseTimeToMinutes(leg2.ArrivalDay, leg2.ArrivalTime)
				totalDuration := arrEnd - depStart

				jLeg1 := JourneyLeg{
					TrainID:        leg1.TrainID,
					TrainNumber:    leg1.TrainNumber,
					TrainName:      leg1.TrainName,
					FromStation:    fromStation,
					DepartureTime:  leg1.DepartureTime,
					DepartureDay:   leg1.DepartureDay,
					ToStation:      junctionStation,
					ArrivalTime:    leg1.ArrivalTime,
					ArrivalDay:     leg1.ArrivalDay,
					DistanceKM:     leg1.DistanceKM,
					AvailableSeats: seats1,
					Status:         status1,
				}

				jLeg2 := JourneyLeg{
					TrainID:        leg2.TrainID,
					TrainNumber:    leg2.TrainNumber,
					TrainName:      leg2.TrainName,
					FromStation:    junctionStation,
					DepartureTime:  leg2.DepartureTime,
					DepartureDay:   leg2.DepartureDay,
					ToStation:      toStation,
					ArrivalTime:    leg2.ArrivalTime,
					ArrivalDay:     leg2.ArrivalDay,
					DistanceKM:     leg2.DistanceKM,
					AvailableSeats: seats2,
					Status:         status2,
				}

				options = append(options, JourneyOption{
					Type:                 "SPLIT_2_HOP",
					TotalDurationMinutes: totalDuration,
					TotalDistanceKM:      leg1.DistanceKM + leg2.DistanceKM,
					LayoverMinutes:       layover,
					JunctionStation:      junctionStation,
					Legs:                 []JourneyLeg{jLeg1, jLeg2},
				})
			}
		}
	}

	// Sort options: options with AVAILABLE seats rank higher; then by fastest duration
	sort.Slice(options, func(i, j int) bool {
		availI := allSeatsAvailable(options[i])
		availJ := allSeatsAvailable(options[j])
		if availI != availJ {
			return availI // Show available options first!
		}
		return options[i].TotalDurationMinutes < options[j].TotalDurationMinutes
	})

	return &SplitRouteResponse{
		Origin:      fromStation,
		Destination: toStation,
		JourneyDate: journeyDate,
		TotalFound:  len(options),
		Options:     options,
	}, nil
}

func allSeatsAvailable(opt JourneyOption) bool {
	for _, leg := range opt.Legs {
		if leg.Status != "AVAILABLE" {
			return false
		}
	}
	return true
}
