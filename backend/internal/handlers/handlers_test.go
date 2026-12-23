package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"pulsepoll-backend/internal/config"
	"pulsepoll-backend/internal/models"
	"pulsepoll-backend/internal/realtime"
	"pulsepoll-backend/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// --- In-memory fakes for fast, deterministic handler tests ---

type fakeUserRepo struct {
	mu    sync.Mutex
	users map[string]*models.User
}

func newFakeUserRepo() *fakeUserRepo {
	return &fakeUserRepo{users: make(map[string]*models.User)}
}

func (r *fakeUserRepo) Create(_ context.Context, user *models.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range r.users {
		if u.Email == user.Email {
			return models.ErrEmailExists
		}
	}
	user.ID = primitive.NewObjectID()
	cp := *user
	r.users[user.ID.Hex()] = &cp
	return nil
}

func (r *fakeUserRepo) FindByEmail(_ context.Context, email string) (*models.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range r.users {
		if u.Email == email {
			cp := *u
			return &cp, nil
		}
	}
	return nil, models.ErrNotFound
}

func (r *fakeUserRepo) FindByID(_ context.Context, id primitive.ObjectID) (*models.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id.Hex()]
	if !ok {
		return nil, models.ErrNotFound
	}
	cp := *u
	return &cp, nil
}

type fakePollRepo struct {
	mu    sync.Mutex
	polls map[string]*models.Poll
}

func newFakePollRepo() *fakePollRepo {
	return &fakePollRepo{polls: make(map[string]*models.Poll)}
}

func (r *fakePollRepo) Create(_ context.Context, poll *models.Poll) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if poll.ID.IsZero() {
		poll.ID = primitive.NewObjectID()
	}
	cp := *poll
	cp.Options = append([]models.PollOption(nil), poll.Options...)
	r.polls[poll.ID.Hex()] = &cp
	return nil
}

func (r *fakePollRepo) FindByID(_ context.Context, id primitive.ObjectID) (*models.Poll, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.polls[id.Hex()]
	if !ok {
		return nil, models.ErrNotFound
	}
	cp := *p
	cp.Options = append([]models.PollOption(nil), p.Options...)
	return &cp, nil
}

func (r *fakePollRepo) FindBySlug(_ context.Context, slug string) (*models.Poll, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range r.polls {
		if p.Slug == slug {
			cp := *p
			cp.Options = append([]models.PollOption(nil), p.Options...)
			return &cp, nil
		}
	}
	return nil, models.ErrNotFound
}

func (r *fakePollRepo) FindByCreatorID(_ context.Context, creatorID primitive.ObjectID) ([]*models.Poll, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]*models.Poll, 0)
	for _, p := range r.polls {
		if p.CreatorID == creatorID {
			cp := *p
			cp.Options = append([]models.PollOption(nil), p.Options...)
			out = append(out, &cp)
		}
	}
	return out, nil
}

func (r *fakePollRepo) UpdateStatus(_ context.Context, id primitive.ObjectID, status string, updatedAt time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.polls[id.Hex()]
	if !ok {
		return models.ErrNotFound
	}
	p.Status = status
	p.UpdatedAt = updatedAt
	return nil
}

func (r *fakePollRepo) Delete(_ context.Context, id primitive.ObjectID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.polls[id.Hex()]; !ok {
		return models.ErrNotFound
	}
	delete(r.polls, id.Hex())
	return nil
}

func (r *fakePollRepo) IncrementOptionVote(_ context.Context, pollID primitive.ObjectID, optionID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.polls[pollID.Hex()]
	if !ok {
		return models.ErrNotFound
	}
	for i := range p.Options {
		if p.Options[i].ID == optionID {
			p.Options[i].Votes++
			p.TotalVotes++
			return nil
		}
	}
	return nil
}

type fakeVoteRepo struct {
	mu    sync.Mutex
	votes []models.Vote
}

func newFakeVoteRepo() *fakeVoteRepo { return &fakeVoteRepo{} }

