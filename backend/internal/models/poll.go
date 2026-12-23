package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

const (
	PollStatusOpen   = "open"
	PollStatusClosed = "closed"
)

type PollOption struct {
	ID    string `bson:"id" json:"id"`
	Text  string `bson:"text" json:"text"`
	Votes int64  `bson:"votes" json:"votes"`
}

type Poll struct {
	ID                    primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	Slug                  string             `bson:"slug" json:"slug"`
	CreatorID             primitive.ObjectID `bson:"creator_id" json:"creator_id"`
	Question              string             `bson:"question" json:"question"`
	Options               []PollOption       `bson:"options" json:"options"`
	Status                string             `bson:"status" json:"status"`
	ShowResultsBeforeVote bool               `bson:"show_results_before_vote" json:"show_results_before_vote"`
	TotalVotes            int64              `bson:"total_votes" json:"total_votes"`
	ExpiresAt             *time.Time         `bson:"expires_at,omitempty" json:"expires_at,omitempty"`
	CreatedAt             time.Time          `bson:"created_at" json:"created_at"`
	UpdatedAt             time.Time          `bson:"updated_at" json:"updated_at"`
}

// EffectiveStatus computes the live status dynamically, returning "closed" if explicitly closed
// or if expires_at is in the past.
func (p *Poll) EffectiveStatus(now time.Time) string {
	if p.Status == PollStatusClosed {
		return PollStatusClosed
	}
	if p.ExpiresAt != nil && !p.ExpiresAt.After(now) {
		return PollStatusClosed
	}
	return PollStatusOpen
}

// IsOpen returns true iff the poll is effectively open at the given instant.
func (p *Poll) IsOpen(now time.Time) bool {
	return p.EffectiveStatus(now) == PollStatusOpen
}

// HasOption reports whether optionID belongs to this poll.
func (p *Poll) HasOption(optionID string) bool {
	for _, opt := range p.Options {
		if opt.ID == optionID {
			return true
		}
	}
	return false
}

// --- Request DTOs ---

type CreatePollRequest struct {
	Question              string     `json:"question" binding:"required"`
	Options               []string   `json:"options" binding:"required"`
	ExpiresAt             *time.Time `json:"expires_at,omitempty"`
	ShowResultsBeforeVote bool       `json:"show_results_before_vote"`
}

type UpdatePollStatusRequest struct {
	Status string `json:"status" binding:"required"`
}

type VoteRequest struct {
	OptionID string `json:"option_id" binding:"required"`
}

// --- Response DTOs ---

// PollOptionResponse uses *int64 for Votes so counts are cleanly omitted when results are hidden.
type PollOptionResponse struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Votes *int64 `json:"votes,omitempty"`
}

type PollResponse struct {
	ID                    string               `json:"id"`
	Slug                  string               `json:"slug"`
	CreatorID             string               `json:"creator_id"`
	Question              string               `json:"question"`
	Options               []PollOptionResponse `json:"options"`
	Status                string               `json:"status"`
	ShowResultsBeforeVote bool                 `json:"show_results_before_vote"`
	ResultsHidden         bool                 `json:"results_hidden"`
	TotalVotes            int64                `json:"total_votes"`
	LiveViewers           int64                `json:"live_viewers"`
	ExpiresAt             *time.Time           `json:"expires_at,omitempty"`
	CreatedAt             time.Time            `json:"created_at"`
	UpdatedAt             time.Time            `json:"updated_at"`
}

type PublicPollResponse struct {
	Poll          PollResponse `json:"poll"`
	LiveViewers   int64        `json:"live_viewers"`
	HasVoted      bool         `json:"has_voted"`
	VotedOptionID string       `json:"voted_option_id,omitempty"`
	IsCreator     bool         `json:"is_creator"`
}

type VoteResponse struct {
	Poll          PollResponse `json:"poll"`
	VotedOptionID string       `json:"voted_option_id"`
}

// ToPollResponse builds an API response applying effective expiry status and optional count redaction.
func ToPollResponse(poll *Poll, liveCounts map[string]int64, liveViewers int64, revealCounts bool, now time.Time) PollResponse {
	effectiveStatus := poll.EffectiveStatus(now)
	opts := make([]PollOptionResponse, 0, len(poll.Options))
	var total int64

	for _, o := range poll.Options {
		count := o.Votes
		if liveCounts != nil {
			if c, ok := liveCounts[o.ID]; ok {
				count = c
			}
		}
		total += count
		optResp := PollOptionResponse{
			ID:   o.ID,
			Text: o.Text,
		}
		if revealCounts {
			v := count
			optResp.Votes = &v
		}
		opts = append(opts, optResp)
	}

	return PollResponse{
		ID:                    poll.ID.Hex(),
		Slug:                  poll.Slug,
		CreatorID:             poll.CreatorID.Hex(),
		Question:              poll.Question,
		Options:               opts,
		Status:                effectiveStatus,
		ShowResultsBeforeVote: poll.ShowResultsBeforeVote,
		ResultsHidden:         !revealCounts,
		TotalVotes:            total,
		LiveViewers:           liveViewers,
		ExpiresAt:             poll.ExpiresAt,
		CreatedAt:             poll.CreatedAt,
		UpdatedAt:             poll.UpdatedAt,
	}
}
