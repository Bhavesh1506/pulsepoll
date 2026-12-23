package realtime

import (
	"testing"

	"pulsepoll-backend/internal/models"
)

func int64Ptr(v int64) *int64 { return &v }

func TestBuildClientMessage_HidesResultsBeforeVote(t *testing.T) {
	unvotedViewer := &Client{
		pollID:                "poll1",
		voterHash:             "hash_viewer_a",
		isCreator:             false,
		hasVoted:              false,
		showResultsBeforeVote: false,
		status:                models.PollStatusOpen,
	}

	creator := &Client{
		pollID:                "poll1",
		voterHash:             "",
		isCreator:             true,
		hasVoted:              false,
		showResultsBeforeVote: false,
		status:                models.PollStatusOpen,
	}

	otherVoteEvent := PubSubEvent{
		Type:       EventVoteUpdate,
		PollID:     "poll1",
		TotalVotes: 5,
		VoterHash:  "hash_viewer_b",
		Options: []OptionCount{
			{ID: "opt_1", Votes: int64Ptr(3)},
			{ID: "opt_2", Votes: int64Ptr(2)},
		},
	}

	// Unvoted non-creator should NOT see per-option counts, only total_votes.
	msg := BuildClientMessage(unvotedViewer, otherVoteEvent)
	if msg.ResultsHidden == nil || !*msg.ResultsHidden {
		t.Fatalf("expected results_hidden=true for unvoted viewer")
	}
	if len(msg.Options) != 0 {
		t.Fatalf("expected per-option counts to be omitted, got %+v", msg.Options)
	}
	if msg.TotalVotes == nil || *msg.TotalVotes != 5 {
		t.Fatalf("expected total_votes=5, got %v", msg.TotalVotes)
	}

	// Creator should always see per-option counts.
	creatorMsg := BuildClientMessage(creator, otherVoteEvent)
	if creatorMsg.ResultsHidden == nil || *creatorMsg.ResultsHidden {
		t.Fatalf("expected results_hidden=false for creator")
	}
	if len(creatorMsg.Options) != 2 || *creatorMsg.Options[0].Votes != 3 {
		t.Fatalf("expected full option counts for creator, got %+v", creatorMsg.Options)
	}

	// Once viewer A votes, their own WS client unlocks immediately.
	ownVoteEvent := PubSubEvent{
		Type:       EventVoteUpdate,
		PollID:     "poll1",
		TotalVotes: 6,
		VoterHash:  "hash_viewer_a",
		Options: []OptionCount{
			{ID: "opt_1", Votes: int64Ptr(4)},
			{ID: "opt_2", Votes: int64Ptr(2)},
		},
	}
	unlockedMsg := BuildClientMessage(unvotedViewer, ownVoteEvent)
	if unlockedMsg.ResultsHidden == nil || *unlockedMsg.ResultsHidden {
		t.Fatalf("expected results_hidden=false after voter's own vote")
	}
	if len(unlockedMsg.Options) != 2 || *unlockedMsg.Options[0].Votes != 4 {
		t.Fatalf("expected unlocked counts after voting, got %+v", unlockedMsg.Options)
	}
}

func TestBuildClientMessage_UnlocksOnPollClose(t *testing.T) {
	unvotedViewer := &Client{
		pollID:                "poll1",
		voterHash:             "hash_viewer_a",
		isCreator:             false,
		hasVoted:              false,
		showResultsBeforeVote: false,
		status:                models.PollStatusOpen,
	}

	closeEvent := PubSubEvent{
		Type:       EventStatusUpdate,
		PollID:     "poll1",
		Status:     models.PollStatusClosed,
		TotalVotes: 10,
		Options: []OptionCount{
			{ID: "opt_1", Votes: int64Ptr(7)},
			{ID: "opt_2", Votes: int64Ptr(3)},
		},
	}

	msg := BuildClientMessage(unvotedViewer, closeEvent)
	if msg.Status != models.PollStatusClosed {
		t.Fatalf("expected status=closed, got %s", msg.Status)
	}
	if msg.ResultsHidden == nil || *msg.ResultsHidden {
		t.Fatalf("expected results_hidden=false when poll closes")
	}
	if len(msg.Options) != 2 || *msg.Options[0].Votes != 7 {
		t.Fatalf("expected final counts on poll close, got %+v", msg.Options)
	}
}
