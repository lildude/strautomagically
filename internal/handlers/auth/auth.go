// Package auth implements the authentication handler.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"

	"github.com/lildude/strautomagically/internal/strava"
	"golang.org/x/oauth2"
)

const oauthStateCookie = "oauth_state"

// newStateCookie returns an http.Cookie for the OAuth state with standard security attributes.
// The Secure flag is set only when the request arrived over HTTPS.
func newStateCookie(r *http.Request, value string, maxAge int) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // G124: HttpOnly and SameSite are set explicitly; Secure is set dynamically based on the request protocol
		Name:     oauthStateCookie,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
	}
}

type athleteStore interface {
	SaveAthlete(ctx context.Context, id int64, name string, token *oauth2.Token) error
}

func Handler(store athleteStore, signupDisabled bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if signupDisabled {
			http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
			return
		}
		authenticate(w, r, store)
	}
}

func authenticate(w http.ResponseWriter, r *http.Request, store athleteStore) {
	err := r.ParseForm()
	if err != nil {
		slog.Error("unable to parse form", "error", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	state := r.Form.Get("state")
	if state == "" {
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			slog.Error("failed to generate OAuth state", "error", err)
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		oauthState := hex.EncodeToString(b)
		http.SetCookie(w, newStateCookie(r, oauthState, 600))
		http.Redirect(w, r, strava.OauthConfig.AuthCodeURL(oauthState), http.StatusFound)
		return
	}

	// Validate the returned state against the value stored in the cookie.
	// r.Cookie only ever returns nil or http.ErrNoCookie.
	stateCookie, err := r.Cookie(oauthStateCookie)
	if errors.Is(err, http.ErrNoCookie) {
		slog.Warn("oauth state cookie missing")
		http.Error(w, "state invalid", http.StatusBadRequest)
		return
	}
	if stateCookie.Value == "" {
		slog.Warn("oauth state cookie empty")
		http.Error(w, "state invalid", http.StatusBadRequest)
		return
	}
	if subtle.ConstantTimeCompare([]byte(stateCookie.Value), []byte(state)) != 1 {
		slog.Warn("oauth state mismatch")
		http.Error(w, "state invalid", http.StatusBadRequest)
		return
	}
	// Clear the state cookie immediately after successful validation to prevent reuse.
	http.SetCookie(w, newStateCookie(r, "", -1))
	code := r.Form.Get("code")
	if code == "" {
		http.Error(w, "code not found", http.StatusBadRequest)
		return
	}
	token, err := strava.OauthConfig.Exchange(r.Context(), code)
	if err != nil {
		slog.Error("token exchange failed", "error", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	athlete, _ := token.Extra("athlete").(map[string]any)
	id, ok := athlete["id"].(float64)
	if !ok || id <= 0 {
		slog.Error("unable to get athlete info")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	name, _ := athlete["username"].(string)
	err = store.SaveAthlete(r.Context(), int64(id), name, token)
	if err != nil {
		slog.Error("unable to store token", "error", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	slog.Info("successfully authenticated", "athlete_id", int64(id))

	// Subscribe to the activity stream - should this be here?
	ok, err = Subscribe(r.Context())
	if !ok {
		slog.Error("failed to subscribe to strava webhook", "error", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	slog.Info("successfully subscribed to strava activity feed")

	http.Redirect(w, r, "/start", http.StatusFound)
}
