package cache_test

import (
	"context"
	"railcompanion/internal/cache"
	"testing"
	"time"
)

func TestCoachPriorityQueue(t *testing.T) {
	rdb, err := cache.InitRedis("localhost:6379")
	if err != nil {
		t.Fatalf("Failed to connect to Redis: %v", err)
	}
	defer rdb.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	pq := cache.NewPriorityQueue(rdb)

	// Clean test keys
	_ = rdb.Del(ctx, "tickets:coach:B1", "tickets:coach:B2", "tickets:escalated:train:18102").Err()

	// 1. Enqueue tickets for Coach B1 (Akash's coach)
	_ = pq.EnqueueCoachTicket(ctx, "B1", "TICK-CLN-01", 20.0)  // Low priority
	_ = pq.EnqueueCoachTicket(ctx, "B1", "TICK-MED-02", 100.0) // Critical emergency

	// 2. Enqueue ticket for Coach B2 (Suresh's coach)
	_ = pq.EnqueueCoachTicket(ctx, "B2", "TICK-ELE-03", 40.0) // Medium priority

	// 3. Verify Coach B1 tickets (Akash's dashboard)
	b1Tickets, err := pq.GetCoachTickets(ctx, "B1", 10)
	if err != nil {
		t.Fatalf("GetCoachTickets B1 failed: %v", err)
	}
	if len(b1Tickets) != 2 {
		t.Fatalf("Expected 2 tickets in B1, got %d", len(b1Tickets))
	}

	// Medical Emergency MUST float to index 0 (Top Priority)
	if b1Tickets[0].TicketNumber != "TICK-MED-02" || b1Tickets[0].Score != 100.0 {
		t.Fatalf("Expected TICK-MED-02 to be highest priority, got %+v", b1Tickets[0])
	}
	if b1Tickets[1].TicketNumber != "TICK-CLN-01" || b1Tickets[1].Score != 20.0 {
		t.Fatalf("Expected TICK-CLN-01 to be second, got %+v", b1Tickets[1])
	}
	t.Logf("Coach B1 Queue Verified: 1st: %s (Score %.0f), 2nd: %s (Score %.0f)",
		b1Tickets[0].TicketNumber, b1Tickets[0].Score,
		b1Tickets[1].TicketNumber, b1Tickets[1].Score,
	)

	// 4. Verify Coach B2 tickets (Suresh's dashboard) - STRICT ISOLATION
	b2Tickets, err := pq.GetCoachTickets(ctx, "B2", 10)
	if err != nil {
		t.Fatalf("GetCoachTickets B2 failed: %v", err)
	}
	if len(b2Tickets) != 1 || b2Tickets[0].TicketNumber != "TICK-ELE-03" {
		t.Fatalf("Expected only TICK-ELE-03 in B2, got %+v", b2Tickets)
	}
	t.Logf("Coach B2 Queue Verified: Only contains B2 ticket: %s (Score %.0f)",
		b2Tickets[0].TicketNumber, b2Tickets[0].Score,
	)

	// 5. Test Escalation to Head TTE
	err = pq.EnqueueEscalation(ctx, 18102, "TICK-MED-02", 100.0)
	if err != nil {
		t.Fatalf("EnqueueEscalation failed: %v", err)
	}
	escalated, err := pq.GetEscalations(ctx, 18102, 10)
	if err != nil || len(escalated) != 1 || escalated[0].TicketNumber != "TICK-MED-02" {
		t.Fatalf("Escalation failed or ticket missing from Head TTE queue: %+v", escalated)
	}
	t.Logf("Head TTE Escalation Queue Verified: Found %s (Score %.0f)",
		escalated[0].TicketNumber, escalated[0].Score,
	)

	// 6. Test Removal upon Resolution
	_ = pq.RemoveTicket(ctx, "B1", "TICK-MED-02")
	afterRemoval, _ := pq.GetCoachTickets(ctx, "B1", 10)
	if len(afterRemoval) != 1 || afterRemoval[0].TicketNumber != "TICK-CLN-01" {
		t.Fatalf("Ticket not removed properly from B1 queue: %+v", afterRemoval)
	}
	t.Log("Ticket removal upon resolution verified successfully!")
}
