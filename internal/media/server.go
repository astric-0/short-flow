package media

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// DriveThumbFunc fetches thumbnail image bytes and MIME type for a Google Drive file ID.
type DriveThumbFunc func(ctx context.Context, fileID, hintURL, version string) ([]byte, string, error)

// QAGridFunc generates an annotated coordinate QA grid PNG for srcPath and returns dstPath.
type QAGridFunc func(srcPath string) (string, error)

// Server serves registered local cached media files and proxied Drive thumbnails over 127.0.0.1.
type Server struct {
	mu            sync.RWMutex
	token         string
	baseURL        string
	thumbBaseURL   string
	qaGridURL      string
	proxyAudioBase string
	files          map[string]string
	driveHints    map[string]string
	thumbFailAt   map[string]time.Time
	thumbInflight map[string]*thumbFlight
	thumbFn       DriveThumbFunc
	qaGridFn      QAGridFunc
	ln            net.Listener
	srv           *http.Server
}

type thumbFlight struct {
	done chan struct{}
	data []byte
	ct   string
	err  error
}

// Start launches a loopback HTTP server bound to 127.0.0.1 on an ephemeral port.
func Start() (*Server, error) {
	tokenBytes := make([]byte, 16)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, err
	}
	token := hex.EncodeToString(tokenBytes)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen loopback media server: %w", err)
	}

	addr := ln.Addr().String()
	s := &Server{
		token:         token,
		baseURL:        fmt.Sprintf("http://%s/media/%s", addr, token),
		thumbBaseURL:   fmt.Sprintf("http://%s/thumb/%s", addr, token),
		qaGridURL:      fmt.Sprintf("http://%s/studio/qa-grid", addr),
		proxyAudioBase: fmt.Sprintf("http://%s/proxy-audio/%s", addr, token),
		files:          make(map[string]string),
		driveHints:    make(map[string]string),
		thumbFailAt:   make(map[string]time.Time),
		thumbInflight: make(map[string]*thumbFlight),
		ln:            ln,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/media/", s.handleMedia)
	mux.HandleFunc("/thumb/", s.handleDriveThumb)
	mux.HandleFunc("/studio/qa-grid", s.handleQAGrid)
	mux.HandleFunc("/proxy-audio/", s.handleProxyAudio)
	s.srv = &http.Server{Handler: mux}

	go func() {
		_ = s.srv.Serve(ln)
	}()
	return s, nil
}

// SetDriveThumbnailHandler registers the callback used to fetch/cache Google Drive thumbnails lazily.
func (s *Server) SetDriveThumbnailHandler(fn DriveThumbFunc) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.thumbFn = fn
	s.mu.Unlock()
}

// SetQAGridHandler registers the callback used to render 10% coordinate QA grids for Studio images.
func (s *Server) SetQAGridHandler(fn QAGridFunc) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.qaGridFn = fn
	s.mu.Unlock()
}

// QAGridURL returns the loopback endpoint URL for generating Studio QA grid overlays.
func (s *Server) QAGridURL() string {
	if s == nil {
		return ""
	}
	s.mu.RLock()
	hasFn := s.qaGridFn != nil
	u := s.qaGridURL
	s.mu.RUnlock()
	if !hasFn {
		return ""
	}
	return u
}

func (s *Server) handleQAGrid(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.mu.RLock()
	fn := s.qaGridFn
	s.mu.RUnlock()
	if fn == nil {
		http.NotFound(w, r)
		return
	}
	rawPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if rawPath == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "path query parameter is required"})
		return
	}
	dstPath, err := fn(rawPath)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "gridPath": dstPath})
}

// RegisterDriveThumbnail stores an optional Drive thumbnailLink hint and returns a tokenized loopback URL.
func (s *Server) RegisterDriveThumbnail(fileID, hintURL, version string) string {
	if s == nil || strings.TrimSpace(fileID) == "" {
		return ""
	}
	cleanID := strings.TrimSpace(fileID)
	s.mu.Lock()
	if strings.TrimSpace(hintURL) != "" {
		s.driveHints[cleanID] = strings.TrimSpace(hintURL)
	}
	s.mu.Unlock()
	u := s.thumbBaseURL + "/" + url.PathEscape(cleanID)
	if v := strings.TrimSpace(version); v != "" {
		u += "?v=" + url.QueryEscape(v)
	}
	return u
}

// RegisterSafe hashes uniqueKey so filenames containing #, %, ?, or spaces always yield valid loopback URLs.
func (s *Server) RegisterSafe(prefix, uniqueKey, localPath string) string {
	if s == nil {
		return ""
	}
	sum := sha256.Sum256([]byte(uniqueKey))
	ext := strings.ToLower(filepath.Ext(localPath))
	if len(ext) > 10 {
		ext = ""
	}
	safeKey := strings.Trim(prefix, "/") + "/" + hex.EncodeToString(sum[:12]) + ext
	return s.Register(safeKey, localPath)
}

// Register exposes localPath under key and returns its tokenized loopback URL.
func (s *Server) Register(key, localPath string) string {
	cleanKey := strings.TrimLeft(key, "/")
	s.mu.Lock()
	s.files[cleanKey] = filepath.Clean(localPath)
	s.mu.Unlock()
	return s.baseURL + "/" + cleanKey
}

// UnregisterByPath removes any registered route pointing to localPath (used when cache evicts a file).
func (s *Server) UnregisterByPath(localPath string) {
	if s == nil || strings.TrimSpace(localPath) == "" {
		return
	}
	target := filepath.Clean(localPath)
	s.mu.Lock()
	for k, p := range s.files {
		if strings.EqualFold(p, target) {
			delete(s.files, k)
		}
	}
	s.mu.Unlock()
}

