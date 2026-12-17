package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	// Autoloads .env file to supply environment variables.
	_ "github.com/joho/godotenv/autoload"

	"github.com/lildude/strautomagically/internal/database"
	"github.com/lildude/strautomagically/internal/handlers/auth"
	"github.com/lildude/strautomagically/internal/handlers/callback"
	"github.com/lildude/strautomagically/internal/handlers/update"
)

var Version = "dev"

func main() {
	client, err := database.Connect(os.Getenv("MONGODB_URI"))
	if err != nil {
		slog.Error("unable to configure database", "error", err)
		os.Exit(1)
	}
	if err := client.Ping(context.Background(), nil); err != nil {
		slog.Error("unable to connect to database", "error", err)
		os.Exit(1)
	}
	dbName := os.Getenv("MONGODB_DATABASE")
	if dbName == "" {
		dbName = "strautomagically"
	}
	store := database.New(client.Database(dbName))
	signupDisabled := os.Getenv("DISABLE_SIGNUP") == "true"
	port := ":8080"
	if val, ok := os.LookupEnv("FUNCTIONS_CUSTOMHANDLER_PORT"); ok {
		port = ":" + val
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/start", func(w http.ResponseWriter, _ *http.Request) {
		indexHandler(w, signupDisabled)
	})
	mux.HandleFunc("/auth", auth.Handler(store, signupDisabled))
	mux.HandleFunc("GET /webhook", callback.CallbackHandler)
	mux.HandleFunc("POST /webhook", update.Handler(store))

	srv := &http.Server{
		Addr:              port,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	slog.Info("starting server", "port", port)
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("server error", "error", err)
		os.Exit(1)
	}
}

func indexHandler(w http.ResponseWriter, signupDisabled bool) {
	w.Header().Set("Strautomagically-Version", Version)
	body := "Strautomagically"
	if !signupDisabled {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		body = `<!doctype html><title>Strautomagically</title><h1>Strautomagically</h1><a href="/auth">Connect</a>`
	}
	if _, err := w.Write([]byte(body)); err != nil {
		slog.Error("write failed", "error", err)
	}
}
