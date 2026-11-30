package console

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/CopIXus/MeshRelayFeeder/internal/config"
	"github.com/CopIXus/MeshRelayFeeder/internal/feeder"
)

// Options configures the management console.
type Options struct {
	ConfigPath     string
	InstallDir     string
	RTLAirbandPath string
	Version        string
	Feeder         *feeder.Feeder
	Logger         *log.Logger
}

// Server is the authenticated management UI.
type Server struct {
	opts     Options
	sessions *sessionStore
	mu       sync.Mutex
	cfgPath  string
}

// New creates the console HTTP handler.
func New(opts Options) *Server {
	if opts.Logger == nil {
		opts.Logger = log.Default()
	}
	if opts.RTLAirbandPath == "" {
		opts.RTLAirbandPath = "/etc/rtl_airband/rtl_airband.conf"
	}
	if opts.InstallDir == "" {
		opts.InstallDir = "/opt/meshrelay-feeder"
	}
	return &Server{
		opts:     opts,
		sessions: newSessionStore(opts.ConfigPath),
		cfgPath:  opts.ConfigPath,
	}
}

// Handler returns the console mux.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/login", s.handleLogin)
	mux.HandleFunc("/logout", s.handleLogout)
	mux.HandleFunc("/assets/", s.handleAssets)
	mux.HandleFunc("/api/status", s.auth(s.handleStatus))
	mux.HandleFunc("/api/config", s.auth(s.handleConfig))
	mux.HandleFunc("/api/system", s.auth(s.handleSystem))
	mux.HandleFunc("/api/update/check", s.auth(s.handleUpdateCheck))
	mux.HandleFunc("/api/update/install", s.auth(s.handleUpdateInstall))
	mux.HandleFunc("/api/restart", s.auth(s.handleRestart))
	mux.HandleFunc("/api/logos", s.auth(s.handleLogos))
	mux.HandleFunc("/api/logo", s.auth(s.handleLogo))
	mux.HandleFunc("/api/sdrtrunk/start", s.auth(s.handleSDRTrunkStart))
	mux.HandleFunc("/api/sdrtrunk/stop", s.auth(s.handleSDRTrunkStop))
	mux.HandleFunc("/api/plan/preview", s.auth(s.handlePlanPreview))
	mux.HandleFunc("/api/tak/enroll", s.auth(s.handleTAKEnroll))
	mux.HandleFunc("/api/tak/import", s.auth(s.handleTAKImport))
	return mux
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cfg := s.opts.Feeder.Config()
		if cfg.ConsolePassword != "" && !s.sessions.valid(r) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	cfg := s.opts.Feeder.Config()
	if cfg.ConsolePassword != "" && !s.sessions.valid(r) {
		serveWebFile(w, r, "login.html")
		return
	}
	serveWebFile(w, r, "index.html")
}

func (s *Server) handleAssets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/assets/")
	if name == "" || strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	serveWebFile(w, r, name)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	_ = r.ParseForm()
	cfg := s.opts.Feeder.Config()
	if !passwordOK(cfg.ConsolePassword, r.FormValue("password")) {
		http.Error(w, "bad password", http.StatusUnauthorized)
		return
	}
	s.sessions.issue(w)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.sessions.clear(w, r)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	snap := s.opts.Feeder.Status().Snapshot()
	// Gather SDRTrunk/TAK snapshots off the request path with a deadline so a
	// stuck manager mutex cannot freeze the Live console (channels/metrics).
	type extra struct {
		sdr any
		tak any
	}
	ch := make(chan extra, 1)
	go func() {
		var out extra
		if st := s.opts.Feeder.SDRTrunk(); st != nil {
			out.sdr = st.Snapshot()
		}
		if t := s.opts.Feeder.TAK(); t != nil {
			out.tak = t.Snapshot()
		}
		ch <- out
	}()
	select {
	case out := <-ch:
		snap.SDRTrunk = out.sdr
		snap.TAK = out.tak
	case <-time.After(2 * time.Second):
		snap.SDRTrunk = map[string]any{"running": false, "detail": "status timeout — decoder manager busy"}
	}
	writeJSON(w, snap)
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, s.opts.Feeder.Config().Public())
	case http.MethodPost:
		s.saveConfig(w, r)
	default:
		http.Error(w, "method", http.StatusMethodNotAllowed)
	}
}

