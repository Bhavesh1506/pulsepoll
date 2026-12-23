package realtime

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"pulsepoll-backend/internal/models"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

const (
	pollKeyTTL         = 30 * 24 * time.Hour
	hydrateLockTTL     = 10 * time.Second
	hydrateWaitTimeout = 2 * time.Second
	viewerStaleWindow  = 90 * time.Second
)

// VoterFetcher loads durable voter choices from MongoDB on Redis cache miss.
type VoterFetcher func(ctx context.Context, pollID primitive.ObjectID) ([]models.VoterChoice, error)

// RealtimeStore abstracts Redis operations so services can be unit-tested with fakes.
type RealtimeStore interface {
	Ping(ctx context.Context) error
	EnsureHydrated(ctx context.Context, poll *models.Poll, fetchVoters VoterFetcher) error
	GetVoteCounts(ctx context.Context, pollID string) (map[string]int64, error)
	GetPollsLiveStats(ctx context.Context, polls []*models.Poll, fetchVoters VoterFetcher) (map[string]PollLiveStats, error)
	HasVoted(ctx context.Context, pollID, voterHash string) (bool, string, error)
	RecordVoteAtomic(ctx context.Context, pollID, optionID, voterHash string) (map[string]int64, bool, error)
	CheckRateLimit(ctx context.Context, scope, key string, limit int, window time.Duration) (bool, error)
	JoinViewer(ctx context.Context, pollID, connID string) (int64, bool, error)
	RefreshViewer(ctx context.Context, pollID, connID string) (int64, bool, error)
	LeaveViewer(ctx context.Context, pollID, connID string) (int64, bool, error)
	GetLiveViewers(ctx context.Context, pollID string) (int64, error)
	Publish(ctx context.Context, pollID string, event PubSubEvent) error
	Subscribe(ctx context.Context, pollID string) *redis.PubSub
	CleanupPoll(ctx context.Context, pollID string) error
	Close() error
}

type RedisStore struct {
	client *redis.Client
}

// NewRedisStore parses redis:// or rediss:// (TLS for Upstash) and verifies connectivity.
func NewRedisStore(ctx context.Context, redisURL string) (*RedisStore, error) {
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse REDIS_URL: %w", err)
	}
	if opts.TLSConfig != nil {
		opts.TLSConfig.MinVersion = tls.VersionTLS12
	}
	opts.DialTimeout = 8 * time.Second
	opts.ReadTimeout = 5 * time.Second
	opts.WriteTimeout = 5 * time.Second

	client := redis.NewClient(opts)
	pingCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}

	return &RedisStore{client: client}, nil
}

func (s *RedisStore) Ping(ctx context.Context) error {
	return s.client.Ping(ctx).Err()
}

func (s *RedisStore) Close() error {
	return s.client.Close()
}

// Key builders
func votesKey(pollID string) string                    { return fmt.Sprintf("poll:%s:votes", pollID) }
func hydratedKey(pollID string) string                 { return fmt.Sprintf("poll:%s:hydrated", pollID) }
func hydrateLockKey(pollID string) string              { return fmt.Sprintf("poll:%s:hydrate_lock", pollID) }
func votersKey(pollID string) string                   { return fmt.Sprintf("poll:%s:voters", pollID) }
func voterChoiceKey(pollID, voterHash string) string   { return fmt.Sprintf("poll:%s:voter_choice:%s", pollID, voterHash) }
func viewersKey(pollID string) string                  { return fmt.Sprintf("poll:%s:viewers", pollID) }
func updatesChannel(pollID string) string              { return fmt.Sprintf("poll:%s:updates", pollID) }
func rateLimitKey(scope, key string) string            { return fmt.Sprintf("ratelimit:%s:%s", scope, key) }

