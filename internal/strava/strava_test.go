package strava

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"testing"

	"github.com/lildude/strautomagically/internal/client"
)

func TestGetActivity(t *testing.T) {
	rc, mux, teardown := setup()
	defer teardown()

	resp, _ := os.ReadFile("testdata/activity.json")
	mux.HandleFunc("/api/v3/activities/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, string(resp))
	})

	want := &Activity{}
	json.Unmarshal(resp, want)

	got, err := GetActivity(context.Background(), rc, 12345678987654321)
	if err != nil {
		t.Errorf("expected nil error, got %q", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("expected %v, got %v", want, got)
	}
}

func TestGetActivityError(t *testing.T) {
	rc, mux, teardown := setup()
	defer teardown()

	// Discard logs to avoid polluting test output
	slog.SetDefault(slog.New(slog.DiscardHandler))

	mux.HandleFunc("/api/v3/activities/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	_, err := GetActivity(context.Background(), rc, 12345678987654321)
	if err == nil {
		t.Error("expected error, got nil")
	}
}

func TestUpdateActivity(t *testing.T) {
	rc, mux, teardown := setup()
	defer teardown()

	resp, _ := os.ReadFile("testdata/updated_activity.json")
	mux.HandleFunc("/api/v3/activities/", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode activity update: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var tags map[string]bool
		if err := json.Unmarshal(body["tags"], &tags); err != nil {
			t.Errorf("decode activity update tags: %v", err)
		} else if want := map[string]bool{"WithPet": true, "Recovery": false}; !reflect.DeepEqual(tags, want) {
			t.Errorf("activity update tags = %v, want %v", tags, want)
		}
		if _, ok := body["with_pet"]; ok {
			t.Error("activity update contains unsupported top-level with_pet field")
		}
		fmt.Fprintln(w, string(resp))
	})

	want := &Activity{}
	json.Unmarshal(resp, want)

	update := &UpdatableActivity{
		Name:         "Test Activity - Updated",
		Trainer:      true,
		HideFromHome: new(true),
		Description:  "Test activity description - Updated",
		Type:         "Run",
		GearID:       "b1234",
		Tags:         &UpdatableActivityTags{WithPet: new(true), Recovery: new(false)},
	}

	got, err := UpdateActivity(context.Background(), rc, 12345678987654321, update)
	if err != nil {
		t.Errorf("expected nil error, got %q", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("expected %v, got %v", want, got)
	}
}

func TestUpdateActivityError(t *testing.T) {
	rc, mux, teardown := setup()
	defer teardown()

	// Discard logs to avoid polluting test output
	slog.SetDefault(slog.New(slog.DiscardHandler))

	mux.HandleFunc("/api/v3/activities/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	_, err := UpdateActivity(context.Background(), rc, 12345678987654321, &UpdatableActivity{})
	if err == nil {
		t.Error("expected error, got nil")
	}
}

// Setup establishes a test Server that can be used to provide mock responses during testing.
// It returns a pointer to a client, a mux, the server URL and a teardown function that
// must be called when testing is complete.
func setup() (rc *client.Client, mux *http.ServeMux, teardown func()) {
	mux = http.NewServeMux()
	server := httptest.NewServer(mux)

	surl, _ := url.Parse(server.URL + "/")
	c := client.NewClient(surl, nil)

	return c, mux, server.Close
}
