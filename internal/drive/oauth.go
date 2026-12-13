package drive

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"short-flow/internal/store"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

// ConnectWithBrowser runs an interactive loopback PKCE OAuth flow using client_secret.json and saves token.json.
func ConnectWithBrowser(ctx context.Context, oauthStore *store.OAuthStore, openBrowser func(url string) error) (store.OAuthStatus, error) {
	if oauthStore == nil {
		return store.OAuthStatus{}, errors.New("oauth store unavailable")
	}
	rawSecret, err := oauthStore.ReadClientSecret()
	if err != nil {
		return store.OAuthStatus{}, fmt.Errorf("import client_secret.json first: %w", err)
	}
	cfg, err := google.ConfigFromJSON(rawSecret, DriveReadWriteScope)
	if err != nil {
		return store.OAuthStatus{}, fmt.Errorf("parse client_secret.json: %w", err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return store.OAuthStatus{}, fmt.Errorf("start local OAuth callback listener: %w", err)
	}
	defer ln.Close()

	port := ln.Addr().(*net.TCPAddr).Port
	cfg.RedirectURL = fmt.Sprintf("http://127.0.0.1:%d/callback", port)

	state, err := randomHex(16)
	if err != nil {
		return store.OAuthStatus{}, err
	}
	verifier := oauth2.GenerateVerifier()

	codeCh := make(chan string, 1)
	errCh := make(chan error, 1)

	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("error") != "" {
			msg := q.Get("error")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintf(w, "<h3>ShortFlow Google Authorization Failed</h3><p>%s</p><p>You may close this tab.</p>", html.EscapeString(msg))
			select {
			case errCh <- fmt.Errorf("Google OAuth denied: %s", msg):
			default:
			}
			return
		}
		if q.Get("state") != state {
			http.Error(w, "Invalid OAuth state", http.StatusBadRequest)
			return
		}
		code := q.Get("code")
		if code == "" {
			http.Error(w, "Missing authorization code", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, "<h3>ShortFlow connected to Google Drive</h3><p>Authorization succeeded. You can close this browser tab and return to ShortFlow.</p>")
		select {
		case codeCh <- code:
		default:
		}
	})

	srv := &http.Server{Handler: mux}
	go func() {
		_ = srv.Serve(ln)
	}()
	defer func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	authURL := cfg.AuthCodeURL(
		state,
		oauth2.AccessTypeOffline,
		oauth2.ApprovalForce,
		oauth2.S256ChallengeOption(verifier),
	)
	if openBrowser == nil {
		return store.OAuthStatus{}, errors.New("browser launcher unavailable")
	}
	if err := openBrowser(authURL); err != nil {
		return store.OAuthStatus{}, fmt.Errorf("open browser for Google sign-in: %w", err)
	}

	var code string
	select {
	case code = <-codeCh:
	case authErr := <-errCh:
		return store.OAuthStatus{}, authErr
	case <-ctx.Done():
		return store.OAuthStatus{}, ctx.Err()
	}

	tok, err := cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return store.OAuthStatus{}, fmt.Errorf("exchange Google OAuth token: %w", err)
	}
	rawTok, err := json.MarshalIndent(tok, "", "  ")
	if err != nil {
		return store.OAuthStatus{}, err
	}
	if err := oauthStore.SaveTokenBytes(append(rawTok, '\n')); err != nil {
		return store.OAuthStatus{}, err
	}
	return oauthStore.Status(), nil
}

// NewClientFromStore builds an authenticated Google Drive API client using client_secret.json + token.json.
func NewClientFromStore(ctx context.Context, oauthStore *store.OAuthStore) (Client, error) {
	return NewClientFromStoreWithHook(ctx, oauthStore, nil)
}

// NewClientFromStoreWithHook builds an authenticated Google Drive API client and invokes onReconnect if Google rejects the refresh token.
func NewClientFromStoreWithHook(ctx context.Context, oauthStore *store.OAuthStore, onReconnect func(store.OAuthStatus)) (Client, error) {
	if oauthStore == nil {
		return nil, errors.New("oauth store unavailable")
	}
	rawSecret, err := oauthStore.ReadClientSecret()
	if err != nil {
		return nil, fmt.Errorf("client_secret.json missing: %w", err)
	}
	rawToken, err := oauthStore.ReadTokenBytes()
	if err != nil {
		return nil, fmt.Errorf("Google Drive is not connected yet (token.json missing): %w", err)
	}
	var tok oauth2.Token
	if err := json.Unmarshal(rawToken, &tok); err != nil {
		return nil, fmt.Errorf("invalid token.json: %w", err)
	}
	if tok.AccessToken == "" && tok.RefreshToken == "" {
		return nil, errors.New("Google Drive is not connected yet")
	}
	cfg, err := google.ConfigFromJSON(rawSecret, DriveReadWriteScope)
	if err != nil {
		return nil, fmt.Errorf("parse client_secret.json: %w", err)
	}

	baseTS := cfg.TokenSource(ctx, &tok)
	ts := &persistingTokenSource{
		inner: baseTS,
		last:  tok,
		save: func(updated oauth2.Token) {
			if raw, mErr := json.MarshalIndent(updated, "", "  "); mErr == nil {
				_ = oauthStore.SaveTokenBytes(append(raw, '\n'))
			}
		},
		onInvalidGrant: func(err error) {
			st := oauthStore.SetReconnectRequired("Google Drive authorization expired or was revoked — click Reconnect Drive.")
			if onReconnect != nil {
				onReconnect(st)
			}
		},
	}
	return newGoogleClient(ctx, ts)
}

// IsInvalidGrantError reports whether err reflects an expired or revoked Google OAuth refresh token.
func IsInvalidGrantError(err error) bool {
	if err == nil {
		return false
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "invalid_grant") ||
		strings.Contains(lower, "token has been expired or revoked")
}

type persistingTokenSource struct {
	mu             sync.Mutex
	inner          oauth2.TokenSource
	last           oauth2.Token
	save           func(oauth2.Token)
	onInvalidGrant func(error)
}

func (p *persistingTokenSource) Token() (*oauth2.Token, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	tok, err := p.inner.Token()
	if err != nil {
		if IsInvalidGrantError(err) {
			if p.onInvalidGrant != nil {
				p.onInvalidGrant(err)
			}
			return nil, fmt.Errorf("Google Drive authorization expired or was revoked — click Reconnect Drive: %w", err)
		}
		return nil, err
	}
	if tok.AccessToken != p.last.AccessToken || tok.RefreshToken != p.last.RefreshToken {
		p.last = *tok
		if p.save != nil {
			p.save(*tok)
		}
	}
	return tok, nil
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