func (r *fakeVoteRepo) Create(_ context.Context, vote *models.Vote) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, v := range r.votes {
		if v.PollID == vote.PollID && v.VoterHash == vote.VoterHash {
			return models.ErrAlreadyVoted
		}
	}
	r.votes = append(r.votes, *vote)
	return nil
}

func (r *fakeVoteRepo) FindVoterChoicesByPollID(_ context.Context, pollID primitive.ObjectID) ([]models.VoterChoice, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]models.VoterChoice, 0)
	for _, v := range r.votes {
		if v.PollID == pollID {
			out = append(out, models.VoterChoice{VoterHash: v.VoterHash, OptionID: v.OptionID})
		}
	}
	return out, nil
}

func (r *fakeVoteRepo) DeleteByPollID(_ context.Context, pollID primitive.ObjectID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	kept := make([]models.Vote, 0, len(r.votes))
	for _, v := range r.votes {
		if v.PollID != pollID {
			kept = append(kept, v)
		}
	}
	r.votes = kept
	return nil
}

type fakeRealtimeStore struct {
	mu         sync.Mutex
	hydrated   map[string]bool
	votes      map[string]map[string]int64
	voters     map[string]map[string]string // pollID -> voterHash -> optionID
	viewers    map[string]map[string]struct{}
	rateLimits map[string]int
	published  []realtime.PubSubEvent
	onPublish  func(pollID string, event realtime.PubSubEvent)
}

func newFakeRealtimeStore() *fakeRealtimeStore {
	return &fakeRealtimeStore{
		hydrated:   make(map[string]bool),
		votes:      make(map[string]map[string]int64),
		voters:     make(map[string]map[string]string),
		viewers:    make(map[string]map[string]struct{}),
		rateLimits: make(map[string]int),
	}
}

func (s *fakeRealtimeStore) FlushCache() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hydrated = make(map[string]bool)
	s.votes = make(map[string]map[string]int64)
	s.voters = make(map[string]map[string]string)
}

func (s *fakeRealtimeStore) Ping(_ context.Context) error { return nil }
func (s *fakeRealtimeStore) Close() error                 { return nil }

func (s *fakeRealtimeStore) EnsureHydrated(ctx context.Context, poll *models.Poll, fetchVoters realtime.VoterFetcher) error {
	pid := poll.ID.Hex()
	s.mu.Lock()
	if s.hydrated[pid] {
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()

	var choices []models.VoterChoice
	if fetchVoters != nil {
		var err error
		choices, err = fetchVoters(ctx, poll.ID)
		if err != nil {
			return err
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.votes[pid] = make(map[string]int64, len(poll.Options))
	for _, o := range poll.Options {
		s.votes[pid][o.ID] = o.Votes
	}
	s.voters[pid] = make(map[string]string, len(choices))
	for _, vc := range choices {
		s.voters[pid][vc.VoterHash] = vc.OptionID
	}
	s.hydrated[pid] = true
	return nil
}

func (s *fakeRealtimeStore) GetVoteCounts(_ context.Context, pollID string) (map[string]int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]int64)
	for k, v := range s.votes[pollID] {
		out[k] = v
	}
	return out, nil
}

func (s *fakeRealtimeStore) GetPollsLiveStats(ctx context.Context, polls []*models.Poll, fetchVoters realtime.VoterFetcher) (map[string]realtime.PollLiveStats, error) {
	res := make(map[string]realtime.PollLiveStats, len(polls))
	for _, p := range polls {
		_ = s.EnsureHydrated(ctx, p, fetchVoters)
		counts, _ := s.GetVoteCounts(ctx, p.ID.Hex())
		res[p.ID.Hex()] = realtime.PollLiveStats{Counts: counts, LiveViewers: 0}
	}
	return res, nil
}

func (s *fakeRealtimeStore) HasVoted(_ context.Context, pollID, voterHash string) (bool, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	opt, ok := s.voters[pollID][voterHash]
	return ok, opt, nil
}

func (s *fakeRealtimeStore) RecordVoteAtomic(_ context.Context, pollID, optionID, voterHash string) (map[string]int64, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.voters[pollID] == nil {
		s.voters[pollID] = make(map[string]string)
	}
	if _, exists := s.voters[pollID][voterHash]; exists {
		return nil, true, nil
	}
	s.voters[pollID][voterHash] = optionID
	if s.votes[pollID] == nil {
		s.votes[pollID] = make(map[string]int64)
	}
	s.votes[pollID][optionID]++
	out := make(map[string]int64, len(s.votes[pollID]))
	for k, v := range s.votes[pollID] {
		out[k] = v
	}
	return out, false, nil
}

func (s *fakeRealtimeStore) CheckRateLimit(_ context.Context, scope, key string, limit int, _ time.Duration) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := scope + ":" + key
	s.rateLimits[k]++
	return s.rateLimits[k] <= limit, nil
}

