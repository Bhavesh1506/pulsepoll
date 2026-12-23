package repository

import (
	"context"
	"errors"
	"time"

	"pulsepoll-backend/internal/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type PollRepository interface {
	Create(ctx context.Context, poll *models.Poll) error
	FindByID(ctx context.Context, id primitive.ObjectID) (*models.Poll, error)
	FindBySlug(ctx context.Context, slug string) (*models.Poll, error)
	FindByCreatorID(ctx context.Context, creatorID primitive.ObjectID) ([]*models.Poll, error)
	UpdateStatus(ctx context.Context, id primitive.ObjectID, status string, updatedAt time.Time) error
	Delete(ctx context.Context, id primitive.ObjectID) error
	IncrementOptionVote(ctx context.Context, pollID primitive.ObjectID, optionID string) error
}

type MongoPollRepository struct {
	col *mongo.Collection
}

func NewMongoPollRepository(db *mongo.Database) *MongoPollRepository {
	return &MongoPollRepository{col: db.Collection("polls")}
}

func (r *MongoPollRepository) Create(ctx context.Context, poll *models.Poll) error {
	res, err := r.col.InsertOne(ctx, poll)
	if err != nil {
		return err
	}
	if oid, ok := res.InsertedID.(primitive.ObjectID); ok {
		poll.ID = oid
	}
	return nil
}

func (r *MongoPollRepository) FindByID(ctx context.Context, id primitive.ObjectID) (*models.Poll, error) {
	var poll models.Poll
	err := r.col.FindOne(ctx, bson.M{"_id": id}).Decode(&poll)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, models.ErrNotFound
		}
		return nil, err
	}
	return &poll, nil
}

func (r *MongoPollRepository) FindBySlug(ctx context.Context, slug string) (*models.Poll, error) {
	var poll models.Poll
	err := r.col.FindOne(ctx, bson.M{"slug": slug}).Decode(&poll)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, models.ErrNotFound
		}
		return nil, err
	}
	return &poll, nil
}

func (r *MongoPollRepository) FindByCreatorID(ctx context.Context, creatorID primitive.ObjectID) ([]*models.Poll, error) {
	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
	cur, err := r.col.Find(ctx, bson.M{"creator_id": creatorID}, opts)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	polls := make([]*models.Poll, 0)
	for cur.Next(ctx) {
		var p models.Poll
		if err := cur.Decode(&p); err != nil {
			return nil, err
		}
		polls = append(polls, &p)
	}
	if err := cur.Err(); err != nil {
		return nil, err
	}
	return polls, nil
}

func (r *MongoPollRepository) UpdateStatus(ctx context.Context, id primitive.ObjectID, status string, updatedAt time.Time) error {
	res, err := r.col.UpdateOne(
		ctx,
		bson.M{"_id": id},
		bson.M{"$set": bson.M{"status": status, "updated_at": updatedAt}},
	)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return models.ErrNotFound
	}
	return nil
}

func (r *MongoPollRepository) Delete(ctx context.Context, id primitive.ObjectID) error {
	res, err := r.col.DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return models.ErrNotFound
	}
	return nil
}

// IncrementOptionVote durably increments a single option's vote count and total_votes in MongoDB.
func (r *MongoPollRepository) IncrementOptionVote(ctx context.Context, pollID primitive.ObjectID, optionID string) error {
	_, err := r.col.UpdateOne(
		ctx,
		bson.M{"_id": pollID, "options.id": optionID},
		bson.M{
			"$inc": bson.M{
				"options.$.votes": 1,
				"total_votes":     1,
			},
			"$set": bson.M{
				"updated_at": time.Now().UTC(),
			},
		},
	)
	return err
}
