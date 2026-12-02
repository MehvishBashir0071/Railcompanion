package services

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"railcompanion/internal/models"
	"railcompanion/internal/repositories"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

var (
	ErrNoMatchFound    = errors.New("no compatible berth swap match found at this moment")
	ErrBerthHeld       = errors.New("one or more berths are currently held by another passenger")
	ErrInvalidOTP      = errors.New("invalid or expired confirmation handshake OTP")
	ErrInvalidReason   = errors.New("invalid swap reason; please select an approved polite reason")
	ErrInvalidBerth    = errors.New("invalid berth type; must be LB, MB, UB, SL, or SU")
)

// AllowedPoliteReasons defines the human-centric, verified swap reasons
var AllowedPoliteReasons = map[string]string{
	"SENIOR_CITIZEN_CARE": "Senior Citizen — Kindly requesting Lower Berth for easier mobility",
	"MEDICAL_COMFORT":     "Health / Medical Condition — Difficulty climbing upper bunks",
	"MOTHER_AND_INFANT":   "Traveling with Infant / Child — Requesting lower berth for safety",
	"FAMILY_REUNION":      "Family Traveling Together — Requesting to sit in the same cabin",
	"PEACEFUL_SLEEP":      "Prefers Peaceful Sleep — Happy to take Upper Berth for quiet",
	"WINDOW_VIEW_LOVER":   "Day View Enthusiast — Happy to exchange for Side Lower / Side Upper",
}

// ValidBerthTypes contains allowed berth types
var ValidBerthTypes = map[string]bool{
	"LB": true, "MB": true, "UB": true, "SL": true, "SU": true,
}

// BerthSwapService coordinates P2P swap matching, Redis hold leases, and handshake OTPs
type BerthSwapService struct {
	berthRepo *repositories.BerthRepository
	redis     *redis.Client
}

func NewBerthSwapService(berthRepo *repositories.BerthRepository, redis *redis.Client) *BerthSwapService {
	return &BerthSwapService{
		berthRepo: berthRepo,
		redis:     redis,
	}
}

// GetAllowedReasons returns the polite reasons list for the frontend dropdown
func (s *BerthSwapService) GetAllowedReasons() map[string]string {
	return AllowedPoliteReasons
}

// generateSecureOTP generates a cryptographic 6-digit numeric OTP (e.g. "583921")
func generateSecureOTP() string {
	max := big.NewInt(1000000)
	n, err := rand.Int(rand.Reader, max)
	if err != nil {
		return "123456" // Safe fallback
	}
	return fmt.Sprintf("%06d", n.Int64())
}

// isHeld checks if a swap request is currently locked in Redis by an active match
func (s *BerthSwapService) isHeld(ctx context.Context, swapID int) bool {
	key := fmt.Sprintf("swap:hold:%d", swapID)
	val, err := s.redis.Get(ctx, key).Result()
	return err == nil && val != ""
}

// acquireHoldLease places a 5-minute TTL lock in Redis and stores the shared handshake OTP
func (s *BerthSwapService) acquireHoldLease(ctx context.Context, swapIDs []int) (string, string, error) {
	holdToken := fmt.Sprintf("hold_%d_%d", time.Now().UnixNano(), swapIDs[0])
	sharedOTP := generateSecureOTP()
	ttl := 5 * time.Minute

	// Lock each participating berth in Redis
	for _, id := range swapIDs {
		key := fmt.Sprintf("swap:hold:%d", id)
		acquired, err := s.redis.SetNX(ctx, key, holdToken, ttl).Result()
		if err != nil || !acquired {
			// Rollback any acquired locks
			for _, rollbackID := range swapIDs {
				s.redis.Del(ctx, fmt.Sprintf("swap:hold:%d", rollbackID))
			}
			return "", "", ErrBerthHeld
		}
	}

	// Store the shared handshake OTP under the hold token in Redis (5-min TTL)
	otpKey := fmt.Sprintf("swap:otp:%s", holdToken)
	if err := s.redis.Set(ctx, otpKey, sharedOTP, ttl).Err(); err != nil {
		s.ReleaseHoldLease(ctx, swapIDs, holdToken)
		return "", "", err
	}

	return holdToken, sharedOTP, nil
}

// ReleaseHoldLease removes the Redis 5-minute locks and the shared OTP
func (s *BerthSwapService) ReleaseHoldLease(ctx context.Context, swapIDs []int, holdToken string) {
	for _, id := range swapIDs {
		s.redis.Del(ctx, fmt.Sprintf("swap:hold:%d", id))
	}
	if holdToken != "" {
		s.redis.Del(ctx, fmt.Sprintf("swap:otp:%s", holdToken))
	}
}