func (s *fakeRealtimeStore) JoinViewer(_ context.Context, pollID, connID string) (int64, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.viewers[pollID] == nil {
		s.viewers[pollID] = make(map[string]struct{})
	}
	_, exists := s.viewers[pollID][connID]
	s.viewers[pollID][connID] = struct{}{}
	return int64(len(s.viewers[pollID])), !exists, nil
}
func (s *fakeRealtimeStore) RefreshViewer(_ context.Context, pollID, connID string) (int64, bool, error) {
	return s.JoinViewer(context.Background(), pollID, connID)
}
func (s *fakeRealtimeStore) LeaveViewer(_ context.Context, pollID, connID string) (int64, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.viewers[pollID] == nil {
		return 0, false, nil
	}
	_, exists := s.viewers[pollID][connID]
	delete(s.viewers[pollID], connID)
	return int64(len(s.viewers[pollID])), exists, nil
}
func (s *fakeRealtimeStore) GetLiveViewers(_ context.Context, pollID string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return int64(len(s.viewers[pollID])), nil
}
func (s *fakeRealtimeStore) Publish(_ context.Context, pollID string, event realtime.PubSubEvent) error {
	s.mu.Lock()
	s.published = append(s.published, event)
	cb := s.onPublish
	s.mu.Unlock()
	if cb != nil {
		cb(pollID, event)
	}
	return nil
}
func (s *fakeRealtimeStore) Subscribe(_ context.Context, _ string) *redis.PubSub { return nil }
func (s *fakeRealtimeStore) CleanupPoll(_ context.Context, pollID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.hydrated, pollID)
	delete(s.votes, pollID)
	delete(s.voters, pollID)
	return nil
}

// --- Test Harness ---

func setupTestEnv(t *testing.T, voteRateLimit int) (*gin.Engine, *fakePollRepo, *fakeVoteRepo, *fakeRealtimeStore, func()) {
	t.Helper()
	cfg := &config.Config{
		Port:             "8080",
		GinMode:          gin.TestMode,
		AllowedOrigins:   []string{"http://localhost:5173"},
		JWTSecret:        "test-secret-key-32-chars-minimum!",
		JWTExpiry:        24 * time.Hour,
		VoteRateLimitMin: voteRateLimit,
		AuthRateLimitMin: 50,
	}

	userRepo := newFakeUserRepo()
	pollRepo := newFakePollRepo()
	voteRepo := newFakeVoteRepo()
	store := newFakeRealtimeStore()

	authSvc := service.NewAuthService(userRepo, store, cfg.JWTSecret, cfg.JWTExpiry, cfg.AuthRateLimitMin)
	pollSvc := service.NewPollService(pollRepo, voteRepo, store, cfg.VoteRateLimitMin)
	hub := realtime.NewHub(store)
	store.onPublish = hub.BroadcastEvent
	healthHandler := NewHealthHandler(func(context.Context) error { return nil }, store)

	router := NewRouter(cfg, authSvc, pollSvc, hub, healthHandler)
	return router, pollRepo, voteRepo, store, func() {
		hub.Shutdown()
		pollSvc.Close()
	}
}

