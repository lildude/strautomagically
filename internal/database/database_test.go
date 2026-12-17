package database_test

import (
	"errors"
	"testing"

	"github.com/lildude/strautomagically/internal/database"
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

func TestRecordSummit(t *testing.T) {
	store := databasetest.New(t)

	for _, tt := range []struct {
		name   string
		summit database.Summit
		want   float64
	}{
		{"first run", database.Summit{ActivityID: 1, AthleteID: 1, Year: 2026, Type: "Run", Elevation: 100}, 100},
		{"second run", database.Summit{ActivityID: 2, AthleteID: 1, Year: 2026, Type: "Run", Elevation: 50}, 150},
		{"retried run", database.Summit{ActivityID: 1, AthleteID: 1, Year: 2026, Type: "Run", Elevation: 100}, 150},
		{"ride", database.Summit{ActivityID: 3, AthleteID: 1, Year: 2026, Type: "Ride", Elevation: 200}, 200},
		{"different year", database.Summit{ActivityID: 4, AthleteID: 1, Year: 2027, Type: "Run", Elevation: 12}, 12},
		{"different athlete", database.Summit{ActivityID: 5, AthleteID: 2, Year: 2026, Type: "Run", Elevation: 4}, 4},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := store.RecordSummit(t.Context(), tt.summit)
			if err != nil || got != tt.want {
				t.Errorf("RecordSummit() = %v, %v; want %v, nil", got, err, tt.want)
			}
		})
	}
}
