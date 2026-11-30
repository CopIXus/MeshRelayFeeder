package sdrtrunk

import (
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/CopIXus/MeshRelayFeeder/internal/config"
)

// Paths under the feeder data directory.
const (
	DefaultDataDir = "/var/lib/meshrelay-feeder"
	Display        = ":99"

	maxSupervisedRestarts = 25
	minRestartBackoff     = time.Second
	maxRestartBackoff     = 30 * time.Second
)

// Manager runs CopIXus SDRTrunk and keeps exporter properties set.
type Manager struct {
	DataDir string
	Log     *log.Logger

	mu              sync.Mutex
	cmd             *exec.Cmd
	xvfb            *exec.Cmd
	running         bool
	wantRunning     bool
	detail          string
	logRing         *logRing
	restarts        int
	configSystems   []config.RadioSystem
	tunerReceivers  []config.Receiver
	layoutSystems   []System
}

// Status is exported to the console.
type Status struct {
	Running   bool     `json:"running"`
	Installed bool     `json:"installed"`
	Detail    string   `json:"detail,omitempty"`
	AppDir    string   `json:"app_dir"`
	Playlist  string   `json:"playlist"`
	LogTail   []string `json:"log_tail,omitempty"`
}

func (m *Manager) logf(format string, args ...any) {
	if m.Log != nil {
		m.Log.Printf("sdrtrunk: "+format, args...)
	}
}

func (m *Manager) data() string {
	if m.DataDir != "" {
		return m.DataDir
	}
	return DefaultDataDir
}

func (m *Manager) appDir() string {
	return filepath.Join(m.data(), "sdrtrunk", "app")
}

func (m *Manager) playlistPath() string {
	return filepath.Join(m.data(), "SDRTrunk", "playlist", "default.xml")
}

func (m *Manager) propertiesPath() string {
	return filepath.Join(m.data(), "SDRTrunk", "SDRTrunk.properties")
}

func (m *Manager) tunerConfigPath() string {
	return filepath.Join(m.data(), "SDRTrunk", "tuner_configuration.json")
}

// SetRadioSystems stores v2 config systems for playlist generation on Start.
func (m *Manager) SetRadioSystems(systems []config.RadioSystem) {
	m.mu.Lock()
	m.configSystems = append([]config.RadioSystem(nil), systems...)
	m.mu.Unlock()
}

// SetTunerReceivers stores USB receiver hints for tuner_configuration.json.
func (m *Manager) SetTunerReceivers(receivers []config.Receiver) {
	m.mu.Lock()
	m.tunerReceivers = append([]config.Receiver(nil), receivers...)
	m.mu.Unlock()
}

func jvmMaxHeapMB() int {
	const (
		floorMB = 448
		capMB   = 2048
	)
	mb := linuxMemBudgetMB()
	if mb <= 0 {
		return floorMB
	}
	heap := mb / 4
	if heap < floorMB {
		heap = floorMB
	}
	if heap > capMB {
		heap = capMB
	}
	return heap
}

func (m *Manager) logRingOrNew() *logRing {
	if m.logRing == nil {
		m.logRing = newLogRing(defaultLogRingLines)
	}
	return m.logRing
}

// Installed reports whether the CopIXus/SDRTrunk app tree is present.
func (m *Manager) Installed() bool {
	lib := filepath.Join(m.appDir(), "lib")
	ents, err := os.ReadDir(lib)
	if err != nil {
		return false
	}
	for _, e := range ents {
		name := e.Name()
		if len(name) > 10 && name[:10] == "sdr-trunk-" && filepath.Ext(name) == ".jar" {
			return true
		}
	}
	return false
}

// Snapshot returns console status.
func (m *Manager) Snapshot() Status {
	// Filesystem probe outside the mutex so a stuck lock elsewhere cannot
	// serialize behind ReadDir, and so Snapshot never nests locks.
	installed := m.Installed()
	appDir := m.appDir()
	playlist := m.playlistPath()

	m.mu.Lock()
	defer m.mu.Unlock()
	st := Status{
		Running:   m.running,
		Installed: installed,
		Detail:    m.detail,
		AppDir:    appDir,
		Playlist:  playlist,
	}
	if m.logRing != nil {
		st.LogTail = m.logRing.Tail()
	}
	return st
}

