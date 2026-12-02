package models

// Train represents a train service
type Train struct {
	ID              int    `json:"id" db:"id"`
	TrainNumber     string `json:"train_number" db:"train_number"`
	Name            string `json:"name" db:"name"`
	SourceStationID int    `json:"source_station_id" db:"source_station_id"`
	DestStationID   int    `json:"dest_station_id" db:"dest_station_id"`
}

// ScheduleStation represents a scheduled station stop along a train's route
type ScheduleStation struct {
	ID            int    `json:"id" db:"id"`
	TrainID       int    `json:"train_id" db:"train_id"`
	StationID     int    `json:"station_id" db:"station_id"`
	StationCode   string `json:"station_code,omitempty" db:"station_code"`
	StationName   string `json:"station_name,omitempty" db:"station_name"`
	StationIdx    int    `json:"station_idx" db:"station_idx"` // 0 to 63 mapped to uint64 bitmask
	DistanceKM    int    `json:"distance_km" db:"distance_km"`
	ArrivalTime   string `json:"arrival_time" db:"arrival_time"`
	DepartureTime string `json:"departure_time" db:"departure_time"`
	DayOffset     int    `json:"day_offset" db:"day_offset"`
}
