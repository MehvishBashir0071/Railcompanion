package bitmask_test

import (
	"railcompanion/pkg/bitmask"
	"testing"
)

func TestSegmentMask(t *testing.T) {
	tests := []struct {
		name     string
		start    int
		end      int
		expected uint64
		hasErr   bool
	}{
		{"Single hop 0->1", 0, 1, 0x1, false},
		{"Two hops 0->2", 0, 2, 0x3, false},
		{"Mid route 3->5", 3, 5, 0x18, false}, // bits 3 and 4: (1<<3)|(1<<4) = 8 + 16 = 24 (0x18)
		{"Full 64 hops", 0, 64, ^uint64(0), false},
		{"Invalid start < 0", -1, 5, 0, true},
		{"Invalid end > 64", 0, 65, 0, true},
		{"Invalid start >= end", 5, 5, 0, true},
		{"Invalid start > end", 10, 5, 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mask, err := bitmask.SegmentMask(tt.start, tt.end)
			if (err != nil) != tt.hasErr {
				t.Fatalf("expected error: %v, got: %v", tt.hasErr, err)
			}
			if !tt.hasErr && mask != tt.expected {
				t.Fatalf("expected mask: 0x%x, got: 0x%x", tt.expected, mask)
			}
		})
	}
}

func TestAvailabilityAndOccupy(t *testing.T) {
	// Seat currently booked from station 0 to 5 (bits 0,1,2,3,4)
	seatMask, err := bitmask.SegmentMask(0, 5)
	if err != nil {
		t.Fatal(err)
	}

	// Request A: 2 to 4 (conflicts with 0->5)
	reqA, _ := bitmask.SegmentMask(2, 4)
	if bitmask.IsAvailable(seatMask, reqA) {
		t.Errorf("expected conflict for segment 2->4 against 0->5")
	}

	// Request B: 5 to 10 (immediately adjacent, passenger enters right when previous leaves)
	reqB, _ := bitmask.SegmentMask(5, 10)
	if !bitmask.IsAvailable(seatMask, reqB) {
		t.Errorf("expected 5->10 to be available adjacent to 0->5")
	}

	// Occupy 5->10
	seatMask = bitmask.Occupy(seatMask, reqB)

	// Now check station 0 to 10 is occupied
	fullReq, _ := bitmask.SegmentMask(0, 10)
	if seatMask != fullReq {
		t.Errorf("expected combined mask 0x%x, got 0x%x", fullReq, seatMask)
	}

	// Release 0->5
	reqRelease, _ := bitmask.SegmentMask(0, 5)
	seatMask = bitmask.Release(seatMask, reqRelease)
	if seatMask != reqB {
		t.Errorf("expected seatMask to equal reqB (0x%x), got 0x%x", reqB, seatMask)
	}
}

// BenchmarkIsAvailable demonstrates sub-nanosecond availability verification
func BenchmarkIsAvailable(b *testing.B) {
	seatMask, _ := bitmask.SegmentMask(0, 20)
	reqMask, _ := bitmask.SegmentMask(20, 45)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = bitmask.IsAvailable(seatMask, reqMask)
	}
}

// BenchmarkCoachAvailability scans all 72 berths in a standard Indian Railways coach
func BenchmarkCoachAvailability(b *testing.B) {
	var coach [72]uint64
	for i := 0; i < 72; i++ {
		// Mock various booked segments
		coach[i], _ = bitmask.SegmentMask(i%10, (i%10)+15)
	}
	reqMask, _ := bitmask.SegmentMask(25, 40)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		found := -1
		for seatIdx := 0; seatIdx < 72; seatIdx++ {
			if bitmask.IsAvailable(coach[seatIdx], reqMask) {
				found = seatIdx
				break
			}
		}
		_ = found
	}
}