// RequestSwap validates PNR, validates reason/berth, creates request, and runs matching engine
func (s *BerthSwapService) RequestSwap(ctx context.Context, req *models.SwapRequest) (*models.SwapRequest, *models.SwapMatchResult, string, error) {
	// 1. Validate preferred berth type
	req.PreferredBerthType = strings.ToUpper(strings.TrimSpace(req.PreferredBerthType))
	if !ValidBerthTypes[req.PreferredBerthType] {
		return nil, nil, "", ErrInvalidBerth
	}

	// 2. Validate polite reason from allowlist
	req.Reason = strings.TrimSpace(req.Reason)
	if _, ok := AllowedPoliteReasons[req.Reason]; !ok {
		return nil, nil, "", ErrInvalidReason
	}

	// 3. Verify passenger PNR exists
	pnr, err := s.berthRepo.GetPNRDetails(ctx, req.RequesterPNR)
	if err != nil {
		return nil, nil, "", fmt.Errorf("invalid PNR session: %w", err)
	}

	req.CoachClass = pnr.CoachClass
	req.CurrentBerthID = pnr.BerthID
	req.CurrentBerthType = pnr.BerthType

	// 4. Insert into PostgreSQL with status PENDING
	createdReq, err := s.berthRepo.CreateSwapRequest(ctx, req)
	if err != nil {
		return nil, nil, "", err
	}

	// 5. Run matching engine
	match, otp, err := s.FindMatch(ctx, createdReq)
	if err != nil && !errors.Is(err, ErrNoMatchFound) {
		return createdReq, nil, "", err
	}

	return createdReq, match, otp, nil
}

// FindMatch searches for 2-way bilateral or 3-way circular cycles in RAM
func (s *BerthSwapService) FindMatch(ctx context.Context, target *models.SwapRequest) (*models.SwapMatchResult, string, error) {
	pending, err := s.berthRepo.GetPendingSwaps(ctx, target.CoachClass)
	if err != nil {
		return nil, "", err
	}

	var candidates []models.SwapRequest
	for _, req := range pending {
		if req.ID != target.ID && !s.isHeld(ctx, req.ID) {
			candidates = append(candidates, req)
		}
	}

	return s.FindMatchWithCandidates(ctx, target, candidates)
}

// FindMatchWithCandidates runs cycle matching over an explicit candidate slice
func (s *BerthSwapService) FindMatchWithCandidates(ctx context.Context, target *models.SwapRequest, candidates []models.SwapRequest) (*models.SwapMatchResult, string, error) {
	// Attempt 2-Way Bilateral Matching (Priority)
	cycle2 := s.findCycle(target, candidates, 2)
	if len(cycle2) == 2 {
		holdToken, otp, err := s.acquireHoldLease(ctx, []int{cycle2[0].ID, cycle2[1].ID})
		if err == nil {
			return &models.SwapMatchResult{
				Type:     "BILATERAL_2_WAY",
				Requests: cycle2,
				HoldKey:  holdToken,
			}, otp, nil
		}
	}

	// Attempt 3-Way Circular Cycle Matching (DFS)
	cycle3 := s.findCycle(target, candidates, 3)
	if len(cycle3) == 3 {
		holdToken, otp, err := s.acquireHoldLease(ctx, []int{cycle3[0].ID, cycle3[1].ID, cycle3[2].ID})
		if err == nil {
			return &models.SwapMatchResult{
				Type:     "CIRCULAR_3_WAY",
				Requests: cycle3,
				HoldKey:  holdToken,
			}, otp, nil
		}
	}

	return nil, "", ErrNoMatchFound
}

// findCycle initiates recursive DFS
func (s *BerthSwapService) findCycle(start *models.SwapRequest, candidates []models.SwapRequest, maxDepth int) []models.SwapRequest {
	visited := make(map[int]bool)
	visited[start.ID] = true
	path := []models.SwapRequest{*start}

	return s.dfs(*start, *start, candidates, path, visited, maxDepth)
}

// dfs recursively searches for cycles matching berth preferences
func (s *BerthSwapService) dfs(
	current models.SwapRequest,
	start models.SwapRequest,
	candidates []models.SwapRequest,
	path []models.SwapRequest,
	visited map[int]bool,
	maxDepth int,
) []models.SwapRequest {
	if len(path) >= 2 {
		if current.PreferredBerthType == start.CurrentBerthType {
			if len(path) == maxDepth {
				return path
			}
		}
	}

	if len(path) >= maxDepth {
		return nil
	}

	for _, next := range candidates {
		if visited[next.ID] {
			continue
		}

		if current.PreferredBerthType == next.CurrentBerthType {
			visited[next.ID] = true
			if res := s.dfs(next, start, candidates, append(path, next), visited, maxDepth); res != nil {
				return res
			}
			visited[next.ID] = false
		}
	}

	return nil
}

// ConfirmBilateralSwap verifies the shared handshake OTP and executes the atomic PostgreSQL swap
func (s *BerthSwapService) ConfirmBilateralSwap(ctx context.Context, swapIDA, swapIDB int, holdToken, submittedOTP string) error {
	// Verify shared Handshake OTP from Redis
	otpKey := fmt.Sprintf("swap:otp:%s", holdToken)
	storedOTP, err := s.redis.Get(ctx, otpKey).Result()
	if err != nil || storedOTP != strings.TrimSpace(submittedOTP) {
		return ErrInvalidOTP
	}

	// Execute deadlock-free atomic swap in PostgreSQL
	if err := s.berthRepo.ExecuteAtomicSwap(ctx, swapIDA, swapIDB); err != nil {
		return err
	}

	// Release Redis hold lease and OTP
	s.ReleaseHoldLease(ctx, []int{swapIDA, swapIDB}, holdToken)
	return nil
}
