package services_test

import (
	"context"
	"errors"
	"fmt"
	"railcompanion/internal/cache"
	"railcompanion/internal/repositories"
	"railcompanion/internal/services"
	"testing"
	"time"
)

func TestCoachAssistServiceAndWatchdog(t *testing.T) {
	connStr := "postgres://postgres:postgres@localhost:5432/railcompanion?sslmode=disable"
	db, err := repositories.InitDB(connStr)
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	rdb, err := cache.InitRedis("localhost:6379")
	if err != nil {
		t.Fatalf("Failed to connect to Redis: %v", err)
	}
	defer rdb.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	resetDB := func() {
		_, _ = db.Exec(`
			UPDATE pnr_sessions SET coach_id = 1, berth_id = 3, current_status = 'CONFIRMED' WHERE pnr_number = '2819482014';
			UPDATE pnr_sessions SET coach_id = 1, berth_id = 1, current_status = 'CONFIRMED' WHERE pnr_number = '4910284719';
			UPDATE pnr_sessions SET coach_id = 1, berth_id = 2, current_status = 'CONFIRMED' WHERE pnr_number = '8291038472';
			DELETE FROM swap_requests;
			DELETE FROM service_tickets;
			DELETE FROM berth_allocations;
			INSERT INTO berth_allocations (berth_id, journey_date, occupancy_mask) VALUES 
			(3, '2026-11-28', 32767),
			(1, '2026-11-28', 120),
			(2, '2026-11-28', 992)
			ON CONFLICT (berth_id, journey_date) DO UPDATE SET occupancy_mask = EXCLUDED.occupancy_mask;
		`)
		_ = rdb.FlushDB(ctx).Err()
	}
	resetDB()
	defer resetDB()

	assistanceRepo := repositories.NewAssistanceRepository(db)
	berthRepo := repositories.NewBerthRepository(db)
	pq := cache.NewPriorityQueue(rdb)

	svc := services.NewCoachAssistService(assistanceRepo, berthRepo, pq)

	// 1. Test Women's Safety Alert (Auto-assignment to RPF Police Escort, Score 95)
	t.Run("Women Safety Alert (Auto-Assign to RPF)", func(t *testing.T) {
		ticket, err := svc.CreateAssistanceRequest(
			ctx,
			"8291038472", // Priya Singh (Coach S1 Berth 2)
			"WOMEN_SAFETY_ALERT",
			"Suspicious individual harassing female passengers near door",
		)
		if err != nil {
			t.Fatalf("CreateAssistanceRequest failed: %v", err)
		}

		if ticket.Priority != "CRITICAL" {
			t.Fatalf("Expected CRITICAL priority, got %s", ticket.Priority)
		}
		if ticket.AssignedStaffRole != "RPF_POLICE_ESCORT" {
			t.Fatalf("Expected RPF_POLICE_ESCORT, got %s", ticket.AssignedStaffRole)
		}
		if ticket.Status != "ASSIGNED" {
			t.Fatalf("Expected status ASSIGNED immediately, got %s", ticket.Status)
		}
		t.Logf("Created Women Safety Alert %s: Auto-assigned to %s (%s)",
			ticket.TicketNumber, ticket.AssignedStaffID, ticket.AssignedStaffRole,
		)

		// Verify Coach S1 Queue contains it with Score 95
		s1Queue, err := svc.GetCoachQueue(ctx, "S1")
		if err != nil || len(s1Queue) == 0 {
			t.Fatalf("Ticket not found in S1 queue: %v", err)
		}
		if s1Queue[0].TicketNumber != ticket.TicketNumber || s1Queue[0].Score != 95.0 {
			t.Fatalf("Expected top ticket to be %s with score 95, got %+v", ticket.TicketNumber, s1Queue[0])
		}
		t.Logf("Verified in Coach S1 Redis Priority Queue at position 0 with Score %.0f", s1Queue[0].Score)
	})

	// 2. Test FSM Status Transitions (ASSIGNED -> IN_PROGRESS -> RESOLVED)
	t.Run("FSM State Transitions", func(t *testing.T) {
		ticket, err := svc.CreateAssistanceRequest(
			ctx,
			"4910284719", // Ankit Verma
			"ELECTRICAL_HAZARD",
			"Mobile charging point sparking in bay 1",
		)
		if err != nil {
			t.Fatalf("Create request failed: %v", err)
		}

		// Test Invalid Transition: ASSIGNED -> IN_PROGRESS directly (Disallowed!)
		_, err = svc.TransitionStatus(ctx, ticket.TicketNumber, "IN_PROGRESS", "")
		if !errors.Is(err, services.ErrInvalidStateTransition) {
			t.Fatalf("Expected ErrInvalidStateTransition, got %v", err)
		}
		t.Log("Edge case verified: Direct jump from ASSIGNED to IN_PROGRESS was blocked by FSM!")

		// Valid Step 1: ASSIGNED -> OPEN
		t0, err := svc.TransitionStatus(ctx, ticket.TicketNumber, "OPEN", "ELEC_01")
		if err != nil || t0.Status != "OPEN" {
			t.Fatalf("Transition to OPEN failed: %v", err)
		}
		t.Logf("Ticket %s moved to OPEN", t0.TicketNumber)

		// Valid Step 2: OPEN -> IN_PROGRESS
		t1, err := svc.TransitionStatus(ctx, ticket.TicketNumber, "IN_PROGRESS", "ELEC_01")
		if err != nil || t1.Status != "IN_PROGRESS" {
			t.Fatalf("Transition to IN_PROGRESS failed: %v", err)
		}
		t.Logf("Ticket %s moved to IN_PROGRESS", t1.TicketNumber)

		// Valid Step 2: IN_PROGRESS -> RESOLVED
		t2, err := svc.TransitionStatus(ctx, ticket.TicketNumber, "RESOLVED", "ELEC_01")
		if err != nil || t2.Status != "RESOLVED" {
			t.Fatalf("Transition to RESOLVED failed: %v", err)
		}
		t.Logf("Ticket %s moved to RESOLVED and removed from Redis queue!", t2.TicketNumber)
	})

	// 3. Test SLA Watchdog Auto-Escalation Worker
	t.Run("SLA Watchdog Auto-Escalation", func(t *testing.T) {
		uniqueTicketNum := fmt.Sprintf("TICK-OVERDUE-%X", time.Now().UnixNano()%1000000)
		query := `
			INSERT INTO service_tickets (
				ticket_number, pnr_number, train_id, coach_number, berth_number,
				category, priority, description, status, created_at, escalated_to_head_tte
			) VALUES (
				$1, '2819482014', 1, 'B1', 14,
				'MEDICAL_EMERGENCY', 'CRITICAL', 'Severe asthma attack unhandled', 'OPEN',
				NOW() - INTERVAL '10 minutes', FALSE
			)
			RETURNING id
		`
		var insertedID int
		if err := db.QueryRowContext(ctx, query, uniqueTicketNum).Scan(&insertedID); err != nil {
			t.Fatalf("Failed to insert overdue test ticket: %v", err)
		}

		worker := services.NewSLAWatchdogWorker(assistanceRepo, pq, 100*time.Millisecond, 5)
		overdue, err := worker.CheckAndEscalate(ctx)
		if err != nil {
			t.Fatalf("CheckAndEscalate failed: %v", err)
		}
		if len(overdue) == 0 {
			t.Fatal("Expected at least 1 overdue ticket escalated, got 0")
		}

		t.Logf("SLA Watchdog Worker successfully escalated %d unhandled emergency tickets to Head TTE!", len(overdue))

		// Verify ticket landed in Head TTE's Redis Escalation Queue
		escalations, err := pq.GetEscalations(ctx, 1, 10)
		if err != nil || len(escalations) == 0 {
			t.Fatalf("Escalated ticket missing from Redis: %v", err)
		}
		t.Logf("Verified in Head TTE Redis Queue: Found %s (Score %.0f)", escalations[0].TicketNumber, escalations[0].Score)
	})
}
