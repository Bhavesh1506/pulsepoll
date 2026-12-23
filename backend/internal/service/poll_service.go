package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"pulsepoll-backend/internal/models"
	"pulsepoll-backend/internal/realtime"
	"pulsepoll-backend/internal/repository"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

const (
	minQuestionLen = 3
	maxQuestionLen = 280
	minOptions     = 2
	maxOptions     = 10
	maxOptionLen   = 120
	minVoterTokLen = 8
	maxVoterTokLen = 128
)

type persistVoteJob struct {
	vote *models.Vote
}

// WSSessionData carries verified state needed by the WebSocket handler to register a client.
type WSSessionData struct {
	Poll       *models.Poll
	LiveCounts map[string]int64
	VoterHash  string
	IsCreator  bool
	HasVoted   bool
}

type PollService struct {
	polls            repository.PollRepository
	votes            repository.VoteRepository
	store            realtime.RealtimeStore
	voteRateLimitMin int
	nowFunc          func() time.Time

	persistCh chan persistVoteJob
	wg        sync.WaitGroup
	closeOnce sync.Once
}

func NewPollService(
	polls repository.PollRepository,
	votes repository.VoteRepository,
	store realtime.RealtimeStore,
	voteRateLimitMin int,
) *PollService {
	svc := &PollService{
		polls:            polls,
		votes:            votes,
		store:            store,
		voteRateLimitMin: voteRateLimitMin,
		nowFunc:          func() time.Time { return time.Now().UTC() },
		persistCh:        make(chan persistVoteJob, 256),
	}

	// Start bounded durability sync workers (2 goroutines) that drain cleanly on Close().
	for i := 0; i < 2; i++ {
		svc.wg.Add(1)
		go svc.persistWorker()
	}
	return svc
}

// Close stops accepting new async vote persistence jobs and waits for all queued jobs to finish.
func (s *PollService) Close() {
	s.closeOnce.Do(func() {
		close(s.persistCh)
		s.wg.Wait()
	})
}

func (s *PollService) persistWorker() {
	defer s.wg.Done()
	for job := range s.persistCh {
		s.persistVoteDurable(job.vote)
	}
}

func (s *PollService) persistVoteDurable(vote *models.Vote) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := s.votes.Create(ctx, vote); err != nil {
		if !errors.Is(err, models.ErrAlreadyVoted) {
			log.Printf("[ERROR] durable vote insert failed (poll=%s): %v", vote.PollID.Hex(), err)
		}
		return
	}
	if err := s.polls.IncrementOptionVote(ctx, vote.PollID, vote.OptionID); err != nil {
		log.Printf("[ERROR] durable poll count increment failed (poll=%s): %v", vote.PollID.Hex(), err)
	}
}