// EnsureHydrated guarantees both poll:{id}:votes and poll:{id}:voters are hydrated from MongoDB
// on Redis cache miss using a short SETNX lock to prevent thundering herds or count drift.
func (s *RedisStore) EnsureHydrated(ctx context.Context, poll *models.Poll, fetchVoters VoterFetcher) error {
	pollID := poll.ID.Hex()
	exists, err := s.client.Exists(ctx, hydratedKey(pollID)).Result()
	if err != nil {
		return err
	}
	if exists > 0 {
		return nil
	}

	lockKey := hydrateLockKey(pollID)
	acquired, err := s.client.SetNX(ctx, lockKey, "1", hydrateLockTTL).Result()
	if err != nil {
		return err
	}

	if !acquired {
		// Another worker is hydrating; wait briefly for poll:{id}:hydrated to appear.
		deadline := time.Now().Add(hydrateWaitTimeout)
		for time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(50 * time.Millisecond):
				ex, err := s.client.Exists(ctx, hydratedKey(pollID)).Result()
				if err == nil && ex > 0 {
					return nil
				}
			}
		}
		// Fallback: proceed to hydrate ourselves if lock holder stalled.
	} else {
		defer func() {
			_ = s.client.Del(context.Background(), lockKey).Err()
		}()
	}

	// Double-check after acquiring lock.
	exists, err = s.client.Exists(ctx, hydratedKey(pollID)).Result()
	if err != nil {
		return err
	}
	if exists > 0 {
		return nil
	}

	var voterChoices []models.VoterChoice
	if fetchVoters != nil {
		voterChoices, err = fetchVoters(ctx, poll.ID)
		if err != nil {
			return fmt.Errorf("fetch durable voters for hydration: %w", err)
		}
	}

	pipe := s.client.Pipeline()
	vKey := votesKey(pollID)
	// Reset votes hash cleanly from durable MongoDB snapshot before marking hydrated.
	pipe.Del(ctx, vKey)
	voteFields := make(map[string]interface{}, len(poll.Options))
	for _, opt := range poll.Options {
		voteFields[opt.ID] = opt.Votes
	}
	if len(voteFields) > 0 {
		pipe.HSet(ctx, vKey, voteFields)
		pipe.Expire(ctx, vKey, pollKeyTTL)
	}

	if len(voterChoices) > 0 {
		members := make([]interface{}, 0, len(voterChoices))
		for _, vc := range voterChoices {
			members = append(members, vc.VoterHash)
			pipe.Set(ctx, voterChoiceKey(pollID, vc.VoterHash), vc.OptionID, pollKeyTTL)
		}
		pipe.SAdd(ctx, votersKey(pollID), members...)
		pipe.Expire(ctx, votersKey(pollID), pollKeyTTL)
	}

	pipe.Set(ctx, hydratedKey(pollID), "1", pollKeyTTL)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("hydrate redis pipeline: %w", err)
	}
	return nil
}

func (s *RedisStore) GetVoteCounts(ctx context.Context, pollID string) (map[string]int64, error) {
	raw, err := s.client.HGetAll(ctx, votesKey(pollID)).Result()
	if err != nil {
		return nil, err
	}
	return parseVoteMap(raw), nil
}

// GetPollsLiveStats fetches live vote counts and active viewer counts for multiple polls
// using a single MGET check + a single Redis pipeline (avoiding N+1 round-trips).
func (s *RedisStore) GetPollsLiveStats(ctx context.Context, polls []*models.Poll, fetchVoters VoterFetcher) (map[string]PollLiveStats, error) {
	result := make(map[string]PollLiveStats, len(polls))
	if len(polls) == 0 {
		return result, nil
	}

	// 1. Batch-check hydration status in a single MGET round-trip.
	hKeys := make([]string, len(polls))
	for i, p := range polls {
		hKeys[i] = hydratedKey(p.ID.Hex())
	}
	hydratedVals, err := s.client.MGet(ctx, hKeys...).Result()
	if err != nil {
		return nil, err
	}
	for i, val := range hydratedVals {
		if val == nil {
			if err := s.EnsureHydrated(ctx, polls[i], fetchVoters); err != nil {
				return nil, err
			}
		}
	}

	// 2. Fetch all vote hashes and active viewer counts in ONE Redis pipeline.
	pipe := s.client.Pipeline()
	minScore := strconv.FormatInt(time.Now().Add(-viewerStaleWindow).Unix(), 10)
	voteCmds := make([]*redis.MapStringStringCmd, len(polls))
	viewerCmds := make([]*redis.IntCmd, len(polls))

	for i, p := range polls {
		pid := p.ID.Hex()
		voteCmds[i] = pipe.HGetAll(ctx, votesKey(pid))
		viewerCmds[i] = pipe.ZCount(ctx, viewersKey(pid), minScore, "+inf")
	}

	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, err
	}

	for i, p := range polls {
		pid := p.ID.Hex()
		rawCounts, _ := voteCmds[i].Result()
		viewers, _ := viewerCmds[i].Result()
		result[pid] = PollLiveStats{
			Counts:      parseVoteMap(rawCounts),
			LiveViewers: viewers,
		}
	}
	return result, nil
}

func (s *RedisStore) HasVoted(ctx context.Context, pollID, voterHash string) (bool, string, error) {
	if voterHash == "" {
		return false, "", nil
	}
	pipe := s.client.Pipeline()
	isMemberCmd := pipe.SIsMember(ctx, votersKey(pollID), voterHash)
	choiceCmd := pipe.Get(ctx, voterChoiceKey(pollID, voterHash))
	_, err := pipe.Exec(ctx)
	if err != nil && !errors.Is(err, redis.Nil) {
		return false, "", err
	}

	hasVoted, err := isMemberCmd.Result()
	if err != nil {
		return false, "", err
	}
	choice, err := choiceCmd.Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return hasVoted, "", err
	}
	return hasVoted, choice, nil
}

