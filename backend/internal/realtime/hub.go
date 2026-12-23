package realtime

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"pulsepoll-backend/internal/models"

	"github.com/gorilla/websocket"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = 30 * time.Second
	maxMessageSize = 1024
)

// Client represents a single WebSocket viewer connected to a poll room.
type Client struct {
	hub                   *Hub
	conn                  *websocket.Conn
	send                  chan []byte
	pollID                string
	connID                string
	voterHash             string
	isCreator             bool
	hasVoted              bool
	showResultsBeforeVote bool
	status                string
	closed                bool

	mu sync.RWMutex
}

func (c *Client) trySend(payload []byte) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed {
		return
	}
	select {
	case c.send <- payload:
	default:
		// Slow consumer; drop and let read/write pump close if backed up.
	}
}

func (c *Client) closeSend() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		c.closed = true
		close(c.send)
	}
}

func (c *Client) canSeeResults() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.showResultsBeforeVote || c.isCreator || c.hasVoted || c.status == models.PollStatusClosed
}

func (c *Client) markVoted() {
	c.mu.Lock()
	c.hasVoted = true
	c.mu.Unlock()
}

func (c *Client) setStatus(status string) {
	c.mu.Lock()
	c.status = status
	c.mu.Unlock()
}

type room struct {
	clients map[*Client]struct{}
	cancel  context.CancelFunc
}

// Hub manages per-poll WebSocket rooms with lazy Redis Pub/Sub subscriptions.
type Hub struct {
	store RealtimeStore
	mu    sync.RWMutex
	rooms map[string]*room
}

func NewHub(store RealtimeStore) *Hub {
	return &Hub{
		store: store,
		rooms: make(map[string]*room),
	}
}

// RegisterClient adds a client to a poll room, lazily subscribing to Redis Pub/Sub
// when the first client joins, and sends the initial snapshot (redacting counts if required).
func (h *Hub) RegisterClient(
	conn *websocket.Conn,
	poll *models.Poll,
	connID string,
	voterHash string,
	isCreator bool,
	hasVoted bool,
	liveCounts map[string]int64,
	now time.Time,
) *Client {
	pollID := poll.ID.Hex()
	effectiveStatus := poll.EffectiveStatus(now)

	client := &Client{
		hub:                   h,
		conn:                  conn,
		send:                  make(chan []byte, 64),
		pollID:                pollID,
		connID:                connID,
		voterHash:             voterHash,
		isCreator:             isCreator,
		hasVoted:              hasVoted,
		showResultsBeforeVote: poll.ShowResultsBeforeVote,
		status:                effectiveStatus,
	}

	h.mu.Lock()
	r, exists := h.rooms[pollID]
	if !exists {
		subCtx, cancel := context.WithCancel(context.Background())
		r = &room{
			clients: make(map[*Client]struct{}),
			cancel:  cancel,
		}
		h.rooms[pollID] = r
		go h.subscribeRoom(subCtx, pollID)
	}
	r.clients[client] = struct{}{}
	h.mu.Unlock()

	// Track presence in Redis; only publish presence_update if viewer count changed.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	viewers, changed, err := h.store.JoinViewer(ctx, pollID, connID)
	cancel()
	if err != nil {
		log.Printf("[WARN] redis JoinViewer failed for poll %s: %v", pollID, err)
	} else if changed {
		pubCtx, pubCancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = h.store.Publish(pubCtx, pollID, PubSubEvent{
			Type:        EventPresenceUpdate,
			PollID:      pollID,
			LiveViewers: viewers,
		})
		pubCancel()
	}

	// Send initial snapshot directly to this client (respecting show_results_before_vote).
	snapshot := buildSnapshotMessage(poll, liveCounts, viewers, client.canSeeResults(), effectiveStatus)
	if payload, err := json.Marshal(snapshot); err == nil {
		client.trySend(payload)
	}

	return client
}

// UnregisterClient removes a client from its room, unsubscribes from Redis Pub/Sub
// when the room becomes empty, and updates live presence.
func (h *Hub) UnregisterClient(client *Client) {
	h.mu.Lock()
	r, exists := h.rooms[client.pollID]
	if exists {
		if _, ok := r.clients[client]; ok {
			delete(r.clients, client)
			client.closeSend()
		}
		if len(r.clients) == 0 {
			r.cancel()
			delete(h.rooms, client.pollID)
		}
	}
	h.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	viewers, changed, err := h.store.LeaveViewer(ctx, client.pollID, client.connID)
	cancel()
	if err == nil && changed {
		pubCtx, pubCancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = h.store.Publish(pubCtx, client.pollID, PubSubEvent{
			Type:        EventPresenceUpdate,
			PollID:      client.pollID,
			LiveViewers: viewers,
		})
		pubCancel()
	}
}

// Shutdown closes all active rooms and cancels all Redis Pub/Sub listeners cleanly.
func (h *Hub) Shutdown() {
	h.mu.Lock()
	defer h.mu.Unlock()

	for pollID, r := range h.rooms {
		r.cancel()
		for c := range r.clients {
			c.closeSend()
			_ = c.conn.Close()
		}
		delete(h.rooms, pollID)
	}
}

