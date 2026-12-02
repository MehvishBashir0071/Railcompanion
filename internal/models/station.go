package models

// Station represents a physical railway station
type Station struct {
	ID        int     `json:"id" db:"id"`
	Code      string  `json:"code" db:"code"`
	Name      string  `json:"name" db:"name"`
	Latitude  float64 `json:"latitude,omitempty" db:"latitude"`
	Longitude float64 `json:"longitude,omitempty" db:"longitude"`
}