// EnsureLayout writes playlist, tuner config, and exporter properties.
func (m *Manager) EnsureLayout(systems []System) error {
	if len(systems) == 0 {
		m.logf("playlist: no channels, using Elizabethton DMR default")
		systems = ElizabethtonDMR()
	}
	m.mu.Lock()
	m.layoutSystems = append([]System(nil), systems...)
	receivers := append([]config.Receiver(nil), m.tunerReceivers...)
	m.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(m.playlistPath()), 0755); err != nil {
		return err
	}
	if err := WritePlaylist(m.playlistPath(), systems); err != nil {
		return err
	}
	if err := WriteTunerConfig(m.tunerConfigPath(), receivers); err != nil {
		return err
	}
	return m.writeProperties()
}

func (m *Manager) writeProperties() error {
	path := m.propertiesPath()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	body := `# MeshRelayFeeder — SDRTrunk exporters (lean / headless-friendly)
spectrum_export_enabled=false
spectrum_export_host=127.0.0.1
spectrum_export_port=29501
geo_event_export_enabled=true
geo_event_export_host=127.0.0.1
geo_event_export_port=29500
audio_export_enabled=true
audio_export_host=127.0.0.1
audio_export_port=29502
spectral.display.enabled=false
spectral.display.frame.rate=1
`
	return os.WriteFile(path, []byte(body), 0644)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func (m *Manager) clearStaleLocked() {
	if m.cmd != nil && m.cmd.Process != nil {
		if err := m.cmd.Process.Signal(syscall.Signal(0)); err == nil {
			return
		}
	}
	m.running = false
}

func (m *Manager) ensureXvfbLocked() error {
	if _, err := exec.LookPath("Xvfb"); err != nil {
		return nil // optional; headless JVM does not need Xvfb
	}
	// Reap prior child if it died (avoids zombies / :99 lock fights).
	if m.xvfb != nil && m.xvfb.Process != nil {
		if err := m.xvfb.Process.Signal(syscall.Signal(0)); err != nil {
			m.xvfb = nil
		} else {
			return nil // already have a live Xvfb we own
		}
	}
	// Clear orphaned display lock from external pkills.
	_ = exec.Command("pkill", "-f", "Xvfb "+Display).Run()
	time.Sleep(200 * time.Millisecond)
	_ = os.Remove("/tmp/.X99-lock")
	_ = os.Remove("/tmp/.X11-unix/X99")

	m.xvfb = exec.Command("Xvfb", Display, "-screen", "0", "1024x768x16", "-ac")
	m.xvfb.Stdout = nil
	m.xvfb.Stderr = nil
	if err := m.xvfb.Start(); err != nil {
		m.xvfb = nil
		return fmt.Errorf("Xvfb: %w", err)
	}
	go func(c *exec.Cmd) { _ = c.Wait() }(m.xvfb)
	time.Sleep(500 * time.Millisecond)
	return nil
}

// Start launches SDRTrunk (AWT headless; no Xvfb). No-op if already running.
func (m *Manager) Start() error {
	m.mu.Lock()
	m.wantRunning = true
	if m.running {
		m.clearStaleLocked()
		if m.running {
			m.mu.Unlock()
			return nil
		}
		m.detail = "stale process cleared"
	}
	m.mu.Unlock()

	if !m.Installed() {
		m.mu.Lock()
		m.detail = "SDRTrunk not installed — run deploy/install-sdrtrunk.sh"
		m.mu.Unlock()
		return fmt.Errorf("SDRTrunk not installed — run deploy/install-sdrtrunk.sh")
	}

	m.mu.Lock()
	systems := append([]System(nil), m.layoutSystems...)
	cfgSystems := append([]config.RadioSystem(nil), m.configSystems...)
	m.mu.Unlock()

	if len(systems) == 0 {
		systems = ResolvePlaylistSystems(cfgSystems)
	}
	if err := m.EnsureLayout(systems); err != nil {
		m.mu.Lock()
		m.detail = err.Error()
		m.mu.Unlock()
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running {
		return nil
	}
	return m.launchLocked()
}

func (m *Manager) launchLocked() error {
	ring := m.logRingOrNew()
	bin := filepath.Join(m.appDir(), "bin", "java")
	jarGlob := filepath.Join(m.appDir(), "lib", "*")
	cp := jarGlob
	if jmbe := filepath.Join(m.data(), "SDRTrunk", "jmbe", "jmbe-3.0.0.jar"); fileExists(jmbe) {
		cp = jarGlob + string(os.PathListSeparator) + jmbe
	}
	gcLog := filepath.Join(m.data(), "SDRTrunk", "logs", "gc.log")
	_ = os.MkdirAll(filepath.Dir(gcLog), 0755)

	heapMB := jvmMaxHeapMB()
	m.logf("jvm heap -Xmx=%dm (linux mem budget)", heapMB)
	args := []string{
		"-Duser.home=" + m.data(),
		"-Djava.awt.headless=true",
		"-Dprism.order=sw",
		"-Dprism.verbose=false",
		"--add-exports=javafx.base/com.sun.javafx.event=ALL-UNNAMED",
		"--add-modules=jdk.incubator.vector",
		"--enable-preview",
		"--sun-misc-unsafe-memory-access=allow",
		"-XX:+UseCompactObjectHeaders",
		"-XX:+ExitOnOutOfMemoryError",
		"-Xlog:gc*:file=" + gcLog + ":time,uptime,level,tags",
		"--enable-native-access=javafx.graphics",
		"--enable-native-access=ALL-UNNAMED",
		fmt.Sprintf("-Xmx%dm", heapMB),
		"-classpath", cp,
		"io.github.dsheirer.gui.SDRTrunk",
	}
	env := append(os.Environ(),
		"HOME="+m.data(),
	)
	cmd := exec.Command(bin, args...)
	cmd.Env = env
	cmd.Dir = m.appDir()
	cmd.Stdout = io.MultiWriter(ring)
	cmd.Stderr = io.MultiWriter(ring)
	if err := cmd.Start(); err != nil {
		script := filepath.Join(m.appDir(), "bin", "sdr-trunk")
		cmd = exec.Command(script)
		cmd.Env = append(env, "JAVA_TOOL_OPTIONS=-Duser.home="+m.data()+" -Xmx512m -XX:+ExitOnOutOfMemoryError")
		cmd.Dir = m.appDir()
		cmd.Stdout = io.MultiWriter(ring)
		cmd.Stderr = io.MultiWriter(ring)
		if err2 := cmd.Start(); err2 != nil {
			m.detail = err2.Error()
			return err2
		}
	}
	m.cmd = cmd
	m.running = true
	m.detail = "started"
	m.logf("started pid=%d", cmd.Process.Pid)
	go m.wait(cmd)
	return nil
}

func (m *Manager) applyExitLocked(cmd *exec.Cmd, err error) (wantRestart bool) {
	if m.cmd != cmd {
		return false
	}
	m.cmd = nil
	m.running = false
	if err != nil {
		m.detail = err.Error()
		m.logf("exited: %v", err)
	} else {
		m.detail = "exited"
		m.logf("exited cleanly")
	}
	return m.wantRunning
}

func (m *Manager) wait(cmd *exec.Cmd) {
	err := cmd.Wait()
	m.mu.Lock()
	wantRestart := m.applyExitLocked(cmd, err)
	restarts := m.restarts
	m.mu.Unlock()
	if wantRestart {
		go m.superviseRestart(restarts)
	}
}

func (m *Manager) superviseRestart(prevRestarts int) {
	backoff := minRestartBackoff
	for attempt := 1; attempt <= maxSupervisedRestarts; attempt++ {
		time.Sleep(backoff)
		m.mu.Lock()
		if !m.wantRunning {
			m.mu.Unlock()
			m.logf("supervision: stop requested, not restarting")
			return
		}
		if m.running {
			m.mu.Unlock()
			return
		}
		m.mu.Unlock()

		m.logf("supervision: unexpected exit, restart attempt %d/%d (backoff %s)", attempt, maxSupervisedRestarts, backoff)
		if err := m.Start(); err != nil {
			m.logf("supervision: restart failed: %v", err)
			backoff *= 2
			if backoff > maxRestartBackoff {
				backoff = maxRestartBackoff
			}
			continue
		}
		m.mu.Lock()
		m.restarts = prevRestarts + attempt
		m.mu.Unlock()
		m.logf("supervision: restarted ok (total restarts %d)", prevRestarts+attempt)
		return
	}
	m.mu.Lock()
	m.wantRunning = false
	m.detail = fmt.Sprintf("gave up after %d supervised restart attempts", maxSupervisedRestarts)
	m.mu.Unlock()
	m.logf("supervision: %s", m.detail)
}

// Stop terminates SDRTrunk and any legacy Xvfb instance.
func (m *Manager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.wantRunning = false
	if m.cmd != nil && m.cmd.Process != nil {
		_ = m.cmd.Process.Kill()
		_, _ = m.cmd.Process.Wait()
	}
	m.cmd = nil
	if m.xvfb != nil && m.xvfb.Process != nil {
		_ = m.xvfb.Process.Kill()
	}
	m.xvfb = nil
	_ = exec.Command("pkill", "-f", "Xvfb "+Display).Run()
	m.running = false
	m.detail = "stopped"
}