func (h *Hub) subscribeRoom(ctx context.Context, pollID string) {
	pubsub := h.store.Subscribe(ctx, pollID)
	if pubsub == nil {
		return
	}
	defer func() {
		_ = pubsub.Close()
	}()

	ch := pubsub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			var event PubSubEvent
			if err := json.Unmarshal([]byte(msg.Payload), &event); err != nil {
				log.Printf("[WARN] invalid pubsub payload for poll %s: %v", pollID, err)
				continue
			}
			h.dispatchEvent(pollID, event)
		}
	}
}

// BroadcastEvent fans out an event to all local WebSocket clients in the poll room.
// In production it is invoked by the Redis Pub/Sub listener; tests can also call it directly.
func (h *Hub) BroadcastEvent(pollID string, event PubSubEvent) {
	h.dispatchEvent(pollID, event)
}

// dispatchEvent fans out a Redis Pub/Sub event to every local client in the poll room,
// enforcing per-client visibility rules for show_results_before_vote.
func (h *Hub) dispatchEvent(pollID string, event PubSubEvent) {
	h.mu.RLock()
	r, exists := h.rooms[pollID]
	if !exists {
		h.mu.RUnlock()
		return
	}
	clients := make([]*Client, 0, len(r.clients))
	for c := range r.clients {
		clients = append(clients, c)
	}
	h.mu.RUnlock()

	for _, c := range clients {
		msg := BuildClientMessage(c, event)
		payload, err := json.Marshal(msg)
		if err != nil {
			continue
		}
		c.trySend(payload)
	}
}

// BuildClientMessage produces the sanitized WebSocket message for a specific client,
// ensuring unvoted non-creator clients never receive per-option counts when results are hidden.
func BuildClientMessage(c *Client, event PubSubEvent) WSMessage {
	switch event.Type {
	case EventVoteUpdate:
		if event.VoterHash != "" && c.voterHash == event.VoterHash {
			c.markVoted()
		}
		total := event.TotalVotes
		canSee := c.canSeeResults()
		hidden := !canSee
		msg := WSMessage{
			Type:          EventVoteUpdate,
			PollID:        event.PollID,
			TotalVotes:    &total,
			ResultsHidden: &hidden,
		}
		if canSee {
			msg.Options = event.Options
		}
		return msg

	case EventStatusUpdate:
		c.setStatus(event.Status)
		msg := WSMessage{
			Type:   EventStatusUpdate,
			PollID: event.PollID,
			Status: event.Status,
		}
		if c.canSeeResults() && len(event.Options) > 0 {
			total := event.TotalVotes
			hidden := false
			msg.TotalVotes = &total
			msg.ResultsHidden = &hidden
			msg.Options = event.Options
		}
		return msg

	case EventPresenceUpdate:
		viewers := event.LiveViewers
		return WSMessage{
			Type:        EventPresenceUpdate,
			PollID:      event.PollID,
			LiveViewers: &viewers,
		}

	case EventPollDeleted:
		return WSMessage{
			Type:   EventPollDeleted,
			PollID: event.PollID,
		}

	default:
		return WSMessage{
			Type:   event.Type,
			PollID: event.PollID,
		}
	}
}

func buildSnapshotMessage(poll *models.Poll, liveCounts map[string]int64, liveViewers int64, revealCounts bool, effectiveStatus string) WSMessage {
	opts := make([]OptionCount, 0, len(poll.Options))
	var total int64
	for _, o := range poll.Options {
		count := o.Votes
		if liveCounts != nil {
			if c, ok := liveCounts[o.ID]; ok {
				count = c
			}
		}
		total += count
		oc := OptionCount{
			ID:   o.ID,
			Text: o.Text,
		}
		if revealCounts {
			v := count
			oc.Votes = &v
		}
		opts = append(opts, oc)
	}
	hidden := !revealCounts
	return WSMessage{
		Type:          EventSnapshot,
		PollID:        poll.ID.Hex(),
		Status:        effectiveStatus,
		ExpiresAt:     poll.ExpiresAt,
		TotalVotes:    &total,
		LiveViewers:   &liveViewers,
		ResultsHidden: &hidden,
		Options:       opts,
	}
}

// ReadPump reads control/pong frames from the client and cleans up on disconnect.
func (c *Client) ReadPump() {
	defer func() {
		c.hub.UnregisterClient(c)
		_ = c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
		// Refresh viewer presence in Redis; only publish if count actually changed.
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		viewers, changed, err := c.hub.store.RefreshViewer(ctx, c.pollID, c.connID)
		cancel()
		if err == nil && changed {
			pubCtx, pubCancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = c.hub.store.Publish(pubCtx, c.pollID, PubSubEvent{
				Type:        EventPresenceUpdate,
				PollID:      c.pollID,
				LiveViewers: viewers,
			})
			pubCancel()
		}
		return nil
	})

	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			break
		}
	}
}

// WritePump writes queued outbound messages and periodic pings to the WebSocket connection.
func (c *Client) WritePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