func doJSON(t *testing.T, r *gin.Engine, method, path string, body interface{}, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func signupUser(t *testing.T, r *gin.Engine, name, email, password string) string {
	t.Helper()
	w := doJSON(t, r, http.MethodPost, "/api/auth/signup", map[string]string{
		"name":     name,
		"email":    email,
		"password": password,
	}, nil)
	if w.Code != http.StatusCreated {
		t.Fatalf("signup failed: status=%d body=%s", w.Code, w.Body.String())
	}
	var resp models.AuthResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode signup response: %v", err)
	}
	return resp.Token
}

func TestAuthSignupLoginAndValidation(t *testing.T) {
	r, _, _, _, cleanup := setupTestEnv(t, 15)
	defer cleanup()

	// Weak password rejected
	w := doJSON(t, r, http.MethodPost, "/api/auth/signup", map[string]string{
		"name":     "Alice",
		"email":    "alice@example.com",
		"password": "short",
	}, nil)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for weak password, got %d", w.Code)
	}

	// Invalid email rejected
	w = doJSON(t, r, http.MethodPost, "/api/auth/signup", map[string]string{
		"name":     "Bob",
		"email":    "not-an-email",
		"password": "Password123",
	}, nil)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid email, got %d", w.Code)
	}

	// Valid signup succeeds and never exposes password_hash
	w = doJSON(t, r, http.MethodPost, "/api/auth/signup", map[string]string{
		"name":     "Alice",
		"email":    "alice@example.com",
		"password": "Password123",
	}, nil)
	if w.Code != http.StatusCreated {
		t.Fatalf("signup failed: status=%d body=%s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "password_hash") {
		t.Fatalf("signup response leaked password_hash: %s", w.Body.String())
	}
	var signupResp models.AuthResponse
	_ = json.Unmarshal(w.Body.Bytes(), &signupResp)
	token := signupResp.Token

	// Valid login never exposes password_hash
	w = doJSON(t, r, http.MethodPost, "/api/auth/login", map[string]string{
		"email":    "alice@example.com",
		"password": "Password123",
	}, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on login, got %d", w.Code)
	}
	if strings.Contains(w.Body.String(), "password_hash") {
		t.Fatalf("login response leaked password_hash: %s", w.Body.String())
	}

	// Duplicate email returns 409
	w = doJSON(t, r, http.MethodPost, "/api/auth/signup", map[string]string{
		"name":     "Alice 2",
		"email":    "ALICE@example.com",
		"password": "Password123",
	}, nil)
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate email, got %d", w.Code)
	}

	// Wrong password returns 401
	w = doJSON(t, r, http.MethodPost, "/api/auth/login", map[string]string{
		"email":    "alice@example.com",
		"password": "WrongPassword1",
	}, nil)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong password, got %d", w.Code)
	}

	// /api/auth/me requires JWT
	w = doJSON(t, r, http.MethodGet, "/api/auth/me", nil, nil)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without JWT, got %d", w.Code)
	}
	w = doJSON(t, r, http.MethodGet, "/api/auth/me", nil, map[string]string{
		"Authorization": "Bearer " + token,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid JWT, got %d", w.Code)
	}
	if strings.Contains(w.Body.String(), "password_hash") {
		t.Fatalf("/api/auth/me leaked password_hash: %s", w.Body.String())
	}

	// Unauthenticated POST /api/polls returns 401
	w = doJSON(t, r, http.MethodPost, "/api/polls", map[string]interface{}{
		"question": "Should fail?",
		"options":  []string{"Yes", "No"},
	}, nil)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated poll create, got %d", w.Code)
	}
}

