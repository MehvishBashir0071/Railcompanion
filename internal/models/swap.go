package models

import "time"

// SwapRequest represents a passenger's request to exchange berths
type SwapRequest struct {
	ID                 int        `json:"id" db:"id"`
	RequesterPNR       string     `json:"requester_pnr" db:"requester_pnr"`
	PassengerName      string     `json:"passenger_name,omitempty" db:"passenger_name"`
	PassengerAge       int        `json:"passenger_age,omitempty" db:"passenger_age"`
	CoachNumber        string     `json:"coach_number,omitempty" db:"coach_number"`
	CoachClass         string     `json:"coach_class" db:"coach_class"`
	CurrentBerthID     int        `json:"current_berth_id" db:"current_berth_id"`
	CurrentBerthNumber int        `json:"current_berth_number,omitempty" db:"current_berth_number"`
	CurrentBerthType   string     `json:"current_berth_type" db:"current_berth_type"`
	PreferredBerthType string     `json:"preferred_berth_type" db:"preferred_berth_type"`
	Reason             string     `json:"reason" db:"reason"` // "SENIOR_CITIZEN", "MEDICAL", "FAMILY", "PERSONAL"
	Status             string     `json:"status" db:"status"` // "PENDING", "HELD", "COMPLETED", "EXPIRED", "CANCELLED"
	MatchedSwapID      *int       `json:"matched_swap_id,omitempty" db:"matched_swap_id"`
	CreatedAt          time.Time  `json:"created_at" db:"created_at"`
	ExpiresAt          time.Time  `json:"expires_at" db:"expires_at"`
}

// SwapMatchResult represents a match found by the BerthSwap service (2-way or 3-way cycle)
type SwapMatchResult struct {
	Type     string        `json:"type"` // "BILATERAL_2_WAY" or "CIRCULAR_3_WAY"
	Requests []SwapRequest `json:"requests"`
	HoldKey  string        `json:"hold_key,omitempty"` // Redis 5-min TTL lock lease
}
