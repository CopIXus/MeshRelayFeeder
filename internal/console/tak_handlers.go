package console

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/CopIXus/MeshRelayFeeder/internal/config"
	"github.com/CopIXus/MeshRelayFeeder/internal/tak"
)

type takEnrollRequest struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
}

type takImportRequest struct {
	P12Base64 string `json:"p12_base64"`
	Password  string `json:"password"`
}

func (s *Server) handleTAKEnroll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	var req takEnrollRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	cur, err := config.Load(s.cfgPath)
	if err != nil {
		cur = s.opts.Feeder.Config()
	}
	host := strings.TrimSpace(req.Host)
	if host == "" {
		host = strings.TrimSpace(cur.TAK.Host)
	}
	if host == "" {
		http.Error(w, "host is required", http.StatusBadRequest)
		return
	}
	port := req.Port
	if port == 0 {
		port = 8446
	}
	outDir := tak.DefaultCertDir(cur.SDRTrunk.DataDir)

	res, err := tak.Enroll(host, port, req.Username, req.Password, outDir)
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "message": err.Error()})
		return
	}

	cur.TAK.Host = host
	if cur.TAK.Port == 0 {
		cur.TAK.Port = 8089
	}
	cur.TAK.CertFile = res.CertFile
	cur.TAK.KeyFile = res.KeyFile
	cur.TAK.CAFile = res.CAFile
	cur.TAK.EnrolledAt = res.EnrolledAt
	cur.TAK.CertExpiry = res.CertExpiry

	if err := config.Save(s.cfgPath, cur); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	restartFeederSoon()
	writeJSON(w, map[string]any{"ok": true, "result": res, "message": "certs saved — restarting feeder"})
}

func (s *Server) handleTAKImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	var req takImportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	raw, err := base64.StdEncoding.DecodeString(req.P12Base64)
	if err != nil {
		http.Error(w, "invalid p12_base64", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	cur, err := config.Load(s.cfgPath)
	if err != nil {
		cur = s.opts.Feeder.Config()
	}
	outDir := tak.DefaultCertDir(cur.SDRTrunk.DataDir)

	res, err := tak.ImportP12(raw, req.Password, outDir)
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "message": err.Error()})
		return
	}

	cur.TAK.CertFile = res.CertFile
	cur.TAK.KeyFile = res.KeyFile
	cur.TAK.CAFile = res.CAFile
	cur.TAK.EnrolledAt = res.EnrolledAt
	cur.TAK.CertExpiry = res.CertExpiry

	if err := config.Save(s.cfgPath, cur); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	restartFeederSoon()
	writeJSON(w, map[string]any{"ok": true, "result": res, "message": "certs saved — restarting feeder"})
}

func restartFeederSoon() {
	go func() {
		time.Sleep(400 * time.Millisecond)
		_ = exec.Command("systemctl", "restart", "meshrelay-feeder").Run()
	}()
}