package media

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Server serves registered local cached video files over 127.0.0.1 with HTTP 206 Range support.
type Server struct {
	mu      sync.RWMutex
	token   string
	baseURL string
	files   map[string]string
	ln      net.Listener
	srv     *http.Server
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

	s := &Server{
		token:   token,
		baseURL: fmt.Sprintf("http://%s/media/%s", ln.Addr().String(), token),
		files:   make(map[string]string),
		ln:      ln,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/media/", s.handleMedia)
	s.srv = &http.Server{Handler: mux}

	go func() {
		_ = s.srv.Serve(ln)
	}()
	return s, nil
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
