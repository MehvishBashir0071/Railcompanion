package cache

import (
	"context"
	"fmt"
	"strings"

	"github.com/redis/go-redis/v9"
)

// PriorityItem represents a ticket and its numerical urgency score in Redis
type PriorityItem struct {
	TicketNumber string  `json:"ticket_number"`
	Score        float64 `json:"score"`
}

// PriorityQueue manages coach-partitioned Redis Sorted Sets (ZSET)
type PriorityQueue struct {
	rdb *redis.Client
}

func NewPriorityQueue(rdb *redis.Client) *PriorityQueue {
	return &PriorityQueue{rdb: rdb}
}

// coachKey builds the Redis key for a specific coach attendant's queue
func coachKey(coachNumber string) string {
	return fmt.Sprintf("tickets:coach:%s", strings.ToUpper(strings.TrimSpace(coachNumber)))
}

// escalationKey builds the Redis key for the Train Superintendent's escalated alerts
func escalationKey(trainID int) string {
	return fmt.Sprintf("tickets:escalated:train:%d", trainID)
}

// EnqueueCoachTicket places a ticket into the specific coach attendant's priority queue
func (pq *PriorityQueue) EnqueueCoachTicket(ctx context.Context, coachNumber string, ticketNumber string, score float64) error {
	return pq.rdb.ZAdd(ctx, coachKey(coachNumber), redis.Z{
		Score:  score,
		Member: ticketNumber,
	}).Err()
}

// GetCoachTickets returns the coach attendant's tickets sorted from highest priority to lowest
func (pq *PriorityQueue) GetCoachTickets(ctx context.Context, coachNumber string, limit int64) ([]PriorityItem, error) {
	if limit <= 0 {
		limit = 50
	}
	results, err := pq.rdb.ZRevRangeWithScores(ctx, coachKey(coachNumber), 0, limit-1).Result()
	if err != nil {
		return nil, err
	}

	items := make([]PriorityItem, len(results))
	for i, z := range results {
		items[i] = PriorityItem{
			TicketNumber: fmt.Sprintf("%v", z.Member),
			Score:        z.Score,
		}
	}
	return items, nil
}

// EnqueueEscalation routes an overdue SLA-breached ticket to the Head TTE's alert queue
func (pq *PriorityQueue) EnqueueEscalation(ctx context.Context, trainID int, ticketNumber string, score float64) error {
	return pq.rdb.ZAdd(ctx, escalationKey(trainID), redis.Z{
		Score:  score,
		Member: ticketNumber,
	}).Err()
}

// GetEscalations returns all escalated tickets for the Train Superintendent / Head TTE
func (pq *PriorityQueue) GetEscalations(ctx context.Context, trainID int, limit int64) ([]PriorityItem, error) {
	if limit <= 0 {
		limit = 50
	}
	results, err := pq.rdb.ZRevRangeWithScores(ctx, escalationKey(trainID), 0, limit-1).Result()
	if err != nil {
		return nil, err
	}

	items := make([]PriorityItem, len(results))
	for i, z := range results {
		items[i] = PriorityItem{
			TicketNumber: fmt.Sprintf("%v", z.Member),
			Score:        z.Score,
		}
	}
	return items, nil
}

// RemoveTicket removes a ticket from the coach attendant's queue upon resolution
func (pq *PriorityQueue) RemoveTicket(ctx context.Context, coachNumber string, ticketNumber string) error {
	return pq.rdb.ZRem(ctx, coachKey(coachNumber), ticketNumber).Err()
}

// RemoveEscalation removes a ticket from the Head TTE's queue upon resolution
func (pq *PriorityQueue) RemoveEscalation(ctx context.Context, trainID int, ticketNumber string) error {
	return pq.rdb.ZRem(ctx, escalationKey(trainID), ticketNumber).Err()
}
