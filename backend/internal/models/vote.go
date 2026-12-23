package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type Vote struct {
	ID        primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	PollID    primitive.ObjectID `bson:"poll_id" json:"poll_id"`
	OptionID  string             `bson:"option_id" json:"option_id"`
	VoterHash string             `bson:"voter_hash" json:"voter_hash"`
	IPHash    string             `bson:"ip_hash" json:"ip_hash"`
	CreatedAt time.Time          `bson:"created_at" json:"created_at"`
}

// VoterChoice is a lightweight projection used when hydrating Redis from MongoDB on cache miss.
type VoterChoice struct {
	VoterHash string `bson:"voter_hash"`
	OptionID  string `bson:"option_id"`
}