func (s *PollService) CreatePoll(ctx context.Context, creatorID primitive.ObjectID, req models.CreatePollRequest) (*models.PollResponse, error) {
	now := s.nowFunc()
	question, cleanedOpts, err := validateCreatePollInput(req, now)
	if err != nil {
		return nil, err
	}

	options := make([]models.PollOption, len(cleanedOpts))
	for i, text := range cleanedOpts {
		options[i] = models.PollOption{
			ID:    fmt.Sprintf("opt_%d", i+1),
			Text:  text,
			Votes: 0,
		}
	}

	// Generate unique slug with retry on collision.
	var slug string
	for attempt := 0; attempt < 5; attempt++ {
		candidate, genErr := GenerateSlug(8)
		if genErr != nil {
			return nil, models.NewAppError(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to generate poll link.")
		}
		if _, findErr := s.polls.FindBySlug(ctx, candidate); errors.Is(findErr, models.ErrNotFound) {
			slug = candidate
			break
		}
	}
	if slug == "" {
		return nil, models.NewAppError(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to allocate unique poll link.")
	}

	var expiresAt *time.Time
	if req.ExpiresAt != nil {
		t := req.ExpiresAt.UTC()
		expiresAt = &t
	}

	poll := &models.Poll{
		Slug:                  slug,
		CreatorID:             creatorID,
		Question:              question,
		Options:               options,
		Status:                models.PollStatusOpen,
		ShowResultsBeforeVote: req.ShowResultsBeforeVote,
		TotalVotes:            0,
		ExpiresAt:             expiresAt,
		CreatedAt:             now,
		UpdatedAt:             now,
	}

	if err := s.polls.Create(ctx, poll); err != nil {
		return nil, models.NewAppError(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to create poll.")
	}

	// Prime Redis hash immediately so first vote/read hits warm cache.
	if err := s.store.EnsureHydrated(ctx, poll, s.votes.FindVoterChoicesByPollID); err != nil {
		log.Printf("[WARN] initial Redis hydration failed for poll %s: %v", poll.ID.Hex(), err)
	}

	resp := models.ToPollResponse(poll, nil, 0, true, now)
	return &resp, nil
}

// ListCreatorPolls returns all polls owned by creatorID with live Redis vote counts & viewer counts
// fetched in a single batched pipeline (no N+1 round-trips).
func (s *PollService) ListCreatorPolls(ctx context.Context, creatorID primitive.ObjectID) ([]models.PollResponse, error) {
	polls, err := s.polls.FindByCreatorID(ctx, creatorID)
	if err != nil {
		return nil, models.NewAppError(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load your polls.")
	}

	now := s.nowFunc()
	liveStats, err := s.store.GetPollsLiveStats(ctx, polls, s.votes.FindVoterChoicesByPollID)
	if err != nil {
		log.Printf("[WARN] GetPollsLiveStats failed, falling back to MongoDB counts: %v", err)
		liveStats = map[string]realtime.PollLiveStats{}
	}

	res := make([]models.PollResponse, 0, len(polls))
	for _, p := range polls {
		stats := liveStats[p.ID.Hex()]
		res = append(res, models.ToPollResponse(p, stats.Counts, stats.LiveViewers, true, now))
	}
	return res, nil
}

func (s *PollService) UpdatePollStatus(ctx context.Context, pollIDHex string, creatorID primitive.ObjectID, status string) (*models.PollResponse, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	if status != models.PollStatusOpen && status != models.PollStatusClosed {
		return nil, models.NewValidationError("Status must be 'open' or 'closed'.", map[string]interface{}{
			"status": "Must be 'open' or 'closed'.",
		})
	}

	oid, err := primitive.ObjectIDFromHex(pollIDHex)
	if err != nil {
		return nil, models.NewAppError(http.StatusBadRequest, "INVALID_ID", "Invalid poll ID.")
	}

	poll, err := s.polls.FindByID(ctx, oid)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, models.NewAppError(http.StatusNotFound, "NOT_FOUND", "Poll not found.")
		}
		return nil, models.NewAppError(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load poll.")
	}

	if poll.CreatorID != creatorID {
		return nil, models.NewAppError(http.StatusForbidden, "FORBIDDEN", "You do not have permission to manage this poll.")
	}

	now := s.nowFunc()
	if status == models.PollStatusOpen && poll.ExpiresAt != nil && !poll.ExpiresAt.After(now) {
		return nil, models.NewValidationError("Cannot reopen a poll whose expiration time has already passed.", map[string]interface{}{
			"expires_at": "Poll has already expired.",
		})
	}

	if err := s.polls.UpdateStatus(ctx, oid, status, now); err != nil {
		return nil, models.NewAppError(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to update poll status.")
	}
	poll.Status = status
	poll.UpdatedAt = now

	_ = s.store.EnsureHydrated(ctx, poll, s.votes.FindVoterChoicesByPollID)
	counts, _ := s.store.GetVoteCounts(ctx, poll.ID.Hex())
	viewers, _ := s.store.GetLiveViewers(ctx, poll.ID.Hex())

	// Broadcast status_update; include full counts when closing so previously hidden viewers see final results.
	event := realtime.PubSubEvent{
		Type:   realtime.EventStatusUpdate,
		PollID: poll.ID.Hex(),
		Status: poll.EffectiveStatus(now),
	}
	if poll.EffectiveStatus(now) == models.PollStatusClosed {
		opts, total := buildOptionCounts(poll, counts)
		event.Options = opts
		event.TotalVotes = total
	}
	_ = s.store.Publish(ctx, poll.ID.Hex(), event)

	resp := models.ToPollResponse(poll, counts, viewers, true, now)
	return &resp, nil
}

func (s *PollService) DeletePoll(ctx context.Context, pollIDHex string, creatorID primitive.ObjectID) error {
	oid, err := primitive.ObjectIDFromHex(pollIDHex)
	if err != nil {
		return models.NewAppError(http.StatusBadRequest, "INVALID_ID", "Invalid poll ID.")
	}

	poll, err := s.polls.FindByID(ctx, oid)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return models.NewAppError(http.StatusNotFound, "NOT_FOUND", "Poll not found.")
		}
		return models.NewAppError(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load poll.")
	}

	if poll.CreatorID != creatorID {
		return models.NewAppError(http.StatusForbidden, "FORBIDDEN", "You do not have permission to delete this poll.")
	}

	if err := s.polls.Delete(ctx, oid); err != nil {
		return models.NewAppError(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to delete poll.")
	}
	_ = s.votes.DeleteByPollID(ctx, oid)

	// Notify live viewers first, then clean up Redis keys.
	_ = s.store.Publish(ctx, poll.ID.Hex(), realtime.PubSubEvent{
		Type:   realtime.EventPollDeleted,
		PollID: poll.ID.Hex(),
	})
	_ = s.store.CleanupPoll(ctx, poll.ID.Hex())

	return nil
}

func (s *PollService) GetPublicPoll(ctx context.Context, slug, voterToken string, viewerUserID *primitive.ObjectID) (*models.PublicPollResponse, error) {
	poll, err := s.polls.FindBySlug(ctx, strings.TrimSpace(slug))
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, models.NewAppError(http.StatusNotFound, "NOT_FOUND", "Poll not found.")
		}
		return nil, models.NewAppError(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load poll.")
	}

	// Ensure both votes and voters are hydrated before reading.
	if err := s.store.EnsureHydrated(ctx, poll, s.votes.FindVoterChoicesByPollID); err != nil {
		log.Printf("[WARN] EnsureHydrated failed on read (poll=%s): %v", poll.ID.Hex(), err)
	}

	pollID := poll.ID.Hex()
	counts, err := s.store.GetVoteCounts(ctx, pollID)
	if err != nil {
		counts = nil
	}
	viewers, _ := s.store.GetLiveViewers(ctx, pollID)

	voterHash := HashVoter(pollID, strings.TrimSpace(voterToken))
	hasVoted, votedOptionID, _ := s.store.HasVoted(ctx, pollID, voterHash)

	now := s.nowFunc()
	isCreator := viewerUserID != nil && *viewerUserID == poll.CreatorID
	effectiveStatus := poll.EffectiveStatus(now)
	revealCounts := poll.ShowResultsBeforeVote || isCreator || hasVoted || effectiveStatus == models.PollStatusClosed

	pollResp := models.ToPollResponse(poll, counts, viewers, revealCounts, now)
	return &models.PublicPollResponse{
		Poll:          pollResp,
		LiveViewers:   viewers,
		HasVoted:      hasVoted,
		VotedOptionID: votedOptionID,
		IsCreator:     isCreator,
	}, nil
}

func (s *PollService) CastVote(ctx context.Context, slug, optionID, voterToken, clientIP string) (*models.VoteResponse, error) {
	voterToken = strings.TrimSpace(voterToken)
	optionID = strings.TrimSpace(optionID)

	if len(voterToken) < minVoterTokLen || len(voterToken) > maxVoterTokLen {
		return nil, models.NewValidationError("Missing or invalid voter token.", map[string]interface{}{
			"voter_token": "X-Voter-Token header must be between 8 and 128 characters.",
		})
	}
	if optionID == "" {
		return nil, models.NewValidationError("Option ID is required.", map[string]interface{}{
			"option_id": "Please select an option.",
		})
	}

	poll, err := s.polls.FindBySlug(ctx, strings.TrimSpace(slug))
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, models.NewAppError(http.StatusNotFound, "NOT_FOUND", "Poll not found.")
		}
		return nil, models.NewAppError(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load poll.")
	}

	now := s.nowFunc()
	if !poll.IsOpen(now) {
		return nil, models.NewAppError(http.StatusConflict, "POLL_CLOSED", "This poll is closed and no longer accepting votes.")
	}

	if !poll.HasOption(optionID) {
		return nil, models.NewValidationError("Selected option does not belong to this poll.", map[string]interface{}{
			"option_id": "Invalid option ID.",
		})
	}

	pollID := poll.ID.Hex()
	ipHash := HashIP(clientIP)

	// Per-IP per-poll rate limit.
	if s.voteRateLimitMin > 0 {
		allowed, rlErr := s.store.CheckRateLimit(ctx, "vote", ipHash+":"+pollID, s.voteRateLimitMin, time.Minute)
		if rlErr == nil && !allowed {
			return nil, models.NewAppError(http.StatusTooManyRequests, "RATE_LIMITED", "Too many vote attempts from your network. Please wait a moment.")
		}
	}

	// Ensure Redis has both votes and voters hydrated BEFORE recording the vote.
	if err := s.store.EnsureHydrated(ctx, poll, s.votes.FindVoterChoicesByPollID); err != nil {
		return nil, models.NewAppError(http.StatusInternalServerError, "INTERNAL_ERROR", "Voting service temporarily unavailable.")
	}

	voterHash := HashVoter(pollID, voterToken)
	counts, alreadyVoted, err := s.store.RecordVoteAtomic(ctx, pollID, optionID, voterHash)
	if err != nil {
		return nil, models.NewAppError(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to record vote.")
	}
	if alreadyVoted {
		return nil, models.NewAppError(http.StatusConflict, "ALREADY_VOTED", "You have already voted on this poll.")
	}

	// Publish real-time update via Redis Pub/Sub.
	optCounts, totalVotes := buildOptionCounts(poll, counts)
	_ = s.store.Publish(ctx, pollID, realtime.PubSubEvent{
		Type:       realtime.EventVoteUpdate,
		PollID:     pollID,
		TotalVotes: totalVotes,
		Options:    optCounts,
		VoterHash:  voterHash, // Used internally by Hub to unlock results for this voter's WS connection(s).
	})

	// Enqueue durable MongoDB persistence (non-blocking, with synchronous fallback if queue is full).
	voteDoc := &models.Vote{
		PollID:    poll.ID,
		OptionID:  optionID,
		VoterHash: voterHash,
		IPHash:    ipHash,
		CreatedAt: now,
	}
	select {
	case s.persistCh <- persistVoteJob{vote: voteDoc}:
	default:
		s.persistVoteDurable(voteDoc)
	}

	viewers, _ := s.store.GetLiveViewers(ctx, pollID)
	pollResp := models.ToPollResponse(poll, counts, viewers, true, now)
	return &models.VoteResponse{
		Poll:          pollResp,
		VotedOptionID: optionID,
	}, nil
}

// PrepareWebSocketSession loads a poll, hydrates Redis, and resolves viewer permissions for WS join.
func (s *PollService) PrepareWebSocketSession(ctx context.Context, slug, voterToken string, viewerUserID *primitive.ObjectID) (*WSSessionData, error) {
	poll, err := s.polls.FindBySlug(ctx, strings.TrimSpace(slug))
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, models.NewAppError(http.StatusNotFound, "NOT_FOUND", "Poll not found.")
		}
		return nil, models.NewAppError(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load poll.")
	}

	if err := s.store.EnsureHydrated(ctx, poll, s.votes.FindVoterChoicesByPollID); err != nil {
		log.Printf("[WARN] EnsureHydrated failed on WS join (poll=%s): %v", poll.ID.Hex(), err)
	}

	pollID := poll.ID.Hex()
	counts, _ := s.store.GetVoteCounts(ctx, pollID)
	voterHash := HashVoter(pollID, strings.TrimSpace(voterToken))
	hasVoted, _, _ := s.store.HasVoted(ctx, pollID, voterHash)
	isCreator := viewerUserID != nil && *viewerUserID == poll.CreatorID

	return &WSSessionData{
		Poll:       poll,
		LiveCounts: counts,
		VoterHash:  voterHash,
		IsCreator:  isCreator,
		HasVoted:   hasVoted,
	}, nil
}

func validateCreatePollInput(req models.CreatePollRequest, now time.Time) (string, []string, error) {
	details := make(map[string]interface{})

	question := strings.TrimSpace(req.Question)
	if len(question) < minQuestionLen || len(question) > maxQuestionLen {
		details["question"] = fmt.Sprintf("Question must be between %d and %d characters.", minQuestionLen, maxQuestionLen)
	}

	if len(req.Options) < minOptions || len(req.Options) > maxOptions {
		details["options"] = fmt.Sprintf("A poll must have between %d and %d options.", minOptions, maxOptions)
	}

	cleaned := make([]string, 0, len(req.Options))
	seen := make(map[string]struct{}, len(req.Options))
	for i, raw := range req.Options {
		opt := strings.TrimSpace(raw)
		if opt == "" {
			details[fmt.Sprintf("options.%d", i)] = "Option text cannot be empty."
			continue
		}
		if len(opt) > maxOptionLen {
			details[fmt.Sprintf("options.%d", i)] = fmt.Sprintf("Option text cannot exceed %d characters.", maxOptionLen)
			continue
		}
		lower := strings.ToLower(opt)
		if _, dup := seen[lower]; dup {
			details["options"] = "All poll options must be unique."
			continue
		}
		seen[lower] = struct{}{}
		cleaned = append(cleaned, opt)
	}

	if req.ExpiresAt != nil {
		exp := req.ExpiresAt.UTC()
		if !exp.After(now.Add(1 * time.Minute)) {
			details["expires_at"] = "Expiration time must be at least 1 minute in the future."
		} else if exp.After(now.Add(365 * 24 * time.Hour)) {
			details["expires_at"] = "Expiration time cannot be more than 1 year in the future."
		}
	}

	if len(details) > 0 {
		return "", nil, models.NewValidationError("Please fix the poll input errors.", details)
	}
	return question, cleaned, nil
}

func buildOptionCounts(poll *models.Poll, counts map[string]int64) ([]realtime.OptionCount, int64) {
	opts := make([]realtime.OptionCount, 0, len(poll.Options))
	var total int64
	for _, o := range poll.Options {
		c := o.Votes
		if counts != nil {
			if v, ok := counts[o.ID]; ok {
				c = v
			}
		}
		total += c
		v := c
		opts = append(opts, realtime.OptionCount{
			ID:    o.ID,
			Votes: &v,
		})
	}
	return opts, total
}
