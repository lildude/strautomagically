// Package database stores athlete and activity data in Cosmos DB for MongoDB.
package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"golang.org/x/oauth2"
)

type Store struct {
	athletes *mongo.Collection
	summits  *mongo.Collection
}

type Athlete struct {
	ID             int64        `bson:"_id"`
	Name           string       `bson:"name"`
	Token          oauth2.Token `bson:"token"`
	LastActivityID int64        `bson:"last_activity_id"`
}

type Summit struct {
	ActivityID int64   `bson:"_id"`
	AthleteID  int64   `bson:"athlete_id"`
	Year       int     `bson:"year"`
	Type       string  `bson:"type"`
	Elevation  float64 `bson:"elevation"`
}

func Connect(uri string) (*mongo.Client, error) {
	if uri == "" {
		return nil, errors.New("MONGODB_URI is required")
	}
	client, err := mongo.Connect(options.Client().ApplyURI(uri).SetRetryWrites(false).SetTimeout(10 * time.Second))
	if err != nil {
		return nil, errors.New("invalid MongoDB client configuration")
	}
	return client, nil
}

func New(db *mongo.Database) *Store {
	return &Store{athletes: db.Collection("athletes"), summits: db.Collection("summits")}
}

func (s *Store) Athlete(ctx context.Context, id int64) (Athlete, error) {
	var athlete Athlete
	if err := s.athletes.FindOne(ctx, bson.M{"_id": id}).Decode(&athlete); err != nil {
		return Athlete{}, fmt.Errorf("reading athlete %d: %w", id, err)
	}
	return athlete, nil
}

func (s *Store) SaveAthlete(ctx context.Context, id int64, name string, token *oauth2.Token) error {
	_, err := s.athletes.UpdateOne(ctx, bson.M{"_id": id},
		bson.M{"$set": bson.M{"name": name, "token": token}}, options.UpdateOne().SetUpsert(true))
	if err != nil {
		return fmt.Errorf("saving athlete %d: %w", id, err)
	}
	return nil
}

func (s *Store) SaveToken(ctx context.Context, id int64, token *oauth2.Token) error {
	return s.updateAthlete(ctx, id, bson.M{"token": token})
}

func (s *Store) SaveLastActivity(ctx context.Context, id, activityID int64) error {
	return s.updateAthlete(ctx, id, bson.M{"last_activity_id": activityID})
}

// RecordSummit stores one entry per Strava activity so webhook retries do not add elevation twice.
func (s *Store) RecordSummit(ctx context.Context, summit Summit) (float64, error) {
	_, err := s.summits.InsertOne(ctx, summit)
	if err != nil && !mongo.IsDuplicateKeyError(err) {
		return 0, fmt.Errorf("recording summit for activity %d: %w", summit.ActivityID, err)
	}

	cursor, err := s.summits.Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"athlete_id": summit.AthleteID, "year": summit.Year, "type": summit.Type}}},
		{{Key: "$group", Value: bson.M{"_id": nil, "total": bson.M{"$sum": "$elevation"}}}},
	})
	if err != nil {
		return 0, fmt.Errorf("querying summit total: %w", err)
	}
	var totals []struct{ Total float64 }
	if err := cursor.All(ctx, &totals); err != nil {
		return 0, fmt.Errorf("reading summit total: %w", err)
	}
	if len(totals) == 0 {
		return 0, errors.New("summit total missing after recording activity")
	}
	return totals[0].Total, nil
}

func (s *Store) updateAthlete(ctx context.Context, id int64, fields bson.M) error {
	result, err := s.athletes.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": fields})
	if err != nil {
		return fmt.Errorf("updating athlete %d: %w", id, err)
	}
	if result.MatchedCount == 0 {
		return fmt.Errorf("updating athlete %d: %w", id, mongo.ErrNoDocuments)
	}
	return nil
}