func (s *Server) saveConfig(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var incoming config.Config
	if err := json.NewDecoder(r.Body).Decode(&incoming); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	cur, err := config.Load(s.cfgPath)
	if err != nil {
		// first save — use feeder's in-memory config as base for secrets
		cur = s.opts.Feeder.Config()
	}

	// Preserve console password unless a new one is provided.
	if incoming.ConsolePassword == "" {
		incoming.ConsolePassword = cur.ConsolePassword
	}
	// Preserve write-only feed passwords when blank in the POST.
	byServer := map[string]config.Server{}
	for _, srv := range cur.Servers {
		byServer[srv.ID] = srv
	}
	for i := range incoming.Servers {
		old, ok := byServer[incoming.Servers[i].ID]
		if !ok {
			continue
		}
		oldFeeds := map[string]config.Feed{}
		for _, f := range old.Feeds {
			oldFeeds[f.ChannelID] = f
		}
		for j := range incoming.Servers[i].Feeds {
			f := &incoming.Servers[i].Feeds[j]
			of, ok := oldFeeds[f.ChannelID]
			if !ok {
				continue
			}
			if f.LMRPassword == "" {
				f.LMRPassword = of.LMRPassword
			}
			if f.ZelloPassword == "" {
				f.ZelloPassword = of.ZelloPassword
			}
		}
	}

	if err := config.Save(s.cfgPath, &incoming); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	rtlBefore, _ := os.ReadFile(s.opts.RTLAirbandPath)
	present := presentDeviceIDs()
	if err := WriteRTLAirbandPresent(s.opts.RTLAirbandPath, &incoming, present); err != nil {
		s.opts.Logger.Printf("rtl_airband write: %v", err)
	}
	rtlAfter, _ := os.ReadFile(s.opts.RTLAirbandPath)
	if !bytes.Equal(rtlBefore, rtlAfter) {
		if err := exec.Command("systemctl", "restart", "rtl_airband").Run(); err != nil {
			s.opts.Logger.Printf("rtl_airband restart: %v", err)
		}
	}

	applyErr := s.opts.Feeder.ApplyConfig(&incoming)
	msg := "saved"
	switch {
	case applyErr == nil:
		msg = "saved — applied in process"
	case errors.Is(applyErr, feeder.ErrNeedsRestart):
		msg = "saved — restarting feeder"
		go func() {
			time.Sleep(400 * time.Millisecond)
			_ = exec.Command("systemctl", "restart", "meshrelay-feeder").Run()
		}()
	default:
		s.opts.Logger.Printf("apply config: %v", applyErr)
		msg = "saved — restarting feeder (apply failed)"
		go func() {
			time.Sleep(400 * time.Millisecond)
			_ = exec.Command("systemctl", "restart", "meshrelay-feeder").Run()
		}()
	}
	writeJSON(w, map[string]any{"ok": true, "message": msg})
}

func (s *Server) handleSystem(w http.ResponseWriter, r *http.Request) {
	cfg := s.opts.Feeder.Config()
	writeJSON(w, annotatePower(collectSysInfo(s.opts.InstallDir, s.opts.Version), cfg.PowerMinVolts, cfg.PowerMinAmps))
}

func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, checkUpdate(s.opts.InstallDir))
}

func (s *Server) handleUpdateInstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, installUpdate(s.opts.InstallDir))
}

func (s *Server) handleRestart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		_ = exec.Command("systemctl", "restart", "rtl_airband").Run()
		_ = exec.Command("systemctl", "restart", "meshrelay-feeder").Run()
	}()
	writeJSON(w, map[string]any{"ok": true, "message": "restarting"})
}

func (s *Server) handleSDRTrunkStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	st := s.opts.Feeder.SDRTrunk()
	if st == nil {
		http.Error(w, "no sdrtrunk manager", http.StatusInternalServerError)
		return
	}
	if err := st.Start(); err != nil {
		writeJSON(w, map[string]any{"ok": false, "message": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true, "message": "decoder starting", "status": st.Snapshot()})
}

func (s *Server) handleSDRTrunkStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	st := s.opts.Feeder.SDRTrunk()
	if st != nil {
		st.Stop()
	}
	writeJSON(w, map[string]any{"ok": true, "message": "decoder stopped"})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// EnsureConfigDir creates /etc/meshrelay-feeder if needed.
func EnsureConfigDir(path string) error {
	return os.MkdirAll(filepath.Dir(path), 0755)
}
