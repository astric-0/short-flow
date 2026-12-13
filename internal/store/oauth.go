package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// OAuthStatus summarizes local Google Drive OAuth readiness without exposing secrets.
type OAuthStatus struct {
	HasClientSecret  bool   `json:"hasClientSecret"`
	HasToken         bool   `json:"hasToken"`
	NeedsReconnect   bool   `json:"needsReconnect,omitempty"`
	AuthError        string `json:"authError,omitempty"`
	ClientIDPreview  string `json:"clientIdPreview,omitempty"`
	ClientSecretPath string `json:"clientSecretPath"`
	TokenPath        string `json:"tokenPath"`
}

type googleOAuthFile struct {
	Installed *googleOAuthClient `json:"installed"`
	Web       *googleOAuthClient `json:"web"`
}

type googleOAuthClient struct {
	ClientID     string   `json:"client_id"`
	ClientSecret string   `json:"client_secret"`
	RedirectURIs []string `json:"redirect_uris"`
}

// OAuthStore manages client-supplied OAuth JSON and refresh tokens strictly on local disk.
type OAuthStore struct {
	mu             sync.RWMutex
	secretPath     string
	tokenPath      string
	needsReconnect bool
	authError      string
}

// NewOAuthStore creates an OAuthStore rooted under baseDir/oauth.
func NewOAuthStore(baseDir string) *OAuthStore {
	dir := filepath.Join(baseDir, "oauth")
	return &OAuthStore{
		secretPath: filepath.Join(dir, "client_secret.json"),
		tokenPath:  filepath.Join(dir, "token.json"),
	}
}

// ImportClientSecret validates a Google Desktop App client_secret.json payload and saves it locally.
func (o *OAuthStore) ImportClientSecret(raw []byte) (OAuthStatus, error) {
	var parsed googleOAuthFile
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return OAuthStatus{}, fmt.Errorf("invalid JSON in client_secret file: %w", err)
	}
	if parsed.Installed == nil && parsed.Web != nil {
		return OAuthStatus{}, errors.New("this appears to be a Web application OAuth JSON; please create an OAuth Client ID of type 'Desktop app' in Google Cloud Console")
	}
	if parsed.Installed == nil {
		return OAuthStatus{}, errors.New("missing 'installed' Desktop OAuth client configuration")
	}
	cid := strings.TrimSpace(parsed.Installed.ClientID)
	csec := strings.TrimSpace(parsed.Installed.ClientSecret)
	if cid == "" || csec == "" {
		return OAuthStatus{}, errors.New("client_secret.json must include non-empty installed.client_id and installed.client_secret")
	}
	if err := WriteAtomicPerm(o.secretPath, raw, 0o600); err != nil {
		return OAuthStatus{}, fmt.Errorf("save client_secret.json: %w", err)
	}
	return o.Status(), nil
}

// Status reports current local OAuth readiness.
func (o *OAuthStore) Status() OAuthStatus {
	o.mu.RLock()
	needsReconnect := o.needsReconnect
	authErr := o.authError
	o.mu.RUnlock()

	st := OAuthStatus{
		ClientSecretPath: o.secretPath,
		TokenPath:        o.tokenPath,
	}
	if raw, err := os.ReadFile(o.secretPath); err == nil {
		var parsed googleOAuthFile
		if json.Unmarshal(raw, &parsed) == nil && parsed.Installed != nil && parsed.Installed.ClientID != "" {
			st.HasClientSecret = true
			st.ClientIDPreview = maskClientID(parsed.Installed.ClientID)
		}
	}
	if raw, err := os.ReadFile(o.tokenPath); err == nil && len(strings.TrimSpace(string(raw))) > 2 {
		st.HasToken = true
		st.NeedsReconnect = needsReconnect
		st.AuthError = authErr
	}
	return st
}

// SetReconnectRequired marks the local token as expired/revoked until browser re-auth replaces it.
func (o *OAuthStore) SetReconnectRequired(reason string) OAuthStatus {
	o.mu.Lock()
	o.needsReconnect = true
	o.authError = strings.TrimSpace(reason)
	o.mu.Unlock()
	return o.Status()
}

// ClearReconnectRequired clears any prior expired-token flag.
func (o *OAuthStore) ClearReconnectRequired() OAuthStatus {
	o.mu.Lock()
	o.needsReconnect = false
	o.authError = ""
	o.mu.Unlock()
	return o.Status()
}

// ReadClientSecret loads the locally saved client_secret.json bytes.
func (o *OAuthStore) ReadClientSecret() ([]byte, error) {
	return os.ReadFile(o.secretPath)
}

// ReadTokenBytes loads the locally saved token.json bytes.
func (o *OAuthStore) ReadTokenBytes() ([]byte, error) {
	return os.ReadFile(o.tokenPath)
}

// SaveTokenBytes atomically writes OAuth token JSON with owner-only permissions and resets reconnect state.
func (o *OAuthStore) SaveTokenBytes(raw []byte) error {
	if err := WriteAtomicPerm(o.tokenPath, raw, 0o600); err != nil {
		return err
	}
	o.ClearReconnectRequired()
	return nil
}

func maskClientID(id string) string {
	id = strings.TrimSpace(id)
	if len(id) <= 16 {
		return id
	}
	return id[:8] + "..." + id[len(id)-8:]
}
