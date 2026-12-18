// Command dbtool reads and edits an athlete's stored token and last activity, e.g. to copy them from Redis.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	// Autoloads .env file to supply environment variables.
	_ "github.com/joho/godotenv/autoload"

	"github.com/lildude/strautomagically/internal/database"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"golang.org/x/oauth2"
)

const usage = `usage: dbtool COMMAND ATHLETE_ID [ACTIVITY_ID]

commands:
  get-token             print the token as JSON
  get-last-activity     print the last processed activity ID
  set-token             create or update the athlete with a token read as JSON from stdin
  set-last-activity     set the last processed activity ID
  reset-token           clear the token
  reset-last-activity   clear the last processed activity ID`

func main() {
	if err := connectAndRun(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func connectAndRun(args []string) error {
	client, err := database.Connect(os.Getenv("MONGODB_URI"))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	defer client.Disconnect(ctx) //nolint:errcheck // nothing useful to do on exit

	dbName := os.Getenv("MONGODB_DATABASE")
	if dbName == "" {
		dbName = "strautomagically"
	}
	return run(ctx, database.New(client.Database(dbName)), args, os.Stdin, os.Stdout)
}

func run(ctx context.Context, store *database.Store, args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) < 2 {
		return errors.New(usage)
	}
	id, err := strconv.ParseInt(args[1], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid athlete ID %q", args[1])
	}

	switch args[0] {
	case "get-token":
		athlete, err := store.Athlete(ctx, id)
		if err != nil {
			return err
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(athlete.Token) //nolint:gosec // printing the token is the purpose of this command
	case "get-last-activity":
		athlete, err := store.Athlete(ctx, id)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, athlete.LastActivityID)
		return err
	case "set-token":
		var token oauth2.Token
		if err := json.NewDecoder(stdin).Decode(&token); err != nil {
			return fmt.Errorf("reading token JSON from stdin: %w", err)
		}
		if token.RefreshToken == "" {
			return errors.New("token has no refresh_token")
		}
		err := store.SaveToken(ctx, id, &token)
		if errors.Is(err, mongo.ErrNoDocuments) {
			return store.SaveAthlete(ctx, id, "", &token)
		}
		return err
	case "set-last-activity":
		if len(args) != 3 {
			return errors.New(usage)
		}
		activityID, err := strconv.ParseInt(args[2], 10, 64)
		if err != nil {
			return fmt.Errorf("invalid activity ID %q", args[2])
		}
		return store.SaveLastActivity(ctx, id, activityID)
	case "reset-token":
		return store.SaveToken(ctx, id, &oauth2.Token{})
	case "reset-last-activity":
		return store.SaveLastActivity(ctx, id, 0)
	default:
		return errors.New(usage)
	}
}