// RecordVoteAtomic atomically guards against duplicate votes via SADD and increments
// the option counter via HINCRBY, returning the updated vote counts map.
func (s *RedisStore) RecordVoteAtomic(ctx context.Context, pollID, optionID, voterHash string) (map[string]int64, bool, error) {
	added, err := s.client.SAdd(ctx, votersKey(pollID), voterHash).Result()
	if err != nil {
		return nil, false, err
	}
	if added == 0 {
		return nil, true, nil
	}

	pipe := s.client.Pipeline()
	vKey := votesKey(pollID)
	pipe.Expire(ctx, votersKey(pollID), pollKeyTTL)
	pipe.HIncrBy(ctx, vKey, optionID, 1)
	pipe.Expire(ctx, vKey, pollKeyTTL)
	pipe.Expire(ctx, hydratedKey(pollID), pollKeyTTL)
	pipe.Set(ctx, voterChoiceKey(pollID, voterHash), optionID, pollKeyTTL)
	countsCmd := pipe.HGetAll(ctx, vKey)

	if _, err := pipe.Exec(ctx); err != nil {
		// Best-effort rollback of voter set membership if increment pipeline fails.
		_ = s.client.SRem(context.Background(), votersKey(pollID), voterHash).Err()
		return nil, false, err
	}

	raw, err := countsCmd.Result()
	if err != nil {
		return nil, false, err
	}
	return parseVoteMap(raw), false, nil
}

// CheckRateLimit increments a fixed-window counter and returns true if the request is allowed.
func (s *RedisStore) CheckRateLimit(ctx context.Context, scope, key string, limit int, window time.Duration) (bool, error) {
	rlKey := rateLimitKey(scope, key)
	count, err := s.client.Incr(ctx, rlKey).Result()
	if err != nil {
		return true, err
	}
	if count == 1 {
		_ = s.client.Expire(ctx, rlKey, window).Err()
	}
	return count <= int64(limit), nil
}

// JoinViewer registers a WebSocket connection in the poll's presence ZSET and reports whether
// the active viewer count changed.
func (s *RedisStore) JoinViewer(ctx context.Context, pollID, connID string) (int64, bool, error) {
	now := time.Now()
	cutoff := strconv.FormatInt(now.Add(-viewerStaleWindow).Unix(), 10)
	key := viewersKey(pollID)

	pipe := s.client.Pipeline()
	prunedCmd := pipe.ZRemRangeByScore(ctx, key, "-inf", cutoff)
	addedCmd := pipe.ZAdd(ctx, key, redis.Z{Score: float64(now.Unix()), Member: connID})
	pipe.Expire(ctx, key, 10*time.Minute)
	countCmd := pipe.ZCard(ctx, key)

	if _, err := pipe.Exec(ctx); err != nil {
		return 0, false, err
	}
	pruned, _ := prunedCmd.Result()
	added, _ := addedCmd.Result()
	count, _ := countCmd.Result()
	return count, (added > 0 || pruned > 0), nil
}

// RefreshViewer updates a viewer's heartbeat score and returns changed=true ONLY if
// the active viewer count actually changed (e.g., stale entries pruned or re-added).
func (s *RedisStore) RefreshViewer(ctx context.Context, pollID, connID string) (int64, bool, error) {
	return s.JoinViewer(ctx, pollID, connID)
}

// LeaveViewer removes a WebSocket connection from the poll's presence ZSET and reports
// whether the active viewer count changed.
func (s *RedisStore) LeaveViewer(ctx context.Context, pollID, connID string) (int64, bool, error) {
	cutoff := strconv.FormatInt(time.Now().Add(-viewerStaleWindow).Unix(), 10)
	key := viewersKey(pollID)

	pipe := s.client.Pipeline()
	removedCmd := pipe.ZRem(ctx, key, connID)
	prunedCmd := pipe.ZRemRangeByScore(ctx, key, "-inf", cutoff)
	countCmd := pipe.ZCard(ctx, key)

	if _, err := pipe.Exec(ctx); err != nil {
		return 0, false, err
	}
	removed, _ := removedCmd.Result()
	pruned, _ := prunedCmd.Result()
	count, _ := countCmd.Result()
	return count, (removed > 0 || pruned > 0), nil
}

func (s *RedisStore) GetLiveViewers(ctx context.Context, pollID string) (int64, error) {
	cutoff := strconv.FormatInt(time.Now().Add(-viewerStaleWindow).Unix(), 10)
	return s.client.ZCount(ctx, viewersKey(pollID), cutoff, "+inf").Result()
}

func (s *RedisStore) Publish(ctx context.Context, pollID string, event PubSubEvent) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	return s.client.Publish(ctx, updatesChannel(pollID), payload).Err()
}

func (s *RedisStore) Subscribe(ctx context.Context, pollID string) *redis.PubSub {
	return s.client.Subscribe(ctx, updatesChannel(pollID))
}

func (s *RedisStore) CleanupPoll(ctx context.Context, pollID string) error {
	pipe := s.client.Pipeline()
	pipe.Del(ctx,
		votesKey(pollID),
		hydratedKey(pollID),
		hydrateLockKey(pollID),
		votersKey(pollID),
		viewersKey(pollID),
	)
	_, err := pipe.Exec(ctx)
	return err
}

func parseVoteMap(raw map[string]string) map[string]int64 {
	counts := make(map[string]int64, len(raw))
	for k, v := range raw {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			counts[k] = n
		}
	}
	return counts
}
