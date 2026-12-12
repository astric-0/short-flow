package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// OAuthStatus summarizes local Google Drive OAuth readiness without exposing secrets.
type OAuthStatus struct {
	HasClientSecret  bool   `json:"hasClientSecret"`
	HasToken         bool   `json:"hasToken"`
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
	secretPath string
	tokenPath  string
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
	}
	return st
}

// ReadClientSecret loads the locally saved client_secret.json bytes.
func (o *OAuthStore) ReadClientSecret() ([]byte, error) {
	return os.ReadFile(o.secretPath)
}

// ReadTokenBytes loads the locally saved token.json bytes.
func (o *OAuthStore) ReadTokenBytes() ([]byte, error) {
	return os.ReadFile(o.tokenPath)
}

// SaveTokenBytes atomically writes OAuth token JSON with owner-only permissions.
func (o *OAuthStore) SaveTokenBytes(raw []byte) error {
	return WriteAtomicPerm(o.tokenPath, raw, 0o600)
}

func maskClientID(id string) string {
	id = strings.TrimSpace(id)
	if len(id) <= 16 {
		return id
	}
	return id[:8] + "..." + id[len(id)-8:]
}
