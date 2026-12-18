package database_test

import (
	"errors"
	"testing"

	"github.com/lildude/strautomagically/internal/database/databasetest"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"golang.org/x/oauth2"
)

func TestSaveAthletePreservesLastActivity(t *testing.T) {
	store := databasetest.New(t)
	ctx := t.Context()
	if err := store.SaveAthlete(ctx, 1, "original", &oauth2.Token{AccessToken: "original"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveLastActivity(ctx, 1, 123); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveAthlete(ctx, 1, "updated", &oauth2.Token{AccessToken: "updated", RefreshToken: "refresh"}); err != nil {
		t.Fatal(err)
	}
	got, err := store.Athlete(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "updated" || got.LastActivityID != 123 || got.Token.AccessToken != "updated" ||
		got.Token.RefreshToken != "refresh" {
		t.Error("reauthorization did not replace the token while preserving the last activity ID")
	}
	if err := store.SaveLastActivity(ctx, 2, 123); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Errorf("saving activity for unknown athlete: got %v, want no documents", err)
	}
}