func TestPollValidationOwnershipAndVotingFlow(t *testing.T) {
	r, _, _, store, cleanup := setupTestEnv(t, 15)
	defer cleanup()

	creatorToken := signupUser(t, r, "Creator", "creator@example.com", "Creator123")
	otherToken := signupUser(t, r, "Other", "other@example.com", "OtherUser123")

	// Duplicate options rejected
	w := doJSON(t, r, http.MethodPost, "/api/polls", map[string]interface{}{
		"question": "Best backend language?",
		"options":  []string{"Go", "go"},
	}, map[string]string{"Authorization": "Bearer " + creatorToken})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for duplicate options, got %d: %s", w.Code, w.Body.String())
	}

	// <2 options, >10 options, whitespace option, and short question rejected
	invalidPayloads := []map[string]interface{}{
		{"question": "Hi", "options": []string{"A", "B"}},
		{"question": "Too few options?", "options": []string{"Only one"}},
		{"question": "Whitespace option?", "options": []string{"Valid", "   "}},
		{"question": "Too many options?", "options": []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11"}},
	}
	for idx, payload := range invalidPayloads {
		w = doJSON(t, r, http.MethodPost, "/api/polls", payload, map[string]string{"Authorization": "Bearer " + creatorToken})
		if w.Code != http.StatusBadRequest {
			t.Fatalf("invalidPayload[%d]: expected 400, got %d: %s", idx, w.Code, w.Body.String())
		}
	}

	// Create valid poll with show_results_before_vote=false
	w = doJSON(t, r, http.MethodPost, "/api/polls", map[string]interface{}{
		"question":                 "Favorite database?",
		"options":                  []string{"MongoDB", "Redis", "PostgreSQL"},
		"show_results_before_vote": false,
	}, map[string]string{"Authorization": "Bearer " + creatorToken})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating poll, got %d: %s", w.Code, w.Body.String())
	}

	var createResp struct {
		Poll models.PollResponse `json:"poll"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &createResp)
	poll := createResp.Poll

	// Non-owner cannot close or delete poll (403)
	w = doJSON(t, r, http.MethodPatch, "/api/polls/"+poll.ID+"/status", map[string]string{
		"status": "closed",
	}, map[string]string{"Authorization": "Bearer " + otherToken})
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-owner status update, got %d", w.Code)
	}

	// Public viewer before voting sees results_hidden=true and no per-option counts
	voterToken := "voter-uuid-1234567890"
	w = doJSON(t, r, http.MethodGet, "/api/polls/slug/"+poll.Slug, nil, map[string]string{
		"X-Voter-Token": voterToken,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 getting public poll, got %d", w.Code)
	}
	var pubResp models.PublicPollResponse
	_ = json.Unmarshal(w.Body.Bytes(), &pubResp)
	if !pubResp.Poll.ResultsHidden {
		t.Fatalf("expected results_hidden=true before voting")
	}
	if pubResp.Poll.Options[0].Votes != nil {
		t.Fatalf("expected option votes to be nil when results are hidden")
	}

	// Invalid option ID rejected with 400
	w = doJSON(t, r, http.MethodPost, "/api/polls/slug/"+poll.Slug+"/vote", map[string]string{
		"option_id": "opt_999",
	}, map[string]string{"X-Voter-Token": voterToken})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid option, got %d", w.Code)
	}

	// Valid vote succeeds and unlocks counts
	w = doJSON(t, r, http.MethodPost, "/api/polls/slug/"+poll.Slug+"/vote", map[string]string{
		"option_id": "opt_1",
	}, map[string]string{"X-Voter-Token": voterToken})
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 casting vote, got %d: %s", w.Code, w.Body.String())
	}
	var voteResp models.VoteResponse
	_ = json.Unmarshal(w.Body.Bytes(), &voteResp)
	if voteResp.Poll.ResultsHidden || voteResp.Poll.TotalVotes != 1 || *voteResp.Poll.Options[0].Votes != 1 {
		t.Fatalf("unexpected vote response: %+v", voteResp)
	}

	// Duplicate vote returns 409
	w = doJSON(t, r, http.MethodPost, "/api/polls/slug/"+poll.Slug+"/vote", map[string]string{
		"option_id": "opt_2",
	}, map[string]string{"X-Voter-Token": voterToken})
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate vote, got %d", w.Code)
	}

	// Simulate Redis restart/eviction after async MongoDB sync completes:
	// Wait briefly for persistWorker, flush Redis cache, then re-verify duplicate vote is STILL blocked!
	time.Sleep(50 * time.Millisecond)
	store.FlushCache()

	w = doJSON(t, r, http.MethodPost, "/api/polls/slug/"+poll.Slug+"/vote", map[string]string{
		"option_id": "opt_2",
	}, map[string]string{"X-Voter-Token": voterToken})
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409 after Redis cache flush & MongoDB hydration, got %d: %s", w.Code, w.Body.String())
	}
}

func TestEffectiveExpiryStatusBlocksVotes(t *testing.T) {
	r, pollRepo, _, _, cleanup := setupTestEnv(t, 15)
	defer cleanup()

	past := time.Now().UTC().Add(-5 * time.Minute)
	expiredPoll := &models.Poll{
		Slug:                  "expired1",
		CreatorID:             primitive.NewObjectID(),
		Question:              "Already expired poll?",
		Options:               []models.PollOption{{ID: "opt_1", Text: "Yes"}, {ID: "opt_2", Text: "No"}},
		Status:                models.PollStatusOpen, // stored as "open" in DB, but expires_at is past
		ShowResultsBeforeVote: false,
		ExpiresAt:             &past,
		CreatedAt:             past.Add(-1 * time.Hour),
		UpdatedAt:             past.Add(-1 * time.Hour),
	}
	_ = pollRepo.Create(context.Background(), expiredPoll)

	// GET should compute effective status = "closed" and reveal results
	w := doJSON(t, r, http.MethodGet, "/api/polls/slug/expired1", nil, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var pub models.PublicPollResponse
	_ = json.Unmarshal(w.Body.Bytes(), &pub)
	if pub.Poll.Status != models.PollStatusClosed {
		t.Fatalf("expected effective status=closed, got %q", pub.Poll.Status)
	}
	if pub.Poll.ResultsHidden {
		t.Fatalf("expected results to be revealed on expired poll")
	}

	// Voting on expired poll must return 409 POLL_CLOSED
	w = doJSON(t, r, http.MethodPost, "/api/polls/slug/expired1/vote", map[string]string{
		"option_id": "opt_1",
	}, map[string]string{"X-Voter-Token": "voter-token-abcdef"})
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409 POLL_CLOSED, got %d", w.Code)
	}
}

func TestVoteRateLimit(t *testing.T) {
	r, pollRepo, _, _, cleanup := setupTestEnv(t, 2) // allow max 2 votes/min per IP
	defer cleanup()

	p := &models.Poll{
		Slug:      "ratelim1",
		CreatorID: primitive.NewObjectID(),
		Question:  "Rate limit test?",
		Options:   []models.PollOption{{ID: "opt_1", Text: "A"}, {ID: "opt_2", Text: "B"}},
		Status:    models.PollStatusOpen,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	_ = pollRepo.Create(context.Background(), p)

	headers := func(tok string) map[string]string {
		return map[string]string{
			"X-Voter-Token":   tok,
			"X-Forwarded-For": "203.0.113.99",
		}
	}

	for i, tok := range []string{"voter-11111111", "voter-22222222"} {
		w := doJSON(t, r, http.MethodPost, "/api/polls/slug/ratelim1/vote", map[string]string{"option_id": "opt_1"}, headers(tok))
		if w.Code != http.StatusOK {
			t.Fatalf("attempt %d expected 200, got %d", i+1, w.Code)
		}
	}

	// 3rd attempt from same IP should hit 429
	w := doJSON(t, r, http.MethodPost, "/api/polls/slug/ratelim1/vote", map[string]string{"option_id": "opt_1"}, headers("voter-33333333"))
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 RATE_LIMITED, got %d", w.Code)
	}
}

func readWSMessage(t *testing.T, conn *websocket.Conn, timeout time.Duration) realtime.WSMessage {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	_, data, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read WS message failed: %v", err)
	}
	var msg realtime.WSMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		t.Fatalf("decode WS message %q: %v", string(data), err)
	}
	return msg
}

func readWSEventType(t *testing.T, conn *websocket.Conn, wantType string, timeout time.Duration) realtime.WSMessage {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			t.Fatalf("timed out waiting for WS event %q", wantType)
		}
		msg := readWSMessage(t, conn, remaining)
		if msg.Type == wantType {
			return msg
		}
	}
}

func TestLiveMultiWindowWebSocketFlow(t *testing.T) {
	r, _, _, _, cleanup := setupTestEnv(t, 20)
	defer cleanup()

	srv := httptest.NewServer(r)
	defer srv.Close()

	creatorToken := signupUser(t, r, "Host", "host@example.com", "HostPass123")
	w := doJSON(t, r, http.MethodPost, "/api/polls", map[string]interface{}{
		"question":                 "Hidden results live WS test?",
		"options":                  []string{"Alpha", "Beta"},
		"show_results_before_vote": false,
	}, map[string]string{"Authorization": "Bearer " + creatorToken})
	if w.Code != http.StatusCreated {
		t.Fatalf("create poll failed: %d %s", w.Code, w.Body.String())
	}
	var createResp struct {
		Poll models.PollResponse `json:"poll"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &createResp)
	poll := createResp.Poll

	wsBase := "ws" + strings.TrimPrefix(srv.URL, "http")
	dialer := websocket.DefaultDialer

	// Unauthorized Origin rejected with 403
	badHeaders := http.Header{"Origin": []string{"https://evil.example"}}
	if _, resp, err := dialer.Dial(wsBase+"/ws/polls/"+poll.Slug+"?voter_token=bad-origin-tok", badHeaders); err == nil {
		t.Fatalf("expected unauthorized origin to be rejected")
	} else if resp != nil && resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for bad WS origin, got %d", resp.StatusCode)
	}

	okHeaders := http.Header{"Origin": []string{"http://localhost:5173"}}
	connA, _, err := dialer.Dial(wsBase+"/ws/polls/"+poll.Slug+"?voter_token=window-a-token-123", okHeaders)
	if err != nil {
		t.Fatalf("dial window A failed: %v", err)
	}
	defer connA.Close()

	snapA := readWSEventType(t, connA, realtime.EventSnapshot, 2*time.Second)
	if snapA.ResultsHidden == nil || !*snapA.ResultsHidden {
		t.Fatalf("expected snapshot A results_hidden=true, got %+v", snapA)
	}
	for _, opt := range snapA.Options {
		if opt.Votes != nil {
			t.Fatalf("expected snapshot A option votes masked, got %+v", snapA.Options)
		}
	}

	connB, _, err := dialer.Dial(wsBase+"/ws/polls/"+poll.Slug+"?voter_token=window-b-token-456", okHeaders)
	if err != nil {
		t.Fatalf("dial window B failed: %v", err)
	}
	defer connB.Close()

	snapB := readWSEventType(t, connB, realtime.EventSnapshot, 2*time.Second)
	if snapB.LiveViewers == nil || *snapB.LiveViewers != 2 {
		t.Fatalf("expected snapshot B live_viewers=2, got %+v", snapB.LiveViewers)
	}

	// Vote from Window A -> A unlocks counts, B still sees masked counts with total_votes=1
	w = doJSON(t, r, http.MethodPost, "/api/polls/slug/"+poll.Slug+"/vote", map[string]string{
		"option_id": "opt_1",
	}, map[string]string{"X-Voter-Token": "window-a-token-123"})
	if w.Code != http.StatusOK {
		t.Fatalf("vote A failed: %d %s", w.Code, w.Body.String())
	}

	updA := readWSEventType(t, connA, realtime.EventVoteUpdate, 2*time.Second)
	if updA.ResultsHidden == nil || *updA.ResultsHidden || len(updA.Options) != 2 || *updA.Options[0].Votes != 1 {
		t.Fatalf("expected Window A unlocked vote_update, got %+v", updA)
	}

	updB := readWSEventType(t, connB, realtime.EventVoteUpdate, 2*time.Second)
	if updB.ResultsHidden == nil || !*updB.ResultsHidden || len(updB.Options) != 0 {
		t.Fatalf("expected Window B masked vote_update, got %+v", updB)
	}
	if updB.TotalVotes == nil || *updB.TotalVotes != 1 {
		t.Fatalf("expected Window B total_votes=1, got %+v", updB.TotalVotes)
	}

	// Vote from Window B -> B unlocks immediately with total_votes=2
	w = doJSON(t, r, http.MethodPost, "/api/polls/slug/"+poll.Slug+"/vote", map[string]string{
		"option_id": "opt_2",
	}, map[string]string{"X-Voter-Token": "window-b-token-456"})
	if w.Code != http.StatusOK {
		t.Fatalf("vote B failed: %d %s", w.Code, w.Body.String())
	}
	updB2 := readWSEventType(t, connB, realtime.EventVoteUpdate, 2*time.Second)
	if updB2.ResultsHidden == nil || *updB2.ResultsHidden || *updB2.TotalVotes != 2 {
		t.Fatalf("expected Window B unlocked with total_votes=2, got %+v", updB2)
	}

	// Close poll -> status_update received live
	w = doJSON(t, r, http.MethodPatch, "/api/polls/"+poll.ID+"/status", map[string]string{
		"status": "closed",
	}, map[string]string{"Authorization": "Bearer " + creatorToken})
	if w.Code != http.StatusOK {
		t.Fatalf("close poll failed: %d %s", w.Code, w.Body.String())
	}
	statusMsg := readWSEventType(t, connB, realtime.EventStatusUpdate, 2*time.Second)
	if statusMsg.Status != models.PollStatusClosed {
		t.Fatalf("expected status_update closed, got %+v", statusMsg)
	}

	// Delete poll -> poll_deleted received live
	w = doJSON(t, r, http.MethodDelete, "/api/polls/"+poll.ID, nil, map[string]string{
		"Authorization": "Bearer " + creatorToken,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("delete poll failed: %d %s", w.Code, w.Body.String())
	}
	delMsg := readWSEventType(t, connB, realtime.EventPollDeleted, 2*time.Second)
	if delMsg.PollID != poll.ID {
		t.Fatalf("expected poll_deleted for %s, got %+v", poll.ID, delMsg)
	}
}

