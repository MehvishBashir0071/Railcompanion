package services

import (
	"context"
	"log"
	"railcompanion/internal/cache"
	"railcompanion/internal/models"
	"railcompanion/internal/repositories"
	"time"
)

// SLAWatchdogWorker continuously monitors assistance tickets and auto-escalates neglected emergencies
type SLAWatchdogWorker struct {
	assistanceRepo   *repositories.AssistanceRepository
	pq               *cache.PriorityQueue
	pollInterval     time.Duration
	thresholdMinutes int
	stopChan         chan struct{}
}

func NewSLAWatchdogWorker(assistanceRepo *repositories.AssistanceRepository, pq *cache.PriorityQueue, pollInterval time.Duration, thresholdMinutes int) *SLAWatchdogWorker {
	if pollInterval <= 0 {
		pollInterval = 30 * time.Second
	}
	if thresholdMinutes <= 0 {
		thresholdMinutes = 5 // Default 5 minutes SLA
	}
	return &SLAWatchdogWorker{
		assistanceRepo:   assistanceRepo,
		pq:               pq,
		pollInterval:     pollInterval,
		thresholdMinutes: thresholdMinutes,
		stopChan:         make(chan struct{}),
	}
}

// Start launches the worker daemon inside a background goroutine
func (w *SLAWatchdogWorker) Start(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(w.pollInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				_, _ = w.CheckAndEscalate(ctx)
			case <-w.stopChan:
				return
			case <-ctx.Done():
				return
			}
		}
	}()
}

// Stop cleanly terminates the watchdog goroutine
func (w *SLAWatchdogWorker) Stop() {
	close(w.stopChan)
}

// CheckAndEscalate queries PostgreSQL for SLA breaches and enqueues alerts into Redis
func (w *SLAWatchdogWorker) CheckAndEscalate(ctx context.Context) ([]models.ServiceTicket, error) {
	overdueTickets, err := w.assistanceRepo.GetSLAOverdueTickets(ctx, w.thresholdMinutes)
	if err != nil {
		return nil, err
	}

	for _, ticket := range overdueTickets {
		// Log the emergency escalation
		log.Printf("🚨 [SLA WATCHDOG BREACH] Auto-escalating ticket %s (Coach %s, Berth %d) to Train Superintendent! Reason: Unattended for >%d mins",
			ticket.TicketNumber, ticket.CoachNumber, ticket.BerthNumber, w.thresholdMinutes,
		)

		// Push to the Train Superintendent's Redis escalation queue with score 100
		_ = w.pq.EnqueueEscalation(ctx, ticket.TrainID, ticket.TicketNumber, 100.0)
	}

	return overdueTickets, nil
}
