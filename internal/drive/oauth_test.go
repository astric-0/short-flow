package drive

import (
	"errors"
	"short-flow/internal/store"
	"strings"
	"testing"

	"golang.org/x/oauth2"
)

type failingTokenSource struct {
	err error
}

func (f failingTokenSource) Token() (*oauth2.Token, error) {
	return nil, f.err
}

func TestPersistingTokenSourceDetectsInvalidGrantAndClearsOnSave(t *testing.T) {
	oauthStore := store.NewOAuthStore(t.TempDir())
	if _, err := oauthStore.ImportClientSecret([]byte(`{"installed":{"client_id":"cid-123","client_secret":"sec-456"}}`)); err != nil {
		t.Fatal(err)
	}
	if err := oauthStore.SaveTokenBytes([]byte(`{"access_token":"old","refresh_token":"rt"}`)); err != nil {
		t.Fatal(err)
	}

	var emitted store.OAuthStatus
	ts := &persistingTokenSource{
		inner: failingTokenSource{err: errors.New(`oauth2: "invalid_grant" "Token has been expired or revoked."`)},
		onInvalidGrant: func(err error) {
			emitted = oauthStore.SetReconnectRequired("Google Drive authorization expired or was revoked — click Reconnect Drive.")
		},
	}

	_, err := ts.Token()
	if err == nil || !strings.Contains(err.Error(), "Reconnect Drive") {
		t.Fatalf("expected user-friendly reconnect error, got %v", err)
	}
	if !emitted.NeedsReconnect || !emitted.HasToken || emitted.AuthError == "" {
		t.Fatalf("expected NeedsReconnect=true while token file exists, got %+v", emitted)
	}

	// Saving a fresh token automatically clears NeedsReconnect.
	if err := oauthStore.SaveTokenBytes([]byte(`{"access_token":"new","refresh_token":"rt2"}`)); err != nil {
		t.Fatal(err)
	}
	after := oauthStore.Status()
	if after.NeedsReconnect || after.AuthError != "" || !after.HasToken {
		t.Fatalf("expected SaveTokenBytes to clear NeedsReconnect, got %+v", after)
	}
}
