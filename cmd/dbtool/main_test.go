package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/lildude/strautomagically/internal/database/databasetest"
)

func TestRun(t *testing.T) {
	store := databasetest.New(t)
	redisToken := `{"access_token":"access","token_type":"Bearer","refresh_token":"refresh",` +
		`"expiry":"2026-12-17T18:00:00Z"}`
	wantToken := "{\n  \"access_token\": \"access\",\n  \"token_type\": \"Bearer\",\n" +
		"  \"refresh_token\": \"refresh\",\n  \"expiry\": \"2026-12-17T18:00:00Z\"\n}\n"
	wantResetToken := "{\n  \"access_token\": \"\",\n  \"expiry\": \"0001-01-01T00:00:00Z\"\n}\n"

	steps := []struct {
		name    string
		args    []string
		stdin   string
		want    string
		wantErr bool
	}{
		{"unknown athlete", []string{"get-token", "1"}, "", "", true},
		{"token without refresh token", []string{"set-token", "1"}, `{"access_token":"access"}`, "", true},
		{"create athlete from Redis token", []string{"set-token", "1"}, redisToken, "", false},
		{"read token", []string{"get-token", "1"}, "", wantToken, false},
		{"set last activity", []string{"set-last-activity", "1", "123"}, "", "", false},
		{"update existing token", []string{"set-token", "1"}, redisToken, "", false},
		{"last activity survives token update", []string{"get-last-activity", "1"}, "", "123\n", false},
		{"reset last activity", []string{"reset-last-activity", "1"}, "", "", false},
		{"read reset last activity", []string{"get-last-activity", "1"}, "", "0\n", false},
		{"reset token", []string{"reset-token", "1"}, "", "", false},
		{"read reset token", []string{"get-token", "1"}, "", wantResetToken, false},
		{"missing activity ID", []string{"set-last-activity", "1"}, "", "", true},
		{"invalid athlete ID", []string{"get-token", "me"}, "", "", true},
	}

	for _, s := range steps {
		var out bytes.Buffer
		err := run(t.Context(), store, s.args, strings.NewReader(s.stdin), &out)
		if (err != nil) != s.wantErr {
			t.Fatalf("%s: got error %v, want error %v", s.name, err, s.wantErr)
		}
		if got := out.String(); got != s.want {
			t.Errorf("%s: got output %q, want %q", s.name, got, s.want)
		}
	}
}
