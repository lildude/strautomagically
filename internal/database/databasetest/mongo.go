// Package databasetest provides isolated databases for MongoDB integration tests.
package databasetest

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/lildude/strautomagically/internal/database"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func New(t *testing.T) *database.Store {
	t.Helper()
	uri := os.Getenv("TEST_MONGODB_URI")
	if uri == "" {
		t.Skip("set TEST_MONGODB_URI to run MongoDB integration tests")
	}
	client, err := database.Connect(uri)
	if err != nil {
		t.Fatal(err)
	}
	db := client.Database("strautomagically_test_" + bson.NewObjectID().Hex())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := db.Drop(ctx); err != nil {
			t.Error(err)
		}
		if err := client.Disconnect(ctx); err != nil {
			t.Error(err)
		}
	})
	return database.New(db)
}
