package repository

import (
	"context"

	"pulsepoll-backend/internal/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type VoteRepository interface {
	Create(ctx context.Context, vote *models.Vote) error
	FindVoterChoicesByPollID(ctx context.Context, pollID primitive.ObjectID) ([]models.VoterChoice, error)
	DeleteByPollID(ctx context.Context, pollID primitive.ObjectID) error
}

type MongoVoteRepository struct {
	col *mongo.Collection
}

func NewMongoVoteRepository(db *mongo.Database) *MongoVoteRepository {
	return &MongoVoteRepository{col: db.Collection("votes")}
}

func (r *MongoVoteRepository) Create(ctx context.Context, vote *models.Vote) error {
	_, err := r.col.InsertOne(ctx, vote)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return models.ErrAlreadyVoted
		}
		return err
	}
	return nil
}

// FindVoterChoicesByPollID returns all (voter_hash, option_id) pairs for hydrating Redis on cache miss.
func (r *MongoVoteRepository) FindVoterChoicesByPollID(ctx context.Context, pollID primitive.ObjectID) ([]models.VoterChoice, error) {
	opts := options.Find().SetProjection(bson.M{"voter_hash": 1, "option_id": 1, "_id": 0})
	cur, err := r.col.Find(ctx, bson.M{"poll_id": pollID}, opts)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	choices := make([]models.VoterChoice, 0)
	for cur.Next(ctx) {
		var vc models.VoterChoice
		if err := cur.Decode(&vc); err != nil {
			return nil, err
		}
		choices = append(choices, vc)
	}
	if err := cur.Err(); err != nil {
		return nil, err
	}
	return choices, nil
}

func (r *MongoVoteRepository) DeleteByPollID(ctx context.Context, pollID primitive.ObjectID) error {
	_, err := r.col.DeleteMany(ctx, bson.M{"poll_id": pollID})
	return err
}
