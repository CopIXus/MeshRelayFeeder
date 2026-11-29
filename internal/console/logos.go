package console

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var channelIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func (s *Server) logoDir() string {
	return filepath.Join(filepath.Dir(s.cfgPath), "logos")
}

type logoItem struct {
	ChannelID string `json:"channel_id"`
	Mtime     int64  `json:"mtime"`
}

func (s *Server) handleLogos(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, s.listLogos())
}

func (s *Server) listLogos() []logoItem {
	entries, err := os.ReadDir(s.logoDir())
	if err != nil {
		return []logoItem{}
	}
	var out []logoItem
	seen := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		id := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		if !channelIDRe.MatchString(id) || seen[id] {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		seen[id] = true
		out = append(out, logoItem{ChannelID: id, Mtime: info.ModTime().Unix()})
	}
	if out == nil {
		out = []logoItem{}
	}
	return out
}

func (s *Server) handleLogo(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("channel")
	if !channelIDRe.MatchString(id) {
		http.Error(w, "channel id required", http.StatusBadRequest)
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.serveLogo(w, r, id)
	case http.MethodPost:
		s.saveLogo(w, r, id)
	case http.MethodDelete:
		s.deleteLogo(id)
		writeJSON(w, map[string]any{"ok": true})
	default:
		http.Error(w, "method", http.StatusMethodNotAllowed)
	}
}

func (s *Server) logoPath(id string) string {
	matches, _ := filepath.Glob(filepath.Join(s.logoDir(), id+".*"))
	if len(matches) == 0 {
		return ""
	}
	return matches[0]
}

func (s *Server) serveLogo(w http.ResponseWriter, r *http.Request, id string) {
	path := s.logoPath(id)
	if path == "" {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, path)
}

func (s *Server) saveLogo(w http.ResponseWriter, r *http.Request, id string) {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "logo too large", http.StatusBadRequest)
		return
	}
	ext, ok := imageExt(body)
	if !ok {
		http.Error(w, "logo must be PNG, JPEG, GIF, or WebP", http.StatusBadRequest)
		return
	}
	dir := s.logoDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.deleteLogo(id)
	dest := filepath.Join(dir, id+ext)
	if err := os.WriteFile(dest, body, 0644); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "channel_id": id, "mtime": time.Now().Unix()})
}

func (s *Server) deleteLogo(id string) {
	matches, _ := filepath.Glob(filepath.Join(s.logoDir(), id+".*"))
	for _, p := range matches {
		_ = os.Remove(p)
	}
}

func imageExt(b []byte) (string, bool) {
	if len(b) >= 8 && string(b[:8]) == "\x89PNG\r\n\x1a\n" {
		return ".png", true
	}
	if len(b) >= 3 && b[0] == 0xff && b[1] == 0xd8 && b[2] == 0xff {
		return ".jpg", true
	}
	if len(b) >= 6 && (string(b[:6]) == "GIF87a" || string(b[:6]) == "GIF89a") {
		return ".gif", true
	}
	if len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP" {
		return ".webp", true
	}
	return "", false
}