func TestGracefulShutdownDrainsVotes(t *testing.T) {
	pollRepo := newFakePollRepo()
	voteRepo := newFakeVoteRepo()
	store := newFakeRealtimeStore()
	svc := service.NewPollService(pollRepo, voteRepo, store, 100)

	poll := &models.Poll{
		Slug:      "drain001",
		CreatorID: primitive.NewObjectID(),
		Question:  "Drain queue test?",
		Options:   []models.PollOption{{ID: "opt_1", Text: "A"}, {ID: "opt_2", Text: "B"}},
		Status:    models.PollStatusOpen,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	_ = pollRepo.Create(context.Background(), poll)

	const total = 15
	for i := 0; i < total; i++ {
		tok := "drain-voter-" + primitive.NewObjectID().Hex()
		if _, err := svc.CastVote(context.Background(), "drain001", "opt_1", tok, "198.51.100.1"); err != nil {
			t.Fatalf("vote %d failed: %v", i, err)
		}
	}

	// Close must block until all queued async MongoDB persistence jobs finish.
	svc.Close()

	saved, err := voteRepo.FindVoterChoicesByPollID(context.Background(), poll.ID)
	if err != nil {
		t.Fatalf("FindVoterChoicesByPollID failed: %v", err)
	}
	if len(saved) != total {
		t.Fatalf("expected %d durable votes after Close(), got %d", total, len(saved))
	}
	persistedPoll, _ := pollRepo.FindByID(context.Background(), poll.ID)
	if persistedPoll.TotalVotes != total {
		t.Fatalf("expected persisted TotalVotes=%d, got %d", total, persistedPoll.TotalVotes)
	}
}
