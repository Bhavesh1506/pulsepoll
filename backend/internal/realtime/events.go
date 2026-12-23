package realtime

import "time"

const (
	EventSnapshot       = "snapshot"
	EventVoteUpdate     = "vote_update"
	EventPresenceUpdate = "presence_update"
	EventStatusUpdate   = "status_update"
	EventPollDeleted    = "poll_deleted"
)

type OptionCount struct {
	ID    string `json:"id"`
	Text  string `json:"text,omitempty"`
	Votes *int64 `json:"votes,omitempty"`
}

// PubSubEvent is the internal payload published to Redis channel `poll:{id}:updates`.
// VoterHash is used by the Hub to unlock results for the voter's own WebSocket connection(s)
// and is never serialized to outbound client messages.
type PubSubEvent struct {
	Type        string        `json:"type"`
	PollID      string        `json:"poll_id"`
	Status      string        `json:"status,omitempty"`
	TotalVotes  int64         `json:"total_votes,omitempty"`
	LiveViewers int64         `json:"live_viewers,omitempty"`
	Options     []OptionCount `json:"options,omitempty"`
	VoterHash   string        `json:"voter_hash,omitempty"`
}

// WSMessage is the sanitized payload sent over WebSockets to connected clients.
type WSMessage struct {
	Type          string        `json:"type"`
	PollID        string        `json:"poll_id"`
	Status        string        `json:"status,omitempty"`
	ExpiresAt     *time.Time    `json:"expires_at,omitempty"`
	TotalVotes    *int64        `json:"total_votes,omitempty"`
	LiveViewers   *int64        `json:"live_viewers,omitempty"`
	ResultsHidden *bool         `json:"results_hidden,omitempty"`
	Options       []OptionCount `json:"options,omitempty"`
}

// PollLiveStats bundles live Redis vote counts and active viewer count for a poll.
type PollLiveStats struct {
	Counts      map[string]int64
	LiveViewers int64
}
