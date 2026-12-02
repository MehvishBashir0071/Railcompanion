package models

import "time"

// Coach represents a passenger railway carriage
type Coach struct {
	ID          int    `json:"id" db:"id"`
	TrainID     int    `json:"train_id" db:"train_id"`
	CoachNumber string `json:"coach_number" db:"coach_number"` // "S1", "B1"
	CoachClass  string `json:"coach_class" db:"coach_class"`   // "SL", "3A", "2A", "1A"
	TotalBerths int    `json:"total_berths" db:"total_berths"`
}

// Berth represents a physical seat/sleeping berth inside a coach
type Berth struct {
	ID          int    `json:"id" db:"id"`
	CoachID     int    `json:"coach_id" db:"coach_id"`
	CoachNumber string `json:"coach_number,omitempty" db:"coach_number"`
	CoachClass  string `json:"coach_class,omitempty" db:"coach_class"`
	BerthNumber int    `json:"berth_number" db:"berth_number"`
	BerthType   string `json:"berth_type" db:"berth_type"` // 'LB', 'MB', 'UB', 'SL', 'SU'
	CabinNumber int    `json:"cabin_number" db:"cabin_number"`
}

// BerthAllocation holds the 64-bit occupancy bitmask for a berth on a specific date
type BerthAllocation struct {
	ID            int       `json:"id" db:"id"`
	BerthID       int       `json:"berth_id" db:"berth_id"`
	JourneyDate   string    `json:"journey_date" db:"journey_date"`
	OccupancyMask int64     `json:"occupancy_mask" db:"occupancy_mask"`
	UpdatedAt     time.Time `json:"updated_at" db:"updated_at"`
}

// PNRSession represents an active passenger ticket booking
type PNRSession struct {
	ID              int       `json:"id" db:"id"`
	PNRNumber       string    `json:"pnr_number" db:"pnr_number"`
	TrainID         int       `json:"train_id" db:"train_id"`
	FromStationID   int       `json:"from_station_id" db:"from_station_id"`
	ToStationID     int       `json:"to_station_id" db:"to_station_id"`
	JourneyDate     string    `json:"journey_date" db:"journey_date"`
	PassengerName   string    `json:"passenger_name" db:"passenger_name"`
	PassengerAge    int       `json:"passenger_age" db:"passenger_age"`
	PassengerGender string    `json:"passenger_gender" db:"passenger_gender"`
	CoachID         int       `json:"coach_id" db:"coach_id"`
	CoachNumber     string    `json:"coach_number,omitempty" db:"coach_number"`
	CoachClass      string    `json:"coach_class,omitempty" db:"coach_class"`
	BerthID         int       `json:"berth_id" db:"berth_id"`
	BerthNumber     int       `json:"berth_number,omitempty" db:"berth_number"`
	BerthType       string    `json:"berth_type,omitempty" db:"berth_type"`
	CurrentStatus   string    `json:"current_status" db:"current_status"`
	CreatedAt       time.Time `json:"created_at" db:"created_at"`
}
