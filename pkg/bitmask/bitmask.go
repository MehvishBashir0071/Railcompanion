package bitmask

import (
	"errors"
	"fmt"
)

var (
	ErrInvalidRange = errors.New("bitmask: invalid station range")
)

// SegmentMask generates a uint64 bitmask for a station range [startIdx, endIdx).
// Station index 0 represents the source terminal, up to max index 64.
// Bits startIdx to endIdx-1 are set to 1.
func SegmentMask(startIdx, endIdx int) (uint64, error) {
	if startIdx < 0 || endIdx > 64 || startIdx >= endIdx {
		return 0, fmt.Errorf("%w: start=%d, end=%d (must be 0 <= start < end <= 64)", ErrInvalidRange, startIdx, endIdx)
	}
	length := endIdx - startIdx
	if length == 64 {
		return ^uint64(0), nil
	}
	return ((uint64(1) << length) - 1) << uint(startIdx), nil
}

// IsAvailable checks if the berth is unallocated during the requested segment.
// Returns true if there are zero conflicting station hops.
func IsAvailable(seatMask, reqMask uint64) bool {
	return (seatMask & reqMask) == 0
}

// Occupy marks the requested segment as booked on the given seat bitmask.
func Occupy(seatMask, reqMask uint64) uint64 {
	return seatMask | reqMask
}

// Release frees the given segment from the seat bitmask.
func Release(seatMask, reqMask uint64) uint64 {
	return seatMask & ^reqMask
}

// StationOccupied returns true if the seat is occupied between stationIdx and stationIdx+1.
func StationOccupied(seatMask uint64, stationIdx int) bool {
	if stationIdx < 0 || stationIdx >= 64 {
		return false
	}
	return (seatMask & (uint64(1) << uint(stationIdx))) != 0
}