// Close shuts down the loopback media listener.
func (s *Server) Close() error {
	if s == nil || s.srv == nil {
		return nil
	}
	return s.srv.Close()
}

func (s *Server) handleMedia(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	prefix := "/media/" + s.token + "/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		http.NotFound(w, r)
		return
	}
	key := strings.TrimPrefix(r.URL.Path, prefix)

	s.mu.RLock()
	path, ok := s.files[key]
	s.mu.RUnlock()
	if !ok {
		http.NotFound(w, r)
		return
	}

	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}

	if ct := mime.TypeByExtension(filepath.Ext(path)); ct != "" {
		w.Header().Set("Content-Type", ct)
	} else if ext := strings.ToLower(filepath.Ext(path)); ext == ".mp4" || ext == ".m4v" {
		w.Header().Set("Content-Type", "video/mp4")
	} else if ext == ".svg" {
		w.Header().Set("Content-Type", "image/svg+xml")
	} else if ext == ".webp" {
		w.Header().Set("Content-Type", "image/webp")
	} else if ext == ".ttf" {
		w.Header().Set("Content-Type", "font/ttf")
	} else if ext == ".otf" {
		w.Header().Set("Content-Type", "font/otf")
	} else if ext == ".woff2" {
		w.Header().Set("Content-Type", "font/woff2")
	} else if ext == ".mp3" {
		w.Header().Set("Content-Type", "audio/mpeg")
	} else if ext == ".wav" {
		w.Header().Set("Content-Type", "audio/wav")
	} else if ext == ".ogg" {
		w.Header().Set("Content-Type", "audio/ogg")
	} else if ext == ".pdf" {
		w.Header().Set("Content-Type", "application/pdf")
	}
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, filepath.Base(path), info.ModTime(), f)
}

// ProxyAudioURL returns the loopback streaming proxy URL for an allowlisted Incompetech MP3.
func (s *Server) ProxyAudioURL(mp3URL string) string {
	if s == nil || !isAllowlistedProxyAudioURL(mp3URL) {
		return ""
	}
	return s.proxyAudioBase + "?url=" + url.QueryEscape(strings.TrimSpace(mp3URL))
}

func isAllowlistedProxyAudioURL(raw string) bool {
	const prefix = "https://incompetech.com/music/royalty-free/mp3-royaltyfree/"
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, prefix) || strings.Contains(trimmed, "..") {
		return false
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "incompetech.com") {
		return false
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	rest := strings.TrimPrefix(trimmed, prefix)
	return rest != "" && !strings.ContainsAny(rest, `/\`)
}

func (s *Server) handleProxyAudio(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	expectedPrefix := "/proxy-audio/" + s.token
	if r.URL.Path != expectedPrefix && r.URL.Path != expectedPrefix+"/" {
		http.NotFound(w, r)
		return
	}
	target := strings.TrimSpace(r.URL.Query().Get("url"))
	if !isAllowlistedProxyAudioURL(target) {
		http.Error(w, "forbidden audio source", http.StatusForbidden)
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if rng := r.Header.Get("Range"); rng != "" {
		req.Header.Set("Range", rng)
	}
	client := &http.Client{Timeout: 45 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	w.Header().Set("Content-Type", "audio/mpeg")
	w.Header().Set("Accept-Ranges", "bytes")
	if cl := resp.Header.Get("Content-Length"); cl != "" {
		w.Header().Set("Content-Length", cl)
	}
	if cr := resp.Header.Get("Content-Range"); cr != "" {
		w.Header().Set("Content-Range", cr)
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
}

func (s *Server) handleDriveThumb(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	prefix := "/thumb/" + s.token + "/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		http.NotFound(w, r)
		return
	}
	fileID := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, prefix))
	if fileID == "" || strings.Contains(fileID, "/") {
		http.NotFound(w, r)
		return
	}
	version := strings.TrimSpace(r.URL.Query().Get("v"))
	flightKey := fileID + "@" + version

	s.mu.RLock()
	fn := s.thumbFn
	hint := s.driveHints[fileID]
	failAt, hasFail := s.thumbFailAt[flightKey]
	s.mu.RUnlock()

	if fn == nil {
		http.NotFound(w, r)
		return
	}
	if hasFail && time.Since(failAt) < 60*time.Second {
		http.NotFound(w, r)
		return
	}

	s.mu.Lock()
	if existing, ok := s.thumbInflight[flightKey]; ok {
		s.mu.Unlock()
		<-existing.done
		if existing.err != nil || len(existing.data) == 0 {
			http.NotFound(w, r)
			return
		}
		serveThumbBytes(w, existing.data, existing.ct)
		return
	}
	fl := &thumbFlight{done: make(chan struct{})}
	s.thumbInflight[flightKey] = fl
	s.mu.Unlock()

	data, ct, err := fn(r.Context(), fileID, hint, version)
	fl.data = data
	fl.ct = ct
	fl.err = err
	close(fl.done)

	s.mu.Lock()
	delete(s.thumbInflight, flightKey)
	if err != nil || len(data) == 0 {
		s.thumbFailAt[flightKey] = time.Now()
	} else {
		delete(s.thumbFailAt, flightKey)
	}
	s.mu.Unlock()

	if err != nil || len(data) == 0 {
		http.NotFound(w, r)
		return
	}
	serveThumbBytes(w, data, ct)
}

func serveThumbBytes(w http.ResponseWriter, data []byte, contentType string) {
	if contentType == "" {
		contentType = http.DetectContentType(data)
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
