// Package update implements the update handler for Strava activities.
package update

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/lildude/strautomagically/internal/calendarevent"
	"github.com/lildude/strautomagically/internal/client"
	"github.com/lildude/strautomagically/internal/database"
	"github.com/lildude/strautomagically/internal/strava"
	"github.com/lildude/strautomagically/internal/weather"
	"golang.org/x/oauth2"
)

type activityStore interface {
	Athlete(ctx context.Context, id int64) (database.Athlete, error)
	SaveToken(ctx context.Context, id int64, token *oauth2.Token) error
	SaveLastActivity(ctx context.Context, id, activityID int64) error
	RecordSummit(ctx context.Context, summit database.Summit) (float64, error)
}

func Handler(store activityStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		handleUpdate(w, r, store)
	}
}

func handleUpdate(w http.ResponseWriter, r *http.Request, store activityStore) {
	var webhook strava.WebhookPayload
	if r.Body == nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	if err := json.NewDecoder(r.Body).Decode(&webhook); err != nil {
		slog.Error("unable to unmarshal webhook payload", "error", err)
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	// We only react to new activities for now
	if webhook.AspectType != "create" {
		w.WriteHeader(http.StatusOK)
		slog.Info("ignoring non-create webhook")
		return
	}

	ctx := r.Context()
	athlete, err := store.Athlete(ctx, webhook.OwnerID)
	if err != nil {
		slog.Error("unable to get athlete", "error", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	debug := os.Getenv("DEBUG") == "1"
	if os.Getenv("ENV") != "dev" && !debug && athlete.LastActivityID == webhook.ObjectID {
		w.WriteHeader(http.StatusOK)
		slog.Info("ignoring repeat event")
		return
	}

	ts := strava.OauthConfig.TokenSource(ctx, &athlete.Token)
	tc := oauth2.NewClient(ctx, ts)
	surl, _ := url.Parse(strava.BaseURL)

	newToken, err := ts.Token()
	if err != nil {
		slog.Error("unable to refresh token", "error", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	if newToken != &athlete.Token {
		err = store.SaveToken(ctx, athlete.ID, newToken)
		if err != nil {
			slog.Error("unable to store token", "error", err)
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		slog.Info("updated token")
	}

	sc := client.NewClient(surl, tc)

	activity, err := strava.GetActivity(ctx, sc, webhook.ObjectID)
	if err != nil {
		slog.Error("unable to get activity", "error", sanitizeForLog(err.Error()))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	slog.Info("activity received", "name", activity.Name, "id", activity.ID)

	var summit *activitySummit
	if activity.Type == "Run" || activity.Type == "Ride" {
		total, err := store.RecordSummit(ctx, database.Summit{
			ActivityID: webhook.ObjectID,
			AthleteID:  athlete.ID,
			Year:       activity.StartDate.Year(),
			Type:       activity.Type,
			Elevation:  activity.TotalElevationGain,
		})
		if err != nil {
			slog.Error("unable to record summit", "error", err)
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		summit = &activitySummit{Type: activity.Type, Total: total}
	}

	baseURL := &url.URL{Scheme: "https", Host: "api.openweathermap.org", Path: "/data/3.0/onecall"}
	wclient := client.NewClient(baseURL, nil)
	trcal := calendarevent.NewCalendarService(http.DefaultClient, "https://api.trainerroad.com/v1/calendar/ics", os.Getenv("TRAINERROAD_CAL_ID"))
	update, msg := constructUpdate(ctx, wclient, activity, trcal, summit)

	// Don't update the activity if DEBUG=1
	if debug {
		slog.Debug("update", "update", update) //nolint:gosec // G706 noise
		slog.Debug("message", "msg", msg)      //nolint:gosec // G706 noise
		return
	}

	if *update != (strava.UpdatableActivity{}) {
		updated, err := strava.UpdateActivity(ctx, sc, webhook.ObjectID, update)
		if err != nil {
			slog.Error("unable to update activity", "error", sanitizeForLog(err.Error())) //nolint:gosec // G706 noise
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}

		slog.Info("activity updated", "name", updated.Name, "id", updated.ID, "msg", msg) //nolint:gosec // G706 noise

	}
	if err := store.SaveLastActivity(ctx, athlete.ID, webhook.ObjectID); err != nil {
		slog.Error("unable to save activity id", "error", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	if _, err = w.Write([]byte(`success`)); err != nil {
		slog.Error("write failed", "error", err)
	}
}

type activitySummit struct {
	Type  string
	Total float64
}

type descriptionContent struct {
	Prefix  string
	Weather *weather.WeatherInfo
	Summit  *activitySummit
}

func constructUpdate(ctx context.Context, wclient *client.Client, activity *strava.Activity, trcal *calendarevent.CalendarService, summit *activitySummit) (ua *strava.UpdatableActivity, msg string) {
	var update strava.UpdatableActivity
	var title string
	msg = "no activity changes"
	const trainer = "b9880609" // Tacx Neo 2T Turbo
	const bike = "b10013574"   // Dolan Tuono Disc
	const shoes = "g10043849"  // No name, Not running shoes

	// TODO: Move these to somewhere more configurable
	switch activity.Type {
	// I'll never handcycle. This is used for testing only
	case "Handcycle":
		return &update, msg

	case "Ride":
		title = activity.Name

		if strings.HasPrefix(activity.ExternalID, "trainerroad") {
			update.GearID = trainer
			update.Trainer = true

			// Get the name from TrainerRoad calendar
			// We assume we've already done this if the activity name starts with TR
			if !strings.HasPrefix(activity.Name, "TR: ") {
				event, err := trcal.GetCalendarEvent(ctx, activity.StartDate)
				if err != nil {
					slog.Error("unable to get TrainerRoad calendar event", "error", err)
				}

				if event != nil && event.Summary != "" {
					slog.Info("found TrainerRoad calendar event", "summary", event.Summary) //nolint:gosec // G706 noise
					title = "TR: " + event.Summary
				} else {
					slog.Info("no TrainerRoad calendar event found")
				}
			}
		} else {
			update.GearID = bike
		}

		if title != activity.Name {
			update.Name = title
		}

		msg = "prefixed name of ride with TR and set gear"

	case "Rowing":
		// Workouts created in ErgZone will have the name in the first line of the description
		lines := strings.Split(activity.Description, "\n")
		if len(lines) > 0 {
			// We only want the first line if the description contains the app.erg.zone URL
			if strings.Contains(activity.Description, "app.erg.zone") {
				title = lines[0]
				update.Description = "\n"
			}
		}

		// Fallback to the name if there is no description or it doesn't contain "app.erg.zone"
		if title == "" {
			switch activity.Name {
			case "v250m/1:30r...7 row", "v5:00/1:00r...15 row":
				title = "Speed Pyramid Row w/ 1.5' Active RI per 250m work"
			case "8x500m/3:30r row", "v5:00/1:00r...17 row":
				title = "8x 500m w/ 3.5' Active RI Row"
			case "5x1500m/5:00r row":
				title = "5x 1500m w/ 5' RI Row"
			case "4x2000m/5:00r row", "v5:00/1:00r...9 row":
				title = "4x 2000m w/5' Active RI Row"
			case "4x1000m/5:00r row":
				title = "4x 1000m /5' RI Row"
			case "v3000m/5:00r...3 row", "v5:00/1:00r...7 row":
				title = "Waterfall of 3k, 2.5k, 2k w/ 5' Active RI Row"
			case "5:00 row":
				title = "Warm-up Row"
				update.HideFromHome = true
			}
		}
		update.Name = title
		if title != "" {
			msg = "set title to " + title
		}

	// Nothing to change here yet
	// case "Run":
	// 	return &update, msg

	case "VirtualRide":
		// Set gear to trainer
		update.GearID = trainer
		update.Trainer = true
		msg = "set gear to trainer"
	case "Walk":
		// Check if it's an early morning dog walk (before 9am and at least 20 minutes)
		hour := activity.StartDateLocal.Hour()
		if hour < 9 && activity.ElapsedTime >= 1200 {
			update.Name = "Emptying & Exercising the 🐶"
			update.Private = false
			update.GearID = shoes
			update.WithPet = true
			msg = "set dog walking title and made public"
		} else {
			// Mute walks and set shoes
			update.HideFromHome = true
			update.GearID = shoes
			msg = "muted walk"
		}
	case "WeightTraining":
		// Set Humane Burpees Title for WeightLifting activities between 3 & 7 minutes long
		if activity.ElapsedTime >= 180 && activity.ElapsedTime <= 420 {
			update.HideFromHome = true
			update.Name = "Humane Burpees"
			msg = "set humane burpees title"
		}
	}

	// Do nothing if we've already got weather data
	if strings.Contains(activity.Description, "AQI") {
		return &update, msg
	}

	painCave, lat, lon := true, float64(0), float64(0)
	if len(activity.StartLatlng) >= 2 && activity.Type != "VirtualRide" {
		painCave, lat, lon = false, activity.StartLatlng[0], activity.StartLatlng[1]
	}

	w, err := weather.GetWeatherLine(ctx, wclient, activity.StartDateLocal, activity.ElapsedTime, lat, lon)
	if err != nil {
		slog.Warn("unable to get weather", "error", sanitizeForLog(err.Error()))
	}
	if w != nil && painCave {
		// Put lat and lon back to 0 for easier templating
		w.Start.Lat, w.Start.Lon, w.End.Lat, w.End.Lon = 0, 0, 0, 0
	}

	if w != nil || (summit != nil && summit.Total > 0) {
		prefix := update.Description
		if activity.Description != "" && prefix == "" {
			prefix = activity.Description + "\n\n"
		}
		description, err := execTemplate("description.tmpl", descriptionContent{Prefix: prefix, Weather: w, Summit: summit})
		if err != nil {
			slog.Error("unable to render description", "error", err)
			return &update, msg
		}
		update.Description = description
		if w != nil {
			msg += " & added weather"
		}
		msg += " & added weather"
	}

	return &update, msg
}

// sanitizeForLog removes newline characters from a string to prevent log injection (CWE-117).
func sanitizeForLog(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\n", " "), "\r", " ")
}

func execTemplate(tmpl string, data any) (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}

	// Test and dev/prod use different paths
	templatePath := filepath.Join(wd, "templates", tmpl)
	if os.Getenv("ENV") == "test" {
		templatePath = filepath.Join(wd, "..", "..", "..", "templates", tmpl)
	}

	t, err := template.ParseFiles(templatePath)
	if err != nil {
		return "", err
	}

	var tpl bytes.Buffer
	err = t.Execute(&tpl, data)
	if err != nil {
		return "", err
	}

	return tpl.String(), nil
}
