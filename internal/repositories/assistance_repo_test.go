package repositories_test

import (
	"context"
	"railcompanion/internal/models"
	"railcompanion/internal/repositories"
	"testing"
	"time"
)

func TestAssistanceRepository(t *testing.T) {
	connStr := "postgres://postgres:postgres@localhost:5432/railcompanion?sslmode=disable"
	db, err := repositories.InitDB(connStr)
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	repo := repositories.NewAssistanceRepository(db)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1. Test CreateAssistanceTicket
	ticket := &models.ServiceTicket{
		PNRNumber:   "2819482014",
		TrainID:     1,
		CoachNumber: "S1",
		BerthNumber: 3,
		Category:    "MEDICAL_EMERGENCY",
		Priority:    "CRITICAL",
		Description: "Elderly passenger experiencing severe vertigo and breathlessness",
	}

	created, err := repo.CreateAssistanceTicket(ctx, ticket)
	if err != nil {
		t.Fatalf("CreateAssistanceTicket failed: %v", err)
	}
	if created.ID == 0 || created.TicketNumber == "" || created.Status != "OPEN" {
		t.Fatalf("Ticket not created properly: %+v", created)
	}
	t.Logf("Created Assistance Ticket: %s (ID: %d, Priority: %s, Status: %s)",
		created.TicketNumber, created.ID, created.Priority, created.Status,
	)

	// 2. Test GetTicketByNumber
	fetched, err := repo.GetTicketByNumber(ctx, created.TicketNumber)
	if err != nil {
		t.Fatalf("GetTicketByNumber failed: %v", err)
	}
	if fetched.ID != created.ID || fetched.Category != "MEDICAL_EMERGENCY" {
		t.Fatalf("Mismatch in fetched ticket: %+v", fetched)
	}
	t.Logf("Fetched Ticket %s: Coach %s Berth %d", fetched.TicketNumber, fetched.CoachNumber, fetched.BerthNumber)

	// 3. Test GetTicketsByTrain
	trainTickets, err := repo.GetTicketsByTrain(ctx, 1, "OPEN")
	if err != nil {
		t.Fatalf("GetTicketsByTrain failed: %v", err)
	}
	if len(trainTickets) == 0 {
		t.Fatal("Expected at least 1 open ticket on train 1, got 0")
	}
	t.Logf("Train 1 has %d open assistance tickets", len(trainTickets))

	// 4. Test UpdateTicketStatus (FSM Step 1: OPEN -> ASSIGNED)
	err = repo.UpdateTicketStatus(ctx, created.ID, "ASSIGNED", "DOC_007", "TRAIN_DOCTOR")
	if err != nil {
		t.Fatalf("UpdateTicketStatus ASSIGNED failed: %v", err)
	}

	// 5. Test UpdateTicketStatus (FSM Step 2: ASSIGNED -> RESOLVED)
	err = repo.UpdateTicketStatus(ctx, created.ID, "RESOLVED", "DOC_007", "TRAIN_DOCTOR")
	if err != nil {
		t.Fatalf("UpdateTicketStatus RESOLVED failed: %v", err)
	}

	resolved, err := repo.GetTicketByNumber(ctx, created.TicketNumber)
	if err != nil {
		t.Fatalf("GetTicketByNumber after resolve failed: %v", err)
	}
	if resolved.Status != "RESOLVED" || resolved.ResolvedAt == nil {
		t.Fatalf("Ticket not marked resolved with timestamp: %+v", resolved)
	}
	t.Logf("Ticket %s marked RESOLVED by %s (%s) at %v",
		resolved.TicketNumber, resolved.AssignedStaffID, resolved.AssignedStaffRole, *resolved.ResolvedAt,
	)
}